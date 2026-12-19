// @file recipients.go
// @description Who a message goes to (compose.md, "Recipients" and "From"): a home expands to its adult members that have an address when the message is built, and GET /api/mail/from lists the addresses the caller can send from. The suggestions are in recipients_suggest.go.
// Used by: send.go (expandRecipients), routes_compose.go.
package mail

import (
	"context"
	"fmt"
	"net/mail"
	"strings"

	"harbour/internal/household"
)

// parseAddr checks one address; a header-injecting or malformed one is refused.
func parseAddr(field, name, address string) (mail.Address, error) {
	a, err := mail.ParseAddress(strings.TrimSpace(address))
	if err != nil || strings.ContainsAny(address, "\r\n") || a.Address == "" {
		return mail.Address{}, fieldErr(field, fmt.Sprintf("%q is not an e-mail address.", address))
	}
	if name != "" && !strings.ContainsAny(name, "\r\n") {
		a.Name = strings.TrimSpace(name)
	}
	return *a, nil
}

// expandRecipients turns recipients into addresses: a home becomes its members (those with an address), people stay.
// The same address is listed once.
func expandRecipients(field string, rs []Recipient) ([]mail.Address, error) {
	var out []mail.Address
	seen := map[string]bool{}
	add := func(name, address string) error {
		a, err := parseAddr(field, name, address)
		if err != nil {
			return err
		}
		if k := strings.ToLower(a.Address); !seen[k] {
			seen[k] = true
			out = append(out, a)
		}
		return nil
	}
	for _, r := range rs {
		if r.Home != "" {
			n := 0
			for _, m := range r.Members {
				if strings.TrimSpace(m.Address) == "" {
					continue
				}
				if err := add(m.Name, m.Address); err != nil {
					return nil, err
				}
				n++
			}
			if n == 0 {
				return nil, fieldErr(field, fmt.Sprintf("%s has nobody with an e-mail address.", firstNonEmpty(r.Name, "That home")))
			}
			continue
		}
		if err := add(r.Name, r.Address); err != nil {
			return nil, err
		}
	}
	return out, nil
}

// FromView is one address the person can send from.
type FromView struct {
	Account string `json:"account"`
	Address string `json:"address"`
	Name    string `json:"name"`
	Home    bool   `json:"home"`
	// Alias is true for every address but the account's own (a typed alias or a provider Identity).
	Alias bool `json:"alias"`
}

// From lists the addresses the caller can send from: their own accounts, then the Home mailbox.
func (s *Service) From(ctx context.Context, p *household.Person) ([]FromView, error) {
	accs, err := s.accountsOf(p)
	if err != nil {
		return nil, err
	}
	var own, home []FromView
	for _, a := range accs {
		for _, sa := range s.sendersOf(ctx, a) {
			v := FromView{Account: a.Id, Address: sa.Address, Name: sa.Name, Home: isHome(a), Alias: !sa.Main}
			if v.Home {
				if v.Name == "" {
					v.Name = "Home mailbox"
				}
				home = append(home, v)
			} else {
				if v.Name == "" {
					v.Name = p.Name
				}
				own = append(own, v)
			}
		}
	}
	return append(own, home...), nil
}
