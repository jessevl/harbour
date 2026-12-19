// @file profile.go
// @description The Apple configuration profile (.mobileconfig) behind the setup QR code: sealed passwords, a one-time token, a plist written by hand.
// Used by: internal/devices (Create seals, Profile opens), routes.go (GET /api/devices/setup/{token}).
//
// The profile holds a CalDAV account and a CardDAV account for the Family book, and a second CardDAV account for Only
// mine when the device has a companion. It is unsigned, so iOS shows it as "Unverified" (PHONES.md). The token is 128
// random bits; only its SHA-256 is stored, with an expiry ten minutes ahead. The first fetch, the expiry and a
// revoke each clear the token, the sealed passwords and the expiry, so a second fetch answers 404.
package devices

import (
	"bytes"
	"context"
	"crypto/rand"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"encoding/xml"
	"errors"
	"fmt"
	"net/url"
	"strconv"
	"strings"

	"ganigeorgiev.com/pocketbase/dbx"

	"harbour/internal/secrets"
)

// setupPayload is what waits sealed: the device password and, for an Apple device with both books, its companion's.
type setupPayload struct {
	Device    string `json:"device"`
	Companion string `json:"companion,omitempty"`
}

func companionIDPassword(id, secret string) string {
	if id == "" {
		return ""
	}
	return id + "." + secret
}

func sealedString(box *secrets.Box, payload []byte, deviceID string) (string, error) {
	sealed, err := box.Seal(payload, "device-setup:"+deviceID)
	if err != nil {
		return "", fmt.Errorf("seal device setup: %w", err)
	}
	return hex.EncodeToString(sealed), nil
}

// Profile returns the profile of the device whose setup token this is, once. ErrNotFound means unknown, used,
// expired or revoked. origin is the address of the request, used when no server address is set.
func (s *Service) Profile(ctx context.Context, token, origin string) ([]byte, error) {
	if len(token) != 32 {
		return nil, ErrNotFound
	}
	sum := sha256.Sum256([]byte(token))
	hash := hex.EncodeToString(sum[:])
	var row struct {
		ID          string `db:"id"`
		User        string `db:"user"`
		ExpiresAt   string `db:"setupExpiresAt"`
		SetupSealed string `db:"setupSealed"`
		Email       string `db:"email"`
	}
	err := s.app.DB().NewQuery(`SELECT d.id AS id, d.user AS user, d.setupSealed AS setupSealed, d.setupExpiresAt AS setupExpiresAt, COALESCE(u.email, '') AS email
		FROM devices d JOIN users u ON u.id = d.user WHERE d.setupHash = {:h} AND d.setupHash != '' AND d.revokedAt = ''`).Bind(dbx.Params{"h": hash}).One(&row)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, fmt.Errorf("find setup token: %w", err)
	}
	// Whatever happens next, the token is spent.
	res, err := s.app.DB().NewQuery("UPDATE devices SET setupHash = '', setupSealed = '', setupExpiresAt = '' WHERE id = {:id} AND setupHash = {:h}").
		Bind(dbx.Params{"id": row.ID, "h": hash}).Execute()
	if err != nil {
		return nil, fmt.Errorf("spend setup token: %w", err)
	}
	if n, _ := res.RowsAffected(); n != 1 {
		return nil, ErrNotFound // another request took it
	}
	if row.ExpiresAt == "" || row.ExpiresAt < dateString(s.now()) {
		return nil, ErrNotFound
	}
	box, err := secrets.ForApp(s.app)
	if err != nil {
		return nil, err
	}
	sealed, err := hex.DecodeString(row.SetupSealed)
	if err != nil {
		return nil, ErrNotFound
	}
	plain, err := box.Open(sealed, "device-setup:"+row.ID)
	if err != nil {
		return nil, ErrNotFound
	}
	var pw setupPayload
	if err := json.Unmarshal(plain, &pw); err != nil {
		return nil, ErrNotFound
	}
	base := s.publicURL()
	if base == "" {
		base = strings.TrimRight(origin, "/")
	}
	if base == "" {
		return nil, ErrNotFound
	}
	username := row.Email
	if username == "" {
		username = row.User
	}
	return buildProfile(base, row.User, username, row.ID, pw), nil
}

