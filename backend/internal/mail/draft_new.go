// @file draft_new.go
// @description Starting a draft (POST /api/mail/drafts): a new message, a reply or reply-all to a message (the recipients, `Re:`, the original quoted with its formatting, the account it arrived in), or a forward (`Fwd:`, the original with its formatting under the forwarded-message header, the original's attachments). The body is built in the compose set (sanitize.Compose).
// Used by: routes_compose.go.
package mail

import (
	"bytes"
	"context"
	"fmt"
	"html"
	"net/http"
	"regexp"
	"strings"
	"time"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
	"ganigeorgiev.com/pocketbase/pocketbase/tools/router"
	"github.com/emersion/go-message"

	"harbour/internal/extract"
	"harbour/internal/household"
	"harbour/internal/sanitize"
)

// NewDraftInput is the body of POST /api/mail/drafts.
type NewDraftInput struct {
	Account string `json:"account"`
	Kind    string `json:"kind"` // new, reply, reply-all, forward
	ReplyTo string `json:"replyTo"`
	Forward string `json:"forward"`
}

var rePrefix = regexp.MustCompile(`(?i)^\s*(re|aw|antw|fw|fwd|wg|doorst)\s*:\s*`)

// subjectWith puts one prefix on a subject, replacing a run of earlier ones.
func subjectWith(prefix, subject string) string {
	for rePrefix.MatchString(subject) {
		subject = rePrefix.ReplaceAllString(subject, "")
	}
	return prefix + " " + strings.TrimSpace(subject)
}

// originalRich is the original of a reply or forward in the compose set: its HTML part with its formatting, else its
// text (quoted lines, lists and addresses read as such).
func originalRich(raw []byte) sanitize.Rich {
	e, err := message.Read(bytes.NewReader(raw))
	if e == nil || (err != nil && !message.IsUnknownCharset(err) && !message.IsUnknownEncoding(err)) {
		return sanitize.Rich{}
	}
	var tp textParts
	tp.walk(e, 0)
	if h := strings.TrimSpace(tp.html.String()); h != "" {
		return sanitize.Compose(h)
	}
	return sanitize.ComposeText(strings.TrimSpace(tp.plain.String()))
}

func addressesOf(raw string) []Recipient {
	var out []Recipient
	for _, a := range jsonList2(raw) {
		if a["address"] != "" {
			out = append(out, Recipient{Name: a["name"], Address: a["address"]})
		}
	}
	return out
}

