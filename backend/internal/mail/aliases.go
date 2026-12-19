// @file aliases.go
// @description The addresses an account sends from: its own address, the aliases the person typed (migration 048) and, for a JMAP account, the provider's own Identities (read from the provider, kept ten minutes). A draft names the address it is written from; a reply picks the one the mail was sent to when it is one of these. An alias is not tested: only the provider's acceptance of the first mail proves it may be used.
// Used by: recipients.go (the From list), draft_new.go, drafts.go (the signature follows the address), send.go (the From header and the envelope), accounts_edit.go, routes_accounts.go.
package mail

import (
	"context"
	"fmt"
	"net/mail"
	"strings"
	"sync"
	"time"

	"ganigeorgiev.com/pocketbase/pocketbase/core"

	"harbour/internal/mailsrc"
	"harbour/internal/sanitize"
)

const (
	maxAliases       = 20
	identityCacheTTL = 10 * time.Minute
	identityTimeout  = 4 * time.Second
)

// Alias is one extra address of an account, as stored and as the API shows it.
type Alias struct {
	Address string `json:"address"`
	// Name is the display name; empty means the account's.
	Name string `json:"name"`
	// Signature is the plain text of the alias's own signature; empty means the account's.
	Signature string `json:"signature"`
	// SignatureHTML is the same signature as the compose set's HTML (the rich editor's, its picture a data URI); empty
	// for a plain one or none.
	SignatureHTML string `json:"signatureHtml"`
}

// SenderAddr is one address a draft can be written from.
type SenderAddr struct {
	Address string
	Name    string
	// Signature is the signature's HTML ("" for none).
	Signature string
	// Main is the account's own address; Provider marks a JMAP Identity.
	Main, Provider bool
}

// aliasesOf reads the aliases stored on an account.
func aliasesOf(rec *core.Record) []Alias {
	var out []Alias
	if err := rec.UnmarshalJSONField("aliases", &out); err != nil {
		return nil
	}
	return out
}

// cleanAliases checks what a person typed: valid addresses, no duplicates, none the account's own, bounded text.
func cleanAliases(acc *core.Record, in []Alias) ([]Alias, error) {
	if len(in) > maxAliases {
		return nil, &FieldError{"aliases", fmt.Sprintf("An account can have up to %d extra addresses.", maxAliases)}
	}
	seen := map[string]bool{strings.ToLower(acc.GetString("address")): true}
	out := make([]Alias, 0, len(in))
	for _, a := range in {
		addr := strings.ToLower(strings.TrimSpace(a.Address))
		parsed, err := mail.ParseAddress(addr)
		if err != nil || parsed.Address != addr || strings.ContainsAny(addr, " ,;<>") || !strings.Contains(addr, "@") {
			return nil, &FieldError{"aliases", "“" + strings.TrimSpace(a.Address) + "” is not an email address."}
		}
		if seen[addr] {
			return nil, &FieldError{"aliases", addr + " is already one of this account's addresses."}
		}
		seen[addr] = true
		name := strings.TrimSpace(a.Name)
		if len([]rune(name)) > 100 {
			return nil, &FieldError{"aliases", "A name can have up to 100 letters."}
		}
		if len([]rune(a.Signature)) > 2000 {
			return nil, &FieldError{"aliases", "A signature can have up to 2,000 letters."}
		}
		alias := Alias{Address: addr, Name: name, Signature: strings.TrimRight(a.Signature, " \n")}
		if strings.TrimSpace(a.SignatureHTML) != "" {
			rich, err := sanitize.ComposeSignature(a.SignatureHTML)
			if err != nil {
				return nil, &FieldError{"aliases", "The picture in a signature can be 200 KB, and must be a PNG, JPEG, GIF or WebP."}
			}
			if len([]rune(rich.Text)) > 2000 || len(rich.HTML) > signatureHTMLMax {
				return nil, &FieldError{"aliases", "A signature can have up to 2,000 letters."}
			}
			alias.Signature, alias.SignatureHTML = rich.Text, rich.HTML
		}
		out = append(out, alias)
	}
	return out, nil
}

