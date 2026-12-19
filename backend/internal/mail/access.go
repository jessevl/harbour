// @file access.go
// @description Who may read and act on a mail account: a personal account belongs to its owner only, the Home mailbox (no owner) to every adult; kids, helpers and guests have no mail. An account a person may not use does not exist for them (404).
// Used by: accounts.go, routes_accounts.go, and every later mail endpoint (threads, search, drafts) through the same two helpers.
//
// Mail is not per-viewer: there is no level to apply, only membership of the account.
package mail

import (
	"database/sql"
	"errors"
	"fmt"
	"net/http"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
	"ganigeorgiev.com/pocketbase/pocketbase/tools/router"

	"harbour/internal/household"
)

// isHome reports whether the account is the Home mailbox.
func isHome(rec *core.Record) bool { return rec.GetString("owner") == "" }

// canUse reports whether p may read and act on the account: adults, on their own accounts and on the Home mailbox.
func canUse(p *household.Person, rec *core.Record) bool {
	if p == nil || p.Role != household.RoleAdult {
		return false
	}
	return isHome(rec) || rec.GetString("owner") == p.ID
}

func notFound() error { return router.NewNotFoundError("That mail account does not exist.", nil) }

// loadAccount returns the account with this id when p may use it, else a 404 (the account's existence is not told).
func (s *Service) loadAccount(p *household.Person, id string) (*core.Record, error) {
	rec, err := s.app.FindRecordById("mail_accounts", id)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return nil, notFound()
		}
		return nil, fmt.Errorf("find mail account %s: %w", id, err)
	}
	if !canUse(p, rec) {
		return nil, notFound()
	}
	return rec, nil
}

// accountsOf lists the accounts p may use: their own first, then the Home mailbox.
func (s *Service) accountsOf(p *household.Person) ([]*core.Record, error) {
	if p.Role != household.RoleAdult {
		return nil, nil
	}
	var recs []*core.Record
	err := s.app.RecordQuery("mail_accounts").
		AndWhere(dbx.NewExp("owner = {:me} OR owner = ''", dbx.Params{"me": p.ID})).
		OrderBy("(owner = '') ASC", "created ASC", "address ASC").
		All(&recs)
	if err != nil {
		return nil, fmt.Errorf("list mail accounts: %w", err)
	}
	return recs, nil
}

// requireAdmin refuses people who are not admins.
func requireAdmin(p *household.Person, what string) error {
	if !p.Admin {
		return router.NewApiError(http.StatusForbidden, "Only an admin can "+what+".", nil)
	}
	return nil
}
