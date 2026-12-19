// @file drafts.go
// @description Drafts (docs/api/compose.md, "The draft"): the compose state of a message being written, kept sealed in `mail_drafts` (context `mail-draft:<id>`) beside the copy in the account's Drafts folder. A save is sealed at once and raises `version`; a stale version is a 409 with the current draft. The provider copy follows after 5 seconds of quiet (draft_sync.go). A draft in a personal account is its writer's alone; a draft in the Home mailbox is shared by the adults, who can see, finish, send and discard it.
// Used by: routes_compose.go, outbox.go (a send reads the draft), notice.go (prepared mails become drafts).
//
// The provider's Drafts folder is the truth for a draft; the sealed row only holds what a provider's draft cannot: the
// homes of the recipients, the body's formatting (the compose set's HTML, beside its text) and the attachments' list. Nothing of a draft is readable
// in the database.
package mail

import (
	"context"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"time"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
	"ganigeorgiev.com/pocketbase/pocketbase/tools/router"

	"harbour/internal/household"
	"harbour/internal/sanitize"
)

// Member is one person of a home, as a recipient.
type Member struct {
	Name    string `json:"name"`
	Address string `json:"address"`
	Role    string `json:"role,omitempty"`
}

// Recipient is a person {name, address, card?} or a home {home, name, members}. A home expands to the members that
// are adults with an address when the message is built.
type Recipient struct {
	Name    string   `json:"name,omitempty"`
	Address string   `json:"address,omitempty"`
	Card    string   `json:"card,omitempty"`
	Home    string   `json:"home,omitempty"`
	Members []Member `json:"members,omitempty"`
}

// DraftBody is the editor's text and its HTML.
type DraftBody struct {
	Text string `json:"text"`
	HTML string `json:"html"`
}

// AttachmentRef is a file attached to a draft.
type AttachmentRef struct {
	ID   string `json:"id"`
	Name string `json:"name"`
	Type string `json:"type"`
	Size int64  `json:"size"`
	// Inline marks a picture written into the body (the HTML names it as cid:<id>); it travels in the sent message as a
	// multipart/related part and is not listed as an attachment.
	Inline bool `json:"inline,omitempty"`
}

// Draft is the draft of the API.
type Draft struct {
	ID      string `json:"id"`
	Account string `json:"account"`
	// From is the address of the account the draft is written from; empty is the account's own address.
	From            string          `json:"from,omitempty"`
	Thread          string          `json:"thread,omitempty"`
	InReplyTo       string          `json:"inReplyTo,omitempty"`
	References      []string        `json:"references,omitempty"`
	Kind            string          `json:"kind"`
	To              []Recipient     `json:"to"`
	Cc              []Recipient     `json:"cc"`
	Bcc             []Recipient     `json:"bcc"`
	Subject         string          `json:"subject"`
	Body            DraftBody       `json:"body"`
	Attachments     []AttachmentRef `json:"attachments"`
	SavedAt         string          `json:"savedAt"`
	ProviderSavedAt string          `json:"providerSavedAt,omitempty"`
	Version         int             `json:"version"`
	// Writer is the person whose draft it is (the one who started it, or who moved it to their own account); in the
	// Home mailbox other adults see and finish it too.
	Writer string `json:"writer"`
	// SavedBy is the person whose change made this version (a save, an attachment): the app names them when two
	// adults change a Home mailbox draft at the same time. Empty for drafts saved before it was kept.
	SavedBy string `json:"savedBy,omitempty"`
	// Untouched is true from the moment a draft is started (a reply, a forward, a new mail) until its first real edit or
	// attachment: such a draft is not in Drafts, is not copied to the provider and is removed when it is closed.
	Untouched bool `json:"untouched,omitempty"`
	// Start is the sum of the content the draft was started with (recipients, subject, quote and signature): a save
	// that brings the content back to it (typed, then deleted again) makes the draft untouched again.
	Start string `json:"start,omitempty"`
	// Remind is the "Remind me if no reply" chosen for this mail while it was written; it is kept with the draft so that
	// closing and reopening it from Drafts still shows it, and the send path asks for it once the mail went.
	Remind *DraftRemind `json:"remind,omitempty"`
}