// CreateDraft starts a draft for the person.
func (s *Service) CreateDraft(ctx context.Context, p *household.Person, in NewDraftInput) (Draft, error) {
	kind := in.Kind
	if kind == "" {
		kind = "new"
		if in.ReplyTo != "" {
			kind = "reply"
		} else if in.Forward != "" {
			kind = "forward"
		}
	}
	d := Draft{Kind: kind, To: []Recipient{}, Cc: []Recipient{}, Bcc: []Recipient{}, Attachments: []AttachmentRef{}}
	d.ID = core.GenerateDefaultRandomId()
	var acc *core.Record
	var original *core.Record
	var raw []byte
	switch kind {
	case "new":
	case "reply", "reply-all", "forward":
		id := in.ReplyTo
		if kind == "forward" {
			id = in.Forward
		}
		if id == "" {
			return d, fieldErr("replyTo", "Say which message this answers.")
		}
		var err error
		if original, err = s.loadMessage(p, id); err != nil {
			return d, err
		}
		if raw, err = s.MessageRaw(ctx, original); err != nil {
			return d, wrapProvider(err)
		}
		if acc, err = s.app.FindRecordById("mail_accounts", original.GetString("account")); err != nil {
			return d, router.NewNotFoundError("That mail account does not exist.", nil)
		}
		if !canUse(p, acc) { // a conversation of someone else's account: answer from the caller's own
			acc = nil
		}
	default:
		return d, fieldErr("kind", "A draft is new, a reply, a reply to all or a forward.")
	}
	if in.Account != "" {
		a, err := s.loadAccount(p, in.Account)
		if err != nil {
			return d, router.NewForbiddenError("You may not send from that account.", nil)
		}
		acc = a
	}
	if acc == nil {
		accs, err := s.accountsOf(p)
		if err != nil || len(accs) == 0 {
			return d, fieldErr("account", "Add a mail account first.")
		}
		acc = accs[0]
	}
	d.Account = acc.Id
	if prior, ok := s.untouchedFor(p, d.Account, kind, original); ok {
		return prior, nil
	}
	// A reply is written from the address the mail was sent to when that is one of the account's, else the main one.
	sender := s.sendersOf(ctx, acc)[0]
	if original != nil && kind != "forward" && !fromAccount(s.sendersOf(ctx, acc), original) {
		for _, r := range append(addressesOf(original.GetString("to")), addressesOf(original.GetString("cc"))...) {
			if a, ok := s.addressOwned(ctx, acc, r.Address); ok {
				sender = a
				break
			}
		}
	}
	if !sender.Main {
		d.From = sender.Address
	}
	// The body is built as HTML in the compose set: an empty line for the cursor and the signature directly under it
	// (no second blank paragraph above the `--`), and for a reply or forward the original with its own formatting,
	// quoted in a reply.
	var body strings.Builder
	body.WriteString("<p><br></p>")
	if block := signatureBlock(sender.Signature, s.placePicture(&d)); block != "" {
		body.WriteString(block)
	}
	if original != nil {
		orig := s.originalWithPictures(&d, raw)
		when := original.GetDateTime("date").Time().In(s.householdZone())
		who := firstNonEmpty(original.GetString("fromName"), original.GetString("fromAddr"))
		d.Thread = original.GetString("thread")
		switch kind {
		case "forward":
			d.Subject = subjectWith("Fwd:", original.GetString("subject"))
			// One blank line between the signature and the block; with no signature the header follows the cursor's line.
			if strings.Contains(body.String(), "<p>--</p>") {
				body.WriteString(emptyLine)
			}
			body.WriteString(forwardHeader(who, original.GetString("fromAddr"), when, original.GetString("subject"), addressesOf(original.GetString("to"))))

			// The original's blank lines between paragraphs are dropped: the paragraphs have their own spacing, and both together read as big gaps.
			body.WriteString(emptyLine + tightParagraphs(orig.HTML))
			for _, at := range AttachmentList(raw) {
				if at.Inline {
					continue
				}
				part := PartOf(raw, at.Part)
				if part == nil {
					continue
				}
				if _, err := s.copyAttachment(d, part, &d.Attachments, false); err != nil {
					s.app.Logger().Warn("mail: attachment not forwarded", "name", part.Name, "error", err)
				}
			}
		default:
			d.Kind = kind
			d.InReplyTo = strings.Trim(original.GetString("messageId"), "<> ")
			for _, r := range jsonStrings(original.GetString("references")) {
				d.References = append(d.References, strings.Trim(r, "<> "))
			}
			d.References = append(d.References, d.InReplyTo)
			d.Subject = subjectWith("Re:", original.GetString("subject"))
			lang := extract.Language(extract.Message{Text: orig.Text, Subject: original.GetString("subject")})
			lead := fmt.Sprintf("On %s, %s wrote:", when.Format("Mon 2 Jan 2006 15:04"), who)
			if lang == "nl" {
				lead = fmt.Sprintf("Op %s schreef %s:", when.Format("02-01-2006 15:04"), who)
			}
			body.WriteString("<p><br></p><p>" + html.EscapeString(lead) + "</p><blockquote>" + orig.HTML + "</blockquote>")
			s.replyRecipients(ctx, &d, original, acc, kind == "reply-all")
		}
	}
	rich := sanitize.Compose(body.String())
	d.Body = DraftBody{Text: rich.Text, HTML: rich.HTML}
	col, err := s.app.FindCollectionByNameOrId("mail_drafts")
	if err != nil {
		return d, fmt.Errorf("find mail_drafts: %w", err)
	}
	rec := core.NewRecord(col)
	rec.Id = d.ID
	rec.Set("user", p.ID)
	rec.Set("account", d.Account)
	rec.Set("thread", d.Thread)
	d.Untouched = true
	d.Start = contentSum(d)
	// Attachments copied for a forward were written under d.ID above.
	if err := s.storeDraft(rec, d, p.ID); err != nil {
		s.removeDraftFiles(rec.Id)
		return d, err
	}
	// An untouched draft is not copied to the provider; its first edit schedules that.
	return s.draftOf(rec)
}

