// @file saved_searches.go
// @description Saved searches (docs/api/mail.md "Saved searches"): a person's searches pinned under Pinned in the mail pane, kept per person on the server so every device shows them. A saved search is the search as typed in the field (words and `from:`, `to:`, `has:attachment`, `after:`, `before:`, `in:`, `is:` filters), a name and an account or none; the app reads the text again when the pin is opened, so the server never parses it.
// Used by: routes_saved.go.
package mail

import (
	"fmt"
	"strings"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
	"ganigeorgiev.com/pocketbase/pocketbase/tools/router"

	"harbour/internal/household"
)

// maxSavedSearches is how many searches one person may pin.
const maxSavedSearches = 50

// SavedSearch is one pinned search.
type SavedSearch struct {
	ID      string `json:"id"`
	Name    string `json:"name"`
	Query   string `json:"query"`
	Account string `json:"account"`
}

// savedSearchInput is the body of POST /api/mail/searches.
type savedSearchInput struct {
	Name    string `json:"name"`
	Query   string `json:"query"`
	Account string `json:"account"`
}

func savedSearchOf(r *core.Record) SavedSearch {
	return SavedSearch{ID: r.Id, Name: r.GetString("name"), Query: r.GetString("query"), Account: r.GetString("account")}
}

// SavedSearches lists the person's pinned searches in the order they were pinned.
func (s *Service) SavedSearches(p *household.Person) ([]SavedSearch, error) {
	recs, err := s.app.FindRecordsByFilter("mail_saved_searches", "person = {:p}", "created", 0, 0, dbx.Params{"p": p.ID})
	if err != nil {
		return nil, fmt.Errorf("list saved searches: %w", err)
	}
	out := make([]SavedSearch, 0, len(recs))
	for _, r := range recs {
		out = append(out, savedSearchOf(r))
	}
	return out, nil
}

// SaveSearch pins a search. The name is the search itself when none is given; the same search (and account) pinned
// twice answers the pin there is.
func (s *Service) SaveSearch(p *household.Person, in savedSearchInput) (SavedSearch, bool, error) {
	in.Query, in.Name = strings.TrimSpace(in.Query), strings.TrimSpace(in.Name)
	switch {
	case in.Query == "":
		return SavedSearch{}, false, &FieldError{"query", "Search for something first."}
	case len([]rune(in.Query)) > 500:
		return SavedSearch{}, false, &FieldError{"query", "A saved search has up to 500 letters."}
	case len([]rune(in.Name)) > 100:
		return SavedSearch{}, false, &FieldError{"name", "A name has up to 100 letters."}
	}
	if in.Name == "" {
		in.Name = in.Query
		if r := []rune(in.Name); len(r) > 100 {
			in.Name = string(r[:99]) + "…"
		}
	}
	if in.Account != "" {
		if _, err := s.loadAccount(p, in.Account); err != nil {
			return SavedSearch{}, false, err
		}
	}
	have, err := s.SavedSearches(p)
	if err != nil {
		return SavedSearch{}, false, err
	}
	for _, h := range have {
		if h.Query == in.Query && h.Account == in.Account {
			return h, false, nil
		}
	}
	if len(have) >= maxSavedSearches {
		return SavedSearch{}, false, &FieldError{"query", fmt.Sprintf("You have %d saved searches; remove one first.", maxSavedSearches)}
	}
	col, err := s.app.FindCollectionByNameOrId("mail_saved_searches")
	if err != nil {
		return SavedSearch{}, false, fmt.Errorf("find mail_saved_searches: %w", err)
	}
	r := core.NewRecord(col)
	r.Set("person", p.ID)
	r.Set("name", in.Name)
	r.Set("query", in.Query)
	r.Set("account", in.Account)
	if err := s.app.Save(r); err != nil {
		return SavedSearch{}, false, fmt.Errorf("save search: %w", err)
	}
	return savedSearchOf(r), true, nil
}

// DeleteSavedSearch unpins one of the person's searches; another person's is not found.
func (s *Service) DeleteSavedSearch(p *household.Person, id string) error {
	r, err := s.app.FindRecordById("mail_saved_searches", id)
	if err != nil || r.GetString("person") != p.ID {
		return router.NewNotFoundError("That saved search does not exist.", nil)
	}
	if err := s.app.Delete(r); err != nil {
		return fmt.Errorf("delete saved search %s: %w", id, err)
	}
	return nil
}