// DraftRemind is the reminder of a draft as the Send menu chose it: `in` (a choice such as "3d", with its label) or `at`
// (a picked instant, with the words that say it). The server only keeps it; the client turns it into a time at send.
type DraftRemind struct {
	Kind  string `json:"kind"`
	ID    string `json:"id,omitempty"`
	Label string `json:"label,omitempty"`
	At    string `json:"at,omitempty"`
	Words string `json:"words,omitempty"`
}

// DraftInput is the body of PUT /api/mail/drafts/{id}: the editable fields and the version they were read at.
type DraftInput struct {
	Account string `json:"account"`
	// From is an address of that account (the main one or an alias); empty is the main one.
	From    string      `json:"from"`
	To      []Recipient `json:"to"`
	Cc      []Recipient `json:"cc"`
	Bcc     []Recipient `json:"bcc"`
	Subject string      `json:"subject"`
	Body    DraftBody   `json:"body"`
	Version int         `json:"version"`
}

// StaleError is a save or send with an older version; it answers 409 with the current draft.
type StaleError struct{ Draft Draft }

func (e *StaleError) Error() string { return "the draft changed since it was opened" }

const (
	maxSubject     = 998
	maxBodyText    = 2 << 20
	maxRecipients  = 200
	draftSealCtx   = "mail-draft:"
	outboxSealCtx  = "outbox:"
	maxAttachBytes = 25 << 20
)

// sealJSON seals v under a context and returns base64 text for a text column.
func (s *Service) sealJSON(ctxName string, v any) (string, error) {
	box, err := s.box()
	if err != nil {
		return "", err
	}
	plain, err := json.Marshal(v)
	if err != nil {
		return "", fmt.Errorf("marshal %s: %w", ctxName, err)
	}
	sealed, err := box.Seal(plain, ctxName)
	if err != nil {
		return "", fmt.Errorf("seal %s: %w", ctxName, err)
	}
	return base64.StdEncoding.EncodeToString(sealed), nil
}

// openJSON opens what sealJSON sealed.
func (s *Service) openJSON(ctxName, sealed string, v any) error {
	box, err := s.box()
	if err != nil {
		return err
	}
	raw, err := base64.StdEncoding.DecodeString(sealed)
	if err != nil {
		return fmt.Errorf("%s is not readable: %w", ctxName, err)
	}
	plain, err := box.Open(raw, ctxName)
	if err != nil {
		return fmt.Errorf("open %s: %w", ctxName, err)
	}
	return json.Unmarshal(plain, v)
}

func draftNotFound() error { return router.NewNotFoundError("That draft does not exist.", nil) }

func fieldErr(field, msg string) error { return &FieldError{field, msg} }

// loadDraftRecord finds a draft the person may open: their own, or any draft in the Home mailbox for an adult who
// may use it (Home drafts are shared by the adults; a personal account's drafts stay private).
// Anything else is a 404, so a draft's existence is not told.
func (s *Service) loadDraftRecord(p *household.Person, id string) (*core.Record, error) {
	rec, err := s.app.FindRecordById("mail_drafts", id)
	if err != nil || p == nil || p.Role != household.RoleAdult {
		return nil, draftNotFound()
	}
	if rec.GetString("user") == p.ID {
		return rec, nil
	}
	acc, err := s.app.FindRecordById("mail_accounts", rec.GetString("account"))
	if err != nil || !isHome(acc) || !canUse(p, acc) {
		return nil, draftNotFound()
	}
	return rec, nil
}

// homeAccountIDs are the Home mailboxes the person may use (none for anyone but an adult).
func (s *Service) homeAccountIDs(p *household.Person) []string {
	accs, err := s.accountsOf(p)
	if err != nil {
		return nil
	}
	var out []string
	for _, a := range accs {
		if isHome(a) {
			out = append(out, a.Id)
		}
	}
	return out
}

