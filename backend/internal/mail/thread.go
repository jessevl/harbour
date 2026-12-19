// @file thread.go
// @description Threading: a message joins the thread of the provider's thread id (JMAP), else of the message its References or In-Reply-To name (newest first), else of a thread that holds a reply to it (a parent that arrived late, which joins the two), else of the same normalised subject within 30 days when it has no references. Threads never cross accounts. subjectKey is the subject without reply and forward prefixes and list tags.
// Used by: index.go (every new message), actions.go.
//
// A forwarded message starts a thread of its own: it has a new subject prefix, not a reply chain. Late parents are found
// through In-Reply-To, which is indexed; a reply that names the parent only in References joins when the parent
// arrives after it only through the reply's In-Reply-To (every mainstream client writes both).
package mail

import (
	"fmt"
	"regexp"
	"strings"
	"time"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"

	"harbour/internal/mailsrc"
)

// subjectWindow is how far apart two messages with the same subject may be to share a thread.
const subjectWindow = 30 * 24 * time.Hour

var (
	prefixRe  = regexp.MustCompile(`(?i)^\s*(?:(?:re|fw|fwd|aw|wg|antw|doorst|sv|vs)\s*(?:\[\d+\])?\s*:\s*|\[[^\]]{1,40}\]\s*)`)
	forwardRe = regexp.MustCompile(`(?i)^\s*(?:re\s*:\s*)*(?:fw|fwd|wg|doorst)\s*:`)
	spaceRe   = regexp.MustCompile(`\s+`)
)

// subjectKey normalises a subject: lower case, runs of reply and forward prefixes and [list tags] removed, spaces
// collapsed.
func subjectKey(subject string) string {
	s := subject
	for {
		next := prefixRe.ReplaceAllString(s, "")
		if next == s {
			break
		}
		s = next
	}
	return strings.TrimSpace(spaceRe.ReplaceAllString(strings.ToLower(s), " "))
}

// isForward reports whether a subject marks a forwarded message.
func isForward(subject string) bool { return forwardRe.MatchString(subject) }

// threadFor finds or creates the thread of an envelope that is about to be stored, and joins two threads when the
// envelope connects them. It returns the thread's id.
func (s *Service) threadFor(tx core.App, accountID string, env mailsrc.Envelope, date time.Time) (string, error) {
	var found []string
	add := func(id string) {
		for _, f := range found {
			if f == id {
				return
			}
		}
		found = append(found, id)
	}
	if env.ThreadID != "" {
		var id string
		err := tx.DB().NewQuery("SELECT id FROM mail_threads WHERE account = {:a} AND providerThreadId = {:p} LIMIT 1").
			Bind(dbx.Params{"a": accountID, "p": env.ThreadID}).Row(&id)
		if err == nil && id != "" {
			add(id)
		}
	}
	if len(found) == 0 {
		refs := append([]string{}, env.References...)
		if env.InReplyTo != "" {
			refs = append(refs, env.InReplyTo)
		}
		if len(refs) > 50 {
			refs = refs[len(refs)-50:]
		}
		if len(refs) > 0 {
			p := dbx.Params{"a": accountID}
			var in []string
			for i, r := range refs {
				k := fmt.Sprintf("r%d", i)
				in = append(in, "{:"+k+"}")
				p[k] = r
			}
			// Every thread a referenced message is in: a reply to two threads connects them.
			var ids []string
			err := tx.DB().NewQuery(`SELECT thread FROM mail_messages WHERE account = {:a} AND thread != '' AND messageId IN (` + strings.Join(in, ",") + `)
				GROUP BY thread ORDER BY MAX(date) DESC`).Bind(p).Column(&ids)
			if err == nil {
				for _, id := range ids {
					add(id)
				}
			}
		}
	}
	// A reply to this message that arrived first: its thread is this message's thread, and joins any other.
	if env.MessageID != "" {
		var ids []string
		err := tx.DB().NewQuery(`SELECT DISTINCT thread FROM mail_messages WHERE account = {:a} AND inReplyTo != '' AND inReplyTo = {:m} AND thread != ''`).
			Bind(dbx.Params{"a": accountID, "m": env.MessageID}).Column(&ids)
		if err == nil {
			for _, id := range ids {
				add(id)
			}
		}
	}
	if len(found) == 0 && env.ThreadID == "" && len(env.References) == 0 && env.InReplyTo == "" && !isForward(env.Subject) {
		if key := subjectKey(env.Subject); key != "" {
			var id string
			err := tx.DB().NewQuery(`SELECT id FROM mail_threads WHERE account = {:a} AND subjectKey = {:k} AND lastDate >= {:from} AND lastDate <= {:to}
				ORDER BY lastDate DESC LIMIT 1`).
				Bind(dbx.Params{"a": accountID, "k": key, "from": ledgerTime(date.Add(-subjectWindow)), "to": ledgerTime(date.Add(subjectWindow))}).Row(&id)
			if err == nil && id != "" {
				add(id)
			}
		}
	}
	if len(found) == 0 {
		return s.newThread(tx, accountID, env, date)
	}
	keep := found[0]
	for _, other := range found[1:] {
		kept, err := s.joinThreads(tx, keep, other)
		if err != nil {
			return "", err
		}
		keep = kept
	}
	return keep, nil
}

