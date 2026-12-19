// @file purpose.go
// @description The purpose of a sign-in ({calendar, contacts, mail, returnTo}) shared by Google, iCloud and CalDAV: its checks, the permissions and consented parts it gives a connector, and the last step of a finished sign-in (the first check and the contacts move).
// Used by: connectors/google, connectors/icloud.
//
// Microsoft keeps its own copy of the type from before these providers existed; the shapes are the same (docs/api/connectors.md,
// Connecting).
package connectors

import (
	"context"
	"errors"
	"net/url"
	"strings"

	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// Purpose is what a person asked a sign-in to set up.
type Purpose struct {
	Calendar bool   `json:"calendar"`
	Contacts string `json:"contacts"` // keep, move or none
	Mail     bool   `json:"mail"`
	ReturnTo string `json:"returnTo"`
}

// Validate normalises Contacts and refuses a purpose with nothing in it or a returnTo that leaves this server.
func (p *Purpose) Validate() error {
	switch p.Contacts {
	case "", "none":
		p.Contacts = "none"
	case "keep", "move":
	default:
		return &ValidationError{Field: "contacts", Message: "keep, move or none"}
	}
	if !p.Calendar && !p.Mail && p.Contacts == "none" {
		return &ValidationError{Field: "calendar", Message: "choose calendar, contacts or mail"}
	}
	if p.ReturnTo != "" && !LocalPath(p.ReturnTo) {
		return &ValidationError{Field: "returnTo", Message: "a path on this server"}
	}
	return nil
}

// Grants returns the permissions a connector gets for the purpose and the parts it consented to ("calendar", "contacts",
// "mail"). A contacts move connects them read-only: Harbour copies them once and never writes to the provider.
func (p Purpose) Grants() (Permissions, string) {
	perms := Permissions{Calendar: "none", Contacts: "none", Mail: p.Mail}
	var parts []string
	if p.Calendar {
		perms.Calendar = "write"
		parts = append(parts, "calendar")
	}
	switch p.Contacts {
	case "keep":
		perms.Contacts = "write"
	case "move":
		perms.Contacts = "read"
	}
	if perms.Contacts != "none" {
		parts = append(parts, "contacts")
	}
	if p.Mail {
		parts = append(parts, "mail")
	}
	return perms, strings.Join(parts, ",")
}

// Consented says whether a connection's sign-in asked for a part; a connector from before the record counts as having all.
func Consented(c *Conn, part string) bool {
	list, ok := c.Tokens.Extra["parts"]
	if !ok {
		return true
	}
	for _, p := range strings.Split(list, ",") {
		if p == part {
			return true
		}
	}
	return false
}

// FinishSetup does the last steps of a finished sign-in: the first check now (so a move has something to copy; failures are the
// connector's state) and, for "Move them into Harbour", the move job. It returns the flow error code: "" or "move".
func (r *Registry) FinishSetup(ctx context.Context, rec *core.Record, p Purpose) string {
	perms, _ := p.Grants()
	if p.Calendar || perms.Contacts != "none" {
		_, _ = r.Sync(ctx, rec.Id)
	}
	if p.Contacts == "move" {
		if _, err := r.StartMove(ctx, rec, false, true); err != nil && !errors.Is(err, ErrMoveRunning) {
			return "move"
		}
	}
	return ""
}

// LocalPath reports whether s is a path on this server that a browser cannot read as another site: one leading slash,
// no scheme or host, and no backslash, percent-encoded backslash, space or control character (browsers drop tabs and
// newlines and turn a backslash into a slash, so "/\tevil.test" would become "//evil.test").
func LocalPath(s string) bool {
	if !strings.HasPrefix(s, "/") || strings.HasPrefix(s, "//") || strings.Contains(strings.ToLower(s), "%5c") {
		return false
	}
	for _, r := range s {
		if r <= ' ' || r == 0x7f || r == '\\' {
			return false
		}
	}
	u, err := url.Parse(s)
	return err == nil && u.Scheme == "" && u.Host == "" && !u.IsAbs()
}