// draftOf opens a draft row.
func (s *Service) draftOf(rec *core.Record) (Draft, error) {
	var d Draft
	if err := s.openJSON(draftSealCtx+rec.Id, rec.GetString("sealed"), &d); err != nil {
		return d, err
	}
	d.ID, d.Account, d.Thread = rec.Id, rec.GetString("account"), rec.GetString("thread")
	d.Version = rec.GetInt("version")
	d.Writer = rec.GetString("user")
	d.SavedAt = rec.GetDateTime("savedAt").Time().Format(time.RFC3339)
	if t := rec.GetDateTime("providerSavedAt"); !t.IsZero() {
		d.ProviderSavedAt = t.Time().Format(time.RFC3339)
	}
	nilToEmpty(&d)
	return d, nil
}

func nilToEmpty(d *Draft) {
	if d.To == nil {
		d.To = []Recipient{}
	}
	if d.Cc == nil {
		d.Cc = []Recipient{}
	}
	if d.Bcc == nil {
		d.Bcc = []Recipient{}
	}
	if d.Attachments == nil {
		d.Attachments = []AttachmentRef{}
	}
}

// storeDraft seals d into rec and saves it with the next version, made by the person `by`, and tells the account's
// people the draft's new version (compose.md, "Realtime"), so an editor open elsewhere can follow.
func (s *Service) storeDraft(rec *core.Record, d Draft, by string) error {
	d.SavedBy = by
	sealed, err := s.sealJSON(draftSealCtx+rec.Id, d)
	if err != nil {
		return err
	}
	rec.Set("sealed", sealed)
	rec.Set("account", d.Account)
	rec.Set("thread", d.Thread)
	rec.Set("version", rec.GetInt("version")+1)
	rec.Set("savedAt", s.now())
	if err := s.app.Save(rec); err != nil {
		return fmt.Errorf("save draft %s: %w", rec.Id, err)
	}
	s.pub.Draft(d.Account, rec.Id, rec.GetInt("version"))
	return nil
}

// GetDraft returns a draft of the person.
func (s *Service) GetDraft(p *household.Person, id string) (Draft, error) {
	rec, err := s.loadDraftRecord(p, id)
	if err != nil {
		return Draft{}, err
	}
	return s.draftOf(rec)
}

// ListDrafts lists the person's drafts and the Home mailbox's, newest first.
func (s *Service) ListDrafts(p *household.Person) ([]Draft, error) {
	filter, params := "user = {:u}", dbx.Params{"u": p.ID}
	for i, id := range s.homeAccountIDs(p) {
		key := fmt.Sprintf("h%d", i)
		filter += " || account = {:" + key + "}"
		params[key] = id
	}
	recs, err := s.app.FindRecordsByFilter("mail_drafts", filter, "-savedAt", 0, 0, params)
	if err != nil {
		return nil, fmt.Errorf("list drafts: %w", err)
	}
	out := make([]Draft, 0, len(recs))
	for _, r := range recs {
		d, err := s.draftOf(r)
		if err != nil {
			s.app.Logger().Warn("mail: unreadable draft", "draft", r.Id, "error", err)
			continue
		}
		if d.Untouched {
			continue
		}
		out = append(out, d)
	}
	return out, nil
}

// cleanBody reduces a body to the compose set (sanitize.Compose): the HTML is the formatting's truth and the
// text is always read from it, so the plain-text part of the message says what the HTML says. A body sent without
// HTML (an API client, a prepared mail) is read from its text.
func cleanBody(b DraftBody) (DraftBody, error) {
	if len(b.Text) > maxBodyText || len(b.HTML) > 4*maxBodyText {
		return b, fieldErr("body", "The message is too long.")
	}
	var rich sanitize.Rich
	switch {
	case strings.TrimSpace(b.HTML) != "":
		rich = sanitize.Compose(b.HTML)
	case strings.TrimSpace(b.Text) != "":
		rich = sanitize.ComposeText(b.Text)
	}
	return DraftBody{Text: rich.Text, HTML: rich.HTML}, nil
}

