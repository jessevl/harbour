// @file fixed.go
// @description Fixed: a Discoverer that answers from a table by domain and never touches the network. HARBOUR_FAKE=1 uses it so the seed's accounts can be added in the app without DNS or HTTP.
// Used by: internal/server (fake mode wiring), internal/seed.
package discover

import (
	"context"
	"fmt"
	"net/mail"
	"strings"
)

// Fixed maps a mail domain to its settings.
type Fixed map[string]Settings

// Discover returns the settings of the address's domain, or ErrNotFound.
func (f Fixed) Discover(_ context.Context, address string) (Settings, error) {
	address = strings.ToLower(strings.TrimSpace(address))
	if a, err := mail.ParseAddress(address); err != nil || a.Address != address {
		return Settings{}, fmt.Errorf("%q is not an e-mail address", address)
	}
	_, domain, _ := strings.Cut(address, "@")
	s, ok := f[domain]
	if !ok {
		return Settings{}, ErrNotFound
	}
	s.Address, s.Username = address, address
	if s.Source == "" {
		s.Source = "provider"
	}
	return s, nil
}
