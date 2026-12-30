// @file refresh.go
// @description refreshThread: recomputes a thread's row from its messages after anything changed (a message arrived, a flag moved, a body was read, a finding was made, a message left the Inbox, a rule changed): counts, unread, dates, who took part, the snippet, the findings it holds, whether it is in the Inbox, and its chip.
// Used by: index.go, worker.go (after fetch ahead), actions.go, rules.go (apply).
//
// The thread's chip is decided by its newest message from someone other than the account itself (docs/api/mail.md,
// "Inbox and Updates"); a household member's message counts, so mail from Mila is someone else's in Jelle's Inbox
// and his rules read it. A person's move by hand holds until a newer message arrives (index.go clears it then).
package mail

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"

	"harbour/internal/mailsrc"
)

// classifyEnv is what classification needs about an account's household, loaded once per batch.
type classifyEnv struct {
	own   map[string]bool // lower-case addresses of the household's people and mail accounts
	rules []Rule
}

type threadRow struct {
	ID        string `db:"id"`
	Date      string `db:"date"`
	Seen      bool   `db:"seen"`
	Own       bool   `db:"own"`
	Draft     bool   `db:"draft"`
	FromName  string `db:"fromName"`
	FromAddr  string `db:"fromAddr"`
	Subject   string `db:"subject"`
	Snippet   string `db:"snippet"`
	Attach    bool   `db:"hasAttachments"`
	Automated bool   `db:"automated"`
	IMIP      string `db:"imip"`
	ListID    string `db:"listId"`
	Role      string `db:"role"`
}

// participant is one person in a thread, in order of first message.
type participant struct {
	Name    string `json:"name"`
	Address string `json:"address"`
}

// loadClassifyEnv reads the household's addresses and the account's rules.
func (s *Service) loadClassifyEnv(app core.App, account *core.Record) (*classifyEnv, error) {
	if app == nil || account == nil || !app.IsBootstrapped() {
		return nil, errors.New("mail: the app is not running")
	}
	env := &classifyEnv{own: map[string]bool{}}
	users, err := app.FindRecordsByFilter("users", "1=1", "", 0, 0)
	if err != nil {
		return nil, fmt.Errorf("list household: %w", err)
	}
	for _, u := range users {
		if e := strings.ToLower(u.GetString("email")); e != "" {
			env.own[e] = true
		}
	}
	var addrs []string
	if err := app.DB().NewQuery("SELECT lower(address) FROM mail_accounts").Column(&addrs); err == nil {
		for _, a := range addrs {
			env.own[a] = true
		}
	}
	env.rules, err = s.rulesFor(app, account)
	return env, err
}

// ownAddress reports whether an address belongs to a person or account of the household.
func (e *classifyEnv) ownAddress(addr string) bool {
	return e.own[strings.ToLower(strings.TrimSpace(addr))]
}

// refreshThread recomputes one thread. It deletes the thread when it has no messages left and reports that.
func (s *Service) refreshThread(ctx context.Context, tx core.App, threadID string, env *classifyEnv) (gone bool, err error) {
	thr, err := tx.FindRecordById("mail_threads", threadID)
	if err != nil {
		return false, fmt.Errorf("find thread %s: %w", threadID, err)
	}
	var rows []threadRow
	err = tx.DB().NewQuery(`SELECT m.id, m.date, m.seen, m.own, m.draft, m.fromName, m.fromAddr, m.subject, m.snippet, m.hasAttachments, m.automated,
		m.imip, m.listId, COALESCE(f.role, '') AS role
		FROM mail_messages m JOIN mail_folders f ON f.id = m.folder WHERE m.thread = {:t} ORDER BY m.date ASC, m.created ASC`).
		Bind(dbx.Params{"t": threadID}).All(&rows)
	if err != nil {
		return false, fmt.Errorf("list messages of thread %s: %w", threadID, err)
	}
	if len(rows) == 0 {
		if err := tx.Delete(thr); err != nil {
			return false, fmt.Errorf("delete empty thread %s: %w", threadID, err)
		}
		return true, nil
	}

	// Rules are read here, inside the transaction, so a rule saved a moment ago is never overwritten by a stale copy.
	rules := env.rules
	mine := map[string]bool{}
	if acc, aerr := tx.FindRecordById("mail_accounts", thr.GetString("account")); aerr == nil {
		mine = s.accountAddresses(tx, acc)
		if fresh, rerr := s.rulesFor(tx, acc); rerr == nil {
			rules = fresh
		}
	}

	var (
		unread, count     int
		hasAttach, inbox  bool
		people            []participant
		first, deciding   = rows[0], -1
		lastDate, lastInc string
	)
	for i, r := range rows {
		if r.Draft {
			continue
		}
		count++
		fromSomeoneElse := r.Role != mailsrc.RoleSent && r.Role != mailsrc.RoleDrafts && !mine[strings.ToLower(r.FromAddr)]
		// A household member's message counts as unread too: it is new to the people of this account.
		if !r.Seen && fromSomeoneElse && r.Role != mailsrc.RoleTrash && r.Role != mailsrc.RoleJunk {
			unread++
		}
		hasAttach = hasAttach || r.Attach
		inbox = inbox || r.Role == mailsrc.RoleInbox
		if !slices.ContainsFunc(people, func(p participant) bool { return strings.EqualFold(p.Address, r.FromAddr) }) && len(people) < 20 {
			people = append(people, participant{Name: r.FromName, Address: r.FromAddr})
		}
		lastDate = r.Date
		if !r.Own {
			lastInc = r.Date
		}
		if fromSomeoneElse {
			deciding = i
		}
	}
	findings, err := s.threadFindings(tx, threadID)
	if err != nil {
		return false, err
	}

	m := Msg{}
	if deciding >= 0 {
		r := rows[deciding]
		m = Msg{FromAddr: r.FromAddr, FromName: r.FromName, Subject: r.Subject, ListID: r.ListID, Automated: r.Automated,
			Wants:  WantsReader(r.FromAddr, r.Subject, r.IMIP),
			Family: IsFamily(env.ownAddress(r.FromAddr), s.cards.Sender(ctx, r.FromAddr))}
	}
	chip, _ := Chip(m, thr.GetString("chip"), thr.GetBool("manualChip"), thr.GetBool("muted"), rules)

	snippet := first.Snippet
	for i := len(rows) - 1; i >= 0; i-- {
		if rows[i].Snippet != "" && !rows[i].Draft {
			snippet = rows[i].Snippet
			break
		}
	}
	pj, _ := json.Marshal(people)
	set := func(k string, v any) { thr.Set(k, v) }
	set("subject", first.Subject)
	set("participants", json.RawMessage(pj))
	set("count", count)
	set("unread", unread)
	set("hasAttachments", hasAttach)
	set("snippet", snippet)
	set("inbox", inbox)
	set("chip", chip)
	set("findingsOffered", findings.offered)
	set("findingsAccepted", findings.accepted)
	set("findingKinds", findings.kinds)
	if t, err := time.Parse("2006-01-02 15:04:05.000Z", lastDate); err == nil {
		set("lastDate", t)
	}
	if t, err := time.Parse("2006-01-02 15:04:05.000Z", lastInc); err == nil {
		set("lastIncomingDate", t)
	}
	if err := tx.Save(thr); err != nil {
		return false, fmt.Errorf("save thread %s: %w", threadID, err)
	}
	return false, nil
}