// SaveDraft saves the editable fields, sealed at once. The provider copy is scheduled 5 seconds on.
func (s *Service) SaveDraft(p *household.Person, id string, in DraftInput) (Draft, error) {
	mu := s.draftLock(id)
	mu.Lock()
	defer mu.Unlock()
	rec, err := s.loadDraftRecord(p, id)
	if err != nil {
		return Draft{}, err
	}
	d, err := s.draftOf(rec)
	if err != nil {
		return d, err
	}
	if in.Version != d.Version {
		return d, &StaleError{Draft: d}
	}
	moved := in.Account != "" && (in.Account != d.Account || in.From != d.From)
	var swapFrom, swapTo string // the signatures of the address the draft leaves and the one it moves to
	if in.Account != "" && (in.Account != d.Account || in.From != d.From) {
		acc, err := s.loadAccount(p, in.Account)
		if err != nil {
			return d, router.NewForbiddenError("You may not send from that account.", nil)
		}
		if old, err := s.app.FindRecordById("mail_accounts", d.Account); err == nil {
			swapFrom = s.senderFor(context.Background(), old, d.From).Signature
		}
		to := s.senderFor(context.Background(), acc, in.From)
		swapTo = to.Signature
		d.From = ""
		if !to.Main {
			d.From = to.Address
		}
		d.Account = acc.Id
		if !isHome(acc) {
			// Moved to a personal account, the draft is that person's alone, also when someone else started it in the
			// Home mailbox.
			rec.Set("user", p.ID)
		}
	}
	if len(in.To)+len(in.Cc)+len(in.Bcc) > maxRecipients || len(in.Subject) > maxSubject {
		return d, fieldErr("to", "Too many recipients.")
	}
	body, err := cleanBody(in.Body)
	if err != nil {
		return d, err
	}
	if d.Untouched && !moved && unchanged(d, in, body) {
		return d, nil // the editor opening a fresh draft is not an edit
	}
	d.Untouched = false
	if swapped, ok := s.swapSignature(&d, body, swapFrom, swapTo); ok {
		body = swapped
	}
	s.dropLeftInline(&d, body)
	d.To, d.Cc, d.Bcc, d.Subject, d.Body = in.To, in.Cc, in.Bcc, in.Subject, body
	nilToEmpty(&d)
	// Back at its starting content, with nothing attached: nothing was written, so it is not a draft to keep.
	d.Untouched = d.Start != "" && !hasOwnAttachment(d) && contentSum(d) == d.Start
	if err := s.storeDraft(rec, d, p.ID); err != nil {
		return d, err
	}
	if d.Untouched {
		return s.draftOf(rec)
	}
	s.scheduleDraftSync(id)
	return s.draftOf(rec)
}

// hasOwnAttachment says whether the person attached anything: the signature's picture, which the draft is started with,
// is not theirs (a draft with a logo signature would otherwise never be back at its start, and stay as a stray).
func hasOwnAttachment(d Draft) bool {
	for _, a := range d.Attachments {
		if !(a.Inline && a.Name == "signature") {
			return true
		}
	}
	return false
}

// blankLine and inlineStyle are what the editor adds or changes around a body without the person writing anything: it keeps
// a blank line above and below the signature (and after a picture) and gives a picture its width.
var (
	blankLine   = regexp.MustCompile(`<p><br></p>`)
	inlineStyle = regexp.MustCompile(` style="[^"]*"`)
)

// startShape is the body as far as the person's words go: without blank lines and without inline styles, so the editor
// opening a draft (which reshapes the signature's block) does not count as writing.
func startShape(html string) string {
	return inlineStyle.ReplaceAllString(blankLine.ReplaceAllString(html, ""), "")
}

// contentSum is the sum of what a person can write in a draft: the recipients, the subject and the body.
func contentSum(d Draft) string {
	h := sha256.Sum256([]byte(fmt.Sprint(d.To, d.Cc, d.Bcc) + "\x00" + d.Subject + "\x00" + startShape(d.Body.HTML)))
	return hex.EncodeToString(h[:])
}

