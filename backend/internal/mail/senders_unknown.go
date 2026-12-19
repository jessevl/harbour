// @file senders_unknown.go
// @description Senders not in Contacts: people, not automated senders, who wrote to the caller's accounts in the last 90 days and whose address is on no card the caller reads, most messages first. New contact's side panel offers them.
// Used by: routes_index.go.
package mail

import (
	"context"
	"fmt"
	"time"

	"ganigeorgiev.com/pocketbase/dbx"

	"harbour/internal/household"
)

// unknownWindow is how far back unknown senders are looked for.
const unknownWindow = 90 * 24 * time.Hour

// UnknownSenders lists the senders the caller has no card for.
func (s *Service) UnknownSenders(p *household.Person, limit int) ([]UnknownSender, error) {
	accs, err := s.accountsOf(p)
	if err != nil {
		return nil, err
	}
	out := []UnknownSender{}
	if len(accs) == 0 {
		return out, nil
	}
	params := dbx.Params{"me": p.ID, "from": ledgerTime(time.Now().Add(-unknownWindow)), "limit": limit * 3}
	acc := ""
	for i, a := range accs {
		k := fmt.Sprintf("a%d", i)
		if i > 0 {
			acc += ","
		}
		acc += "{:" + k + "}"
		params[k] = a.Id
	}
	var rows []struct {
		Address string `db:"fromAddr"`
		Name    string `db:"name"`
		N       int    `db:"n"`
		Last    string `db:"last"`
	}
	err = s.app.DB().NewQuery(`SELECT m.fromAddr, MAX(m.fromName) AS name, COUNT(*) AS n, MAX(m.date) AS last
		FROM mail_messages m
		WHERE m.account IN (` + acc + `) AND m.own = FALSE AND m.automated = FALSE AND m.draft = FALSE AND m.fromAddr != '' AND m.date >= {:from}
		AND NOT EXISTS (SELECT 1 FROM dav_contact_keys k JOIN dav_collections c ON c.id = k.collection
			WHERE k.kind = 'email' AND k.value = m.fromAddr AND (c.owner = '' OR c.owner = {:me}))
		GROUP BY m.fromAddr ORDER BY n DESC, last DESC LIMIT {:limit}`).Bind(params).All(&rows)
	if err != nil {
		return nil, fmt.Errorf("list unknown senders: %w", err)
	}
	own := map[string]bool{}
	if cenv, err := s.loadClassifyEnv(s.app, accs[0]); err == nil {
		own = cenv.own
	}
	loc := s.householdZone()
	for _, r := range rows {
		if own[r.Address] || s.cards.Sender(context.Background(), r.Address) != nil {
			continue
		}
		last := r.Last
		if t, err := time.Parse("2006-01-02 15:04:05.000Z", r.Last); err == nil {
			last = t.In(loc).Format(time.RFC3339)
		}
		out = append(out, UnknownSender{Address: r.Address, Name: r.Name, Messages: r.N, Last: last})
		if len(out) == limit {
			break
		}
	}
	return out, nil
}