var cidSrcRe = regexp.MustCompile(`src="cid:([A-Za-z0-9._@~+=-]+)"`)

// originalWithPictures is the original of a reply or forward with the pictures it carried in its text: each one is
// copied to the draft as an inline picture, and the HTML names the copy, so the quoted original keeps them. A picture
// that cannot be copied (it is too big, or its part is gone) is left out of the quote, never the whole message.
func (s *Service) originalWithPictures(d *Draft, raw []byte) sanitize.Rich {
	orig := originalRich(raw)
	ids := cidSrcRe.FindAllStringSubmatch(orig.HTML, -1)
	if len(ids) == 0 {
		return orig
	}
	r, _, err := parse(raw, "")
	if err != nil {
		return sanitize.Rich{}
	}
	out := orig.HTML
	done := map[string]string{}
	for _, m := range ids {
		old := m[1]
		if _, ok := done[old]; ok {
			continue
		}
		done[old] = ""
		number, ok := r.cids[strings.ToLower(old)]
		part := PartOf(raw, number)
		if !ok || part == nil || !pictureTypes[http.DetectContentType(part.Data)] {
			continue
		}
		part.Type = http.DetectContentType(part.Data)
		if ref, err := s.copyAttachment(*d, part, &d.Attachments, true); err == nil {
			done[old] = ref.ID
		} else {
			s.app.Logger().Warn("mail: picture not quoted", "name", part.Name, "error", err)
		}
	}
	for old, id := range done {
		if id == "" {
			continue
		}
		out = strings.ReplaceAll(out, `src="cid:`+old+`"`, `src="cid:`+id+`"`)
	}
	// What could not be copied is not named by a picture any more: reading the HTML again drops it.
	return sanitize.Compose(dropUnknownPictures(out, d.Attachments))
}

// dropUnknownPictures removes the pictures whose cid is not one of the draft's inline attachments.
func dropUnknownPictures(in string, atts []AttachmentRef) string {
	known := map[string]bool{}
	for _, a := range atts {
		known[a.ID] = true
	}
	return regexp.MustCompile(`<p><img src="cid:([A-Za-z0-9._@~+=-]+)"[^>]*></p>`).ReplaceAllStringFunc(in, func(tag string) string {
		if m := cidSrcRe.FindStringSubmatch(tag); m != nil && !known[m[1]] {
			return ""
		}
		return tag
	})
}

// copyAttachment stores a part of an original as an attachment of the draft being made.
func (s *Service) copyAttachment(d Draft, part *Part, into *[]AttachmentRef, inline bool) (AttachmentRef, error) {
	var total int64
	for _, a := range *into {
		total += a.Size
	}
	if total+int64(len(part.Data)) > maxAttachBytes {
		return AttachmentRef{}, tooBig()
	}
	ref, err := s.writeAttachment(d.ID, part.Name, part.Type, part.Data)
	if err != nil {
		return ref, err
	}
	ref.Inline = inline
	*into = append(*into, ref)
	return ref, nil
}

