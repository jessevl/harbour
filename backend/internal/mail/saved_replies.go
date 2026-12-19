// @file saved_replies.go
// @description Saved replies (docs/api/compose.md "Saved replies"): snippets of rich text an adult inserts into a mail from the compose toolbar. Each is a person's own (only they see and change it) or shared, the Home mailbox's (`shared`: every adult sees, uses and edits it). The body is kept in the compose set (sanitize.Compose, as a draft's is): canonical HTML and the plain text read from it.
// Used by: routes_saved.go.
package mail

import (
	"fmt"
	"strings"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
	"ganigeorgiev.com/pocketbase/pocketbase/tools/router"

	"harbour/internal/household"
	"harbour/internal/sanitize"
)

const (
	// maxSavedReplies is how many replies one list (a person's, or the shared one) may hold.
	maxSavedReplies = 200
	// maxReplyText bounds a reply's text; its HTML may be twice as long (the stored fields allow 20,000 and 40,000).
	maxReplyText = 20_000
)

// SavedReply is one saved reply.
type SavedReply struct {
	ID      string    `json:"id"`
	Name    string    `json:"name"`
	Shared  bool      `json:"shared"`
	Body    DraftBody `json:"body"`
	Updated string    `json:"updated"`
}

// savedReplyInput is the body of POST and PATCH /api/mail/replies.
type savedReplyInput struct {
	Name   *string    `json:"name"`
	Body   *DraftBody `json:"body"`
	Shared *bool      `json:"shared"`
}

func savedReplyOf(r *core.Record) SavedReply {
	return SavedReply{ID: r.Id, Name: r.GetString("name"), Shared: r.GetString("owner") == "",
		Body: DraftBody{Text: r.GetString("text"), HTML: r.GetString("html")}, Updated: r.GetDateTime("updated").Time().UTC().Format("2006-01-02T15:04:05Z")}
}

// SavedReplies lists the person's own replies, then the shared ones, each by name.
func (s *Service) SavedReplies(p *household.Person) ([]SavedReply, error) {
	out := []SavedReply{}
	for _, owner := range []string{p.ID, ""} {
		recs, err := s.app.FindRecordsByFilter("mail_saved_replies", "owner = {:o}", "name", 0, 0, dbx.Params{"o": owner})
		if err != nil {
			return nil, fmt.Errorf("list saved replies: %w", err)
		}
		for _, r := range recs {
			out = append(out, savedReplyOf(r))
		}
	}
	return out, nil
}

// replyBody reduces a reply's body to the compose set; an empty one is refused.
func replyBody(b DraftBody) (DraftBody, error) {
	if len(b.Text) > maxReplyText || len(b.HTML) > 2*maxReplyText {
		return b, &FieldError{"body", "A saved reply has up to 20,000 letters."}
	}
	var rich sanitize.Rich
	switch {
	case strings.TrimSpace(b.HTML) != "":
		rich = sanitize.Compose(b.HTML)
	case strings.TrimSpace(b.Text) != "":
		rich = sanitize.ComposeText(b.Text)
	}
	if strings.TrimSpace(rich.Text) == "" {
		return b, &FieldError{"body", "Write the reply first."}
	}
	if len(rich.Text) > maxReplyText || len(rich.HTML) > 2*maxReplyText {
		return b, &FieldError{"body", "A saved reply has up to 20,000 letters."}
	}
	return DraftBody{Text: rich.Text, HTML: rich.HTML}, nil
}

// SaveReply makes (id empty) or changes a saved reply. A person changes their own; any adult changes a shared one.
// `shared` moves a reply between the person's list and the shared one.
func (s *Service) SaveReply(p *household.Person, id string, in savedReplyInput) (SavedReply, error) {
	var rec *core.Record
	if id != "" {
		r, err := s.app.FindRecordById("mail_saved_replies", id)
		if err != nil || (r.GetString("owner") != "" && r.GetString("owner") != p.ID) {
			return SavedReply{}, router.NewNotFoundError("That saved reply does not exist.", nil)
		}
		rec = r
	} else if in.Name == nil || in.Body == nil {
		return SavedReply{}, &FieldError{"name", "A saved reply needs a name and its text."}
	}
	if in.Name != nil {
		name := strings.TrimSpace(*in.Name)
		if name == "" || len([]rune(name)) > 100 {
			return SavedReply{}, &FieldError{"name", "A name has 1 to 100 letters."}
		}
		in.Name = &name
	}
	var body DraftBody
	if in.Body != nil {
		var err error
		if body, err = replyBody(*in.Body); err != nil {
			return SavedReply{}, err
		}
	}
	if rec == nil {
		col, err := s.app.FindCollectionByNameOrId("mail_saved_replies")
		if err != nil {
			return SavedReply{}, fmt.Errorf("find mail_saved_replies: %w", err)
		}
		rec = core.NewRecord(col)
		rec.Set("owner", p.ID)
	}
	owner := rec.GetString("owner")
	if in.Shared != nil {
		owner = p.ID
		if *in.Shared {
			owner = ""
		}
	}
	if rec.IsNew() || owner != rec.GetString("owner") {
		var n int
		_ = s.app.DB().NewQuery("SELECT COUNT(*) FROM mail_saved_replies WHERE owner = {:o}").Bind(dbx.Params{"o": owner}).Row(&n)
		if n >= maxSavedReplies {
			return SavedReply{}, &FieldError{"shared", fmt.Sprintf("That list has %d saved replies; remove one first.", maxSavedReplies)}
		}
	}
	rec.Set("owner", owner)
	if in.Name != nil {
		rec.Set("name", *in.Name)
	}
	if in.Body != nil {
		rec.Set("html", body.HTML)
		rec.Set("text", body.Text)
	}
	if err := s.app.Save(rec); err != nil {
		return SavedReply{}, fmt.Errorf("save saved reply: %w", err)
	}
	return savedReplyOf(rec), nil
}

// DeleteReply removes a saved reply: the person's own, or a shared one.
func (s *Service) DeleteReply(p *household.Person, id string) error {
	r, err := s.app.FindRecordById("mail_saved_replies", id)
	if err != nil || (r.GetString("owner") != "" && r.GetString("owner") != p.ID) {
		return router.NewNotFoundError("That saved reply does not exist.", nil)
	}
	if err := s.app.Delete(r); err != nil {
		return fmt.Errorf("delete saved reply %s: %w", id, err)
	}
	return nil
}