// buildProfile writes the plist.
func buildProfile(base, userID, username, deviceID string, pw setupPayload) []byte {
	u, _ := url.Parse(base)
	host, port, ssl := u.Hostname(), 443, u.Scheme == "https"
	if !ssl {
		port = 80
	}
	if p := u.Port(); p != "" {
		port, _ = strconv.Atoi(p)
	}
	principal := "/dav/principals/" + userID + "/"

	var b bytes.Buffer
	b.WriteString(xml.Header)
	b.WriteString(`<!DOCTYPE plist PUBLIC "-//Apple//DTD PLIST 1.0//EN" "http://www.apple.com/DTDs/PropertyList-1.0.dtd">` + "\n")
	b.WriteString(`<plist version="1.0">` + "\n")
	dict := func(indent string, entries ...[2]string) {
		b.WriteString(indent + "<dict>\n")
		for _, e := range entries {
			b.WriteString(indent + "\t<key>" + esc(e[0]) + "</key>\n" + indent + "\t" + e[1] + "\n")
		}
		b.WriteString(indent + "</dict>\n")
	}
	str := func(s string) string { return "<string>" + esc(s) + "</string>" }
	num := func(n int) string { return "<integer>" + strconv.Itoa(n) + "</integer>" }
	boolean := func(v bool) string {
		if v {
			return "<true/>"
		}
		return "<false/>"
	}

	id := "me.harbour.dav." + deviceID
	b.WriteString("<dict>\n\t<key>PayloadContent</key>\n\t<array>\n")
	account := func(kind, suffix, label, password string) {
		prefix := "CalDAV"
		typ := "com.apple.caldav.account"
		if kind == "card" {
			prefix, typ = "CardDAV", "com.apple.carddav.account"
		}
		dict("\t\t",
			[2]string{prefix + "AccountDescription", str(label)},
			[2]string{prefix + "HostName", str(host)},
			[2]string{prefix + "Port", num(port)},
			[2]string{prefix + "UseSSL", boolean(ssl)},
			[2]string{prefix + "Username", str(username)},
			[2]string{prefix + "Password", str(password)},
			[2]string{prefix + "PrincipalURL", str(principal)},
			[2]string{"PayloadType", str(typ)},
			[2]string{"PayloadVersion", num(1)},
			[2]string{"PayloadIdentifier", str(id + "." + suffix)},
			[2]string{"PayloadUUID", str(newUUID())},
			[2]string{"PayloadDisplayName", str(label)},
			[2]string{"PayloadDescription", str(label)},
		)
	}
	account("cal", "caldav", "Harbour", pw.Device)
	account("card", "carddav", "Harbour", pw.Device)
	if pw.Companion != "" {
		account("card", "carddav-mine", "Harbour (Only mine)", pw.Companion)
	}
	b.WriteString("\t</array>\n")
	for _, e := range [][2]string{
		{"PayloadDisplayName", str("Harbour")},
		{"PayloadDescription", str("Your Harbour calendars and contacts.")},
		{"PayloadIdentifier", str(id)},
		{"PayloadOrganization", str("Harbour")},
		{"PayloadRemovalDisallowed", boolean(false)},
		{"PayloadType", str("Configuration")},
		{"PayloadUUID", str(newUUID())},
		{"PayloadVersion", num(1)},
	} {
		b.WriteString("\t<key>" + e[0] + "</key>\n\t" + e[1] + "\n")
	}
	b.WriteString("</dict>\n</plist>\n")
	return b.Bytes()
}

func esc(s string) string {
	var b bytes.Buffer
	_ = xml.EscapeText(&b, []byte(s))
	return b.String()
}

func newUUID() string {
	var u [16]byte
	_, _ = rand.Read(u[:])
	u[6] = u[6]&0x0f | 0x40
	u[8] = u[8]&0x3f | 0x80
	h := strings.ToUpper(hex.EncodeToString(u[:]))
	return h[0:8] + "-" + h[8:12] + "-" + h[12:16] + "-" + h[16:20] + "-" + h[20:]
}
