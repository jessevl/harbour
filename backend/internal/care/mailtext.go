// @file mailtext.go
// @description The words of the prepared sick mail in English with the household's names, and how a prepared mail is made: a draft in the caller's mail account through the Drafts interface, else a mailto link.
// Used by: sick.go.
//
// Prepared mails are for reading before they go (care.md, "Prepared mails"): nothing here sends.
package care

import (
	"context"
	"net/url"
	"strings"

	"harbour/internal/care/model"
)

// makeDraft makes the draft in the owner's mail account, or gives a mailto link when there is no way to.
func (s *Service) makeDraft(ctx context.Context, owner string, d DraftSpec) (map[string]any, error) {
	if s.deps.Drafts != nil && s.deps.Drafts.HasAccount(ctx, owner) {
		id, err := s.deps.Drafts.CreateDraft(ctx, owner, d)
		if err != nil {
			return nil, err
		}
		return map[string]any{"draft": id}, nil
	}
	esc := func(v string) string { return strings.ReplaceAll(url.QueryEscape(v), "+", "%20") }
	to := make([]string, 0, len(d.To))
	for _, a := range d.To {
		to = append(to, strings.ReplaceAll(esc(a), "%40", "@")) // an address stays one recipient: ? & # , cannot add a header
	}
	return map[string]any{"mailto": "mailto:" + strings.Join(to, ",") + "?subject=" + esc(d.Subject) + "&body=" + esc(d.Body)}, nil
}

// sickMail: "Pip is ill today" to the place the child cannot go to.
func sickMail(w *World, m model.MailSpec, child string, date, today model.Date, asker string) DraftSpec {
	name := w.name(child)
	when, subject := "today, "+dateWords(date), name+" is ill today"
	if date != today {
		when, subject = "on "+dateWords(date), name+" is ill on "+dateWords(date)
	}
	return DraftSpec{
		To: m.To, Subject: subject,
		Body: "Hello " + w.placeName(m.Place) + ",\n\n" + name + " is ill and will not come " + when + ".\n\nKind regards,\n" + shortName(asker),
	}
}