func (s *Service) newThread(tx core.App, accountID string, env mailsrc.Envelope, date time.Time) (string, error) {
	col, err := tx.FindCollectionByNameOrId("mail_threads")
	if err != nil {
		return "", fmt.Errorf("find mail_threads: %w", err)
	}
	t := core.NewRecord(col)
	t.Set("account", accountID)
	t.Set("providerThreadId", env.ThreadID)
	t.Set("subject", env.Subject)
	t.Set("subjectKey", subjectKey(env.Subject))
	t.Set("lastDate", date)
	if err := tx.Save(t); err != nil {
		return "", fmt.Errorf("create thread: %w", err)
	}
	return t.Id, nil
}

// joinThreads moves the messages and findings of the smaller thread into the larger and deletes it. It returns the
// id that was kept. Muted stays on if either had it.
func (s *Service) joinThreads(tx core.App, a, b string) (string, error) {
	count := func(id string) int {
		var n int
		_ = tx.DB().NewQuery("SELECT COUNT(*) FROM mail_messages WHERE thread = {:t}").Bind(dbx.Params{"t": id}).Row(&n)
		return n
	}
	keep, drop := a, b
	if count(b) > count(a) {
		keep, drop = b, a
	}
	kr, err := tx.FindRecordById("mail_threads", keep)
	if err != nil {
		return "", fmt.Errorf("find thread %s: %w", keep, err)
	}
	dr, err := tx.FindRecordById("mail_threads", drop)
	if err != nil {
		return "", fmt.Errorf("find thread %s: %w", drop, err)
	}
	for _, q := range []string{"UPDATE mail_messages SET thread = {:k} WHERE thread = {:d}", "UPDATE mail_findings SET thread = {:k} WHERE thread = {:d}"} {
		if _, err := tx.DB().NewQuery(q).Bind(dbx.Params{"k": keep, "d": drop}).Execute(); err != nil {
			return "", fmt.Errorf("move into thread %s: %w", keep, err)
		}
	}
	changed := false
	for _, f := range []string{"muted"} {
		if dr.GetBool(f) && !kr.GetBool(f) {
			kr.Set(f, true)
			changed = true
		}
	}
	if changed {
		if err := tx.Save(kr); err != nil {
			return "", fmt.Errorf("save thread %s: %w", keep, err)
		}
	}
	if err := tx.Delete(dr); err != nil {
		return "", fmt.Errorf("delete joined thread %s: %w", drop, err)
	}
	s.pub.Threads(kr.GetString("account"), nil, []string{drop})
	return keep, nil
}