// replyRecipients fills the recipients of a reply: the sender (or Reply-To), and for reply-all everyone else but the
// account's own address. A reply to the account's own message goes to the people it was sent to.
func (s *Service) replyRecipients(ctx context.Context, d *Draft, orig *core.Record, acc *core.Record, all bool) {
	seen := map[string]bool{}
	for _, a := range s.sendersOf(ctx, acc) { // none of the account's own addresses is a recipient
		seen[strings.ToLower(a.Address)] = true
	}
	add := func(list *[]Recipient, rs []Recipient) {
		for _, r := range rs {
			k := strings.ToLower(r.Address)
			if k == "" || seen[k] {
				continue
			}
			seen[k] = true
			*list = append(*list, r)
		}
	}
	// "own" also marks a household member's mail (Mila writing to Jelle), which is mail to answer, not a copy of one's
	// own: only a message sent from this account's own addresses is answered to its recipients.
	if seen[strings.ToLower(strings.TrimSpace(orig.GetString("fromAddr")))] {
		add(&d.To, addressesOf(orig.GetString("to")))
		if all {
			add(&d.Cc, addressesOf(orig.GetString("cc")))
		}
		return
	}
	to := addressesOf(orig.GetString("replyTo"))
	if len(to) == 0 {
		to = []Recipient{{Name: orig.GetString("fromName"), Address: orig.GetString("fromAddr")}}
	}
	add(&d.To, to)
	if all {
		add(&d.To, addressesOf(orig.GetString("to")))
		add(&d.Cc, addressesOf(orig.GetString("cc")))
	}
}

// untouchedFor finds the draft an earlier open of the same reply left untouched, so opening it again
// reuses it (a forward is made afresh, see below) (and clears out the person's untouched drafts older than a day, which only a crash leaves behind).
func (s *Service) untouchedFor(p *household.Person, account, kind string, original *core.Record) (Draft, bool) {
	recs, err := s.app.FindRecordsByFilter("mail_drafts", "user = {:u}", "-savedAt", 0, 0, dbx.Params{"u": p.ID})
	if err != nil {
		return Draft{}, false
	}
	for _, r := range recs {
		d, err := s.draftOf(r)
		if err != nil || !d.Untouched {
			continue
		}
		if r.GetDateTime("savedAt").Time().Before(s.now().Add(-24 * time.Hour)) {
			_ = s.removeDraft(r, false)
			continue
		}
		if original == nil || d.Account != account || d.Kind != kind || d.Thread != original.GetString("thread") {
			continue
		}
		if kind == "forward" {
			// The messages of a thread share a subject, so the subject cannot tell which one an earlier forward carried (nor its attachments):
			// a forward is always made afresh, and the one left untouched goes.
			if d.Subject == subjectWith("Fwd:", original.GetString("subject")) {
				_ = s.removeDraft(r, true)
			}
		} else if d.InReplyTo == strings.Trim(original.GetString("messageId"), "<> ") {
			return d, true
		}
	}
	return Draft{}, false
}

// fromAccount says whether a message was sent from one of the account's own addresses.
func fromAccount(senders []SenderAddr, m *core.Record) bool {
	from := strings.ToLower(strings.TrimSpace(m.GetString("fromAddr")))
	for _, a := range senders {
		if strings.EqualFold(a.Address, from) {
			return true
		}
	}
	return false
}

// forwardHeader is the block that opens a forwarded message: the marker line, then From, Date, Subject and To as
// "label: value" lines with the labels in bold (the editor draws the block small and in the sans face). It is one
// paragraph, so there are no blank lines inside it.
func forwardHeader(who, address string, when time.Time, subject string, to []Recipient) string {
	line := func(label, value string) string {
		return "<br><strong>" + label + ":</strong> " + html.EscapeString(value)
	}
	var b strings.Builder
	b.WriteString("<p>---------- Forwarded message ----------")
	b.WriteString(line("From", fmt.Sprintf("%s <%s>", who, address)))
	b.WriteString(line("Date", when.Format("Mon 2 Jan 2006 15:04")))
	b.WriteString(line("Subject", subject))
	if len(to) > 0 {
		names := make([]string, 0, len(to))
		for _, r := range to {
			if r.Name != "" {
				names = append(names, r.Name+" <"+r.Address+">")
			} else {
				names = append(names, r.Address)
			}
		}
		b.WriteString(line("To", strings.Join(names, ", ")))
	}
	b.WriteString("</p>")
	return b.String()
}

// tightParagraphs takes the empty paragraphs that sit between two paragraphs out of a body, so a forwarded mail does not
// show a blank line and the paragraph spacing on top of it.
func tightParagraphs(h string) string {
	for strings.Contains(h, "</p><p><br></p><p>") {
		h = strings.ReplaceAll(h, "</p><p><br></p><p>", "</p><p>")
	}
	return h
}