type identityEntry struct {
	at   time.Time
	list []mailsrc.Identity
}

var (
	identityMu    sync.Mutex
	identityCache = map[string]identityEntry{}
)

// providerIdentities returns the provider's Identities of a JMAP account (none for another protocol, and none when
// the provider cannot be reached: the stored addresses still work). Wildcards ("*@domain") are not addresses to list.
func (s *Service) providerIdentities(ctx context.Context, acc *core.Record) []mailsrc.Identity {
	if acc.GetString("protocol") != "jmap" || s.deps.Dial.JMAP == nil {
		return nil
	}
	identityMu.Lock()
	e, ok := identityCache[acc.Id]
	identityMu.Unlock()
	if ok && time.Since(e.at) < identityCacheTTL {
		return e.list
	}
	ctx, cancel := context.WithTimeout(ctx, identityTimeout)
	defer cancel()
	a, err := s.Account(acc)
	if err != nil {
		return nil
	}
	src, snd, err := s.deps.Dial.JMAP(ctx, a)
	if err != nil {
		return nil
	}
	defer src.Close()
	if snd != nil {
		defer snd.Close()
	}
	lister, ok := src.(mailsrc.IdentityLister)
	if !ok {
		return nil
	}
	all, err := lister.Identities(ctx)
	if err != nil {
		return nil
	}
	var list []mailsrc.Identity
	for _, i := range all {
		if i.Email != "" && !strings.Contains(i.Email, "*") {
			list = append(list, mailsrc.Identity{Email: strings.ToLower(i.Email), Name: i.Name})
		}
	}
	identityMu.Lock()
	identityCache[acc.Id] = identityEntry{at: time.Now(), list: list}
	identityMu.Unlock()
	return list
}

// sendersOf lists the addresses of an account: the main one first, then the typed aliases, then the provider's.
func (s *Service) sendersOf(ctx context.Context, acc *core.Record) []SenderAddr {
	main := SenderAddr{Address: acc.GetString("address"), Name: s.fromOf(acc).Name, Signature: signatureHTML(acc), Main: true}
	out := []SenderAddr{main}
	seen := map[string]bool{strings.ToLower(main.Address): true}
	for _, a := range aliasesOf(acc) {
		sa := SenderAddr{Address: a.Address, Name: firstNonEmpty(a.Name, main.Name), Signature: main.Signature}
		if h := strings.TrimSpace(a.SignatureHTML); h != "" {
			sa.Signature = h
		} else if strings.TrimSpace(a.Signature) != "" {
			sa.Signature = sanitize.ComposeText(strings.TrimSpace(a.Signature)).HTML
		}
		out = append(out, sa)
		seen[strings.ToLower(a.Address)] = true
	}
	for _, i := range s.providerIdentities(ctx, acc) {
		if seen[i.Email] {
			continue
		}
		seen[i.Email] = true
		out = append(out, SenderAddr{Address: i.Email, Name: firstNonEmpty(i.Name, main.Name), Signature: main.Signature, Provider: true})
	}
	return out
}

// senderFor finds the address of an account a draft names ("" is the main one); an address the account no longer
// has falls back to the main one.
func (s *Service) senderFor(ctx context.Context, acc *core.Record, address string) SenderAddr {
	list := s.sendersOf(ctx, acc)
	for _, a := range list {
		if address != "" && strings.EqualFold(a.Address, address) {
			return a
		}
	}
	return list[0]
}

// addressOwned reports whether address is one of the account's (main, typed or provider's), for the reply's pick.
func (s *Service) addressOwned(ctx context.Context, acc *core.Record, address string) (SenderAddr, bool) {
	for _, a := range s.sendersOf(ctx, acc) {
		if strings.EqualFold(a.Address, address) {
			return a, true
		}
	}
	return SenderAddr{}, false
}