// unchanged says a save carries what an untouched draft already has.
func unchanged(d Draft, in DraftInput, body DraftBody) bool {
	same := func(a, b []Recipient) bool {
		return len(a) == len(b) && (len(a) == 0 || fmt.Sprint(a) == fmt.Sprint(b))
	}
	return same(in.To, d.To) && same(in.Cc, d.Cc) && same(in.Bcc, d.Bcc) &&
		in.Subject == d.Subject && body.HTML == d.Body.HTML
}

// DeleteDraft discards a draft here and at the provider.
func (s *Service) DeleteDraft(p *household.Person, id string) error {
	mu := s.draftLock(id)
	mu.Lock()
	defer mu.Unlock()
	rec, err := s.loadDraftRecord(p, id)
	if err != nil {
		return err
	}
	var waiting int
	_ = s.app.DB().NewQuery("SELECT COUNT(*) FROM outbox WHERE draft = {:d}").Bind(dbx.Params{"d": id}).Row(&waiting)
	if waiting > 0 {
		return router.NewApiError(http.StatusConflict, "This message is waiting to be sent. Undo it first.", nil)
	}
	return s.removeDraft(rec, true)
}

// removeDraft deletes the sealed row, its attachments and (when asked) the provider's copy.
func (s *Service) removeDraft(rec *core.Record, provider bool) error {
	account := rec.GetString("account")
	if provider {
		s.deleteProviderDraft(rec)
	}
	s.removeDraftFiles(rec.Id)
	if _, err := s.app.DB().NewQuery("DELETE FROM jobs WHERE type = {:t} AND target = {:id} AND state = 'pending'").Bind(dbx.Params{"t": draftSyncJob, "id": rec.Id}).Execute(); err != nil {
		return fmt.Errorf("cancel draft sync: %w", err)
	}
	if err := s.app.Delete(rec); err != nil {
		return fmt.Errorf("delete draft %s: %w", rec.Id, err)
	}
	s.pub.Draft(account, rec.Id, 0)
	return nil
}

// dropLeftInline removes the inline pictures of the draft that the text named before this save and no longer names:
// a picture taken out of the text must not stay on the draft and count toward the 25 MiB. A picture just uploaded was
// never in the stored text, so a save that comes before the editor has put it in leaves it alone.
func (s *Service) dropLeftInline(d *Draft, next DraftBody) {
	kept := d.Attachments[:0]
	for _, a := range d.Attachments {
		ref := `cid:` + a.ID + `"`
		if a.Inline && strings.Contains(d.Body.HTML, ref) && !strings.Contains(next.HTML, ref) {
			_ = os.Remove(filepath.Join(s.draftDir(d.ID), a.ID+".bin"))
			continue
		}
		kept = append(kept, a)
	}
	d.Attachments = kept
}

// SetDraftRemind keeps (or, with nil, clears) the draft's reminder. It does not make a new version: the reminder is not
// part of the text two people may edit at once, so an open editor's next save is not made stale by it.
func (s *Service) SetDraftRemind(p *household.Person, id string, r *DraftRemind) error {
	mu := s.draftLock(id)
	mu.Lock()
	defer mu.Unlock()
	rec, err := s.loadDraftRecord(p, id)
	if err != nil {
		return err
	}
	d, err := s.draftOf(rec)
	if err != nil {
		return err
	}
	if r != nil {
		if (r.Kind != "in" && r.Kind != "at") || len(r.ID) > 40 || len(r.Label) > 80 || len(r.At) > 40 || len(r.Words) > 120 {
			return fieldErr("remind", "That reminder is not one the Send menu offers.")
		}
		if r.Kind == "at" && r.At == "" {
			return fieldErr("remind", "A picked reminder needs its time.")
		}
	}
	d.Remind = r
	sealed, err := s.sealJSON(draftSealCtx+rec.Id, d)
	if err != nil {
		return err
	}
	rec.Set("sealed", sealed)
	if err := s.app.Save(rec); err != nil {
		return fmt.Errorf("save draft %s: %w", rec.Id, err)
	}
	return nil
}