// accountAddresses are the addresses of an account itself: its own address, its aliases and, for a personal account, its owner's
// sign-in. A message from one of them never decides the thread's chip.
func (s *Service) accountAddresses(app core.App, acc *core.Record) map[string]bool {
	out := map[string]bool{strings.ToLower(acc.GetString("address")): true}
	for _, a := range aliasesOf(acc) {
		out[a.Address] = true
	}
	if owner := acc.GetString("owner"); owner != "" {
		if u, err := app.FindRecordById("users", owner); err == nil && u.GetString("email") != "" {
			out[strings.ToLower(u.GetString("email"))] = true
		}
	}
	return out
}

// threadFindingFacts is what a thread's stored findings say about it.
type threadFindingFacts struct {
	offered, accepted int
	kinds             []string
	forPeople         []string
	offeredByMessage  map[string]int
}

// threadFindings reads the findings table for a thread: how many are offered and accepted, their kinds in order, the
// people they are for, and how many are offered per message. The findings are written by the findings packages.
func (s *Service) threadFindings(tx core.App, threadID string) (threadFindingFacts, error) {
	f := threadFindingFacts{kinds: []string{}, offeredByMessage: map[string]int{}}
	var rows []struct {
		Message string `db:"message"`
		Kind    string `db:"kind"`
		State   string `db:"state"`
		Payload string `db:"payload"`
	}
	err := tx.DB().NewQuery(`SELECT message, kind, state, COALESCE(payload, '{}') AS payload FROM mail_findings
		WHERE thread = {:t} AND kind IN ('event', 'invite') AND state IN ('offered', 'known', 'accepted') ORDER BY created ASC`).Bind(dbx.Params{"t": threadID}).All(&rows)
	if err != nil {
		return f, fmt.Errorf("list findings of thread %s: %w", threadID, err)
	}
	for _, r := range rows {
		switch r.State {
		case "offered":
			f.offered++
			f.offeredByMessage[r.Message]++
			if !slices.Contains(f.kinds, r.Kind) {
				f.kinds = append(f.kinds, r.Kind)
			}
			f.forPeople = append(f.forPeople, findingFor(r.Payload)...)
		case "accepted":
			f.accepted++
		}
	}
	return f, nil
}

// findingFor reads the `for` list of a finding's payload: at the top, or one level down under the kind's own key.
func findingFor(payload string) []string {
	var top map[string]json.RawMessage
	if json.Unmarshal([]byte(payload), &top) != nil {
		return nil
	}
	var out []string
	read := func(raw json.RawMessage) {
		var v []string
		if json.Unmarshal(raw, &v) == nil {
			out = append(out, v...)
		}
	}
	if raw, ok := top["for"]; ok {
		read(raw)
	}
	for _, raw := range top {
		var inner map[string]json.RawMessage
		if json.Unmarshal(raw, &inner) == nil {
			if f, ok := inner["for"]; ok {
				read(f)
			}
		}
	}
	return out
}
