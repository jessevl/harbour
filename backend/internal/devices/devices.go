// @file devices.go
// @description Device passwords: creation (with the Apple companion), verification (bcrypt behind a verified-digest cache), the lastSeen throttle, revoking and the daily purge.
// Used by: internal/dav (Verify, Touch), internal/server (RegisterRoutes), the dav-purge job (PurgeRevoked).
//
// A password looks like "<device id>.<secret>". The id lets verification find the row with one primary key lookup, and
// the secret carries 160 random bits, so the slow hash is a second line of defence. Verifying with bcrypt on every
// request would cost about 50 ms each, so a verified password is remembered (as a SHA-256 of the whole string together
// with the stored hash it matched) until the row changes or the process restarts. The row is read on every request, so
// revoking, which clears the hash, takes effect at once. A device
// carries the address books it may see and a platform, revoked rows stay listed for 30 days, and an Apple device with
// both books gets a companion row for Only mine (docs/api/devices.md).
package devices

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"database/sql"
	"encoding/base32"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"net/url"
	"strings"
	"sync"
	"time"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
	"ganigeorgiev.com/pocketbase/pocketbase/tools/router"
	"golang.org/x/crypto/bcrypt"

	"harbour/internal/household"
	"harbour/internal/secrets"
)

const (
	secretBytes = 20
	// MaxLive is how many live devices one person may have.
	MaxLive = 20
	// lastSeenEvery limits how often a busy client writes lastSeenAt.
	lastSeenEvery = time.Minute
	// SetupTTL is how long the QR code of an Apple profile works.
	SetupTTL = 10 * time.Minute
	// RevokedKept is how long a revoked device stays in the list.
	RevokedKept = 30 * 24 * time.Hour
	dateLayout  = "2006-01-02 15:04:05.000Z"
)

// compareHash is bcrypt; tests swap it to count how often a password is really hashed.
var compareHash = bcrypt.CompareHashAndPassword

var secretEncoding = base32.StdEncoding.WithPadding(base32.NoPadding)

// ErrNotFound is returned for a device that does not exist or is not the caller's.
var ErrNotFound = errors.New("devices: not found")

// Credential is a verified device password.
type Credential struct {
	DeviceID, UserID, Books string // Books: all, family, mine
}

// CreateInput is what a person gives when adding a device. Origin is the address the browser used (scheme and host);
// it is the server address when none is set (HARBOUR_PUBLIC_URL or the household's own).
type CreateInput struct{ Name, Platform, Books, Origin string }

// Device is a device as the list shows it. The hash never leaves the server.
type Device struct {
	ID         string `json:"id" db:"id"`
	Name       string `json:"name" db:"name"`
	Platform   string `json:"platform" db:"platform"`
	Books      string `json:"books" db:"books"`
	Created    string `json:"created" db:"created"`
	LastSeenAt string `json:"lastSeenAt" db:"lastSeenAt"`
	LastClient string `json:"lastClient" db:"lastClient"`
	RevokedAt  string `json:"revokedAt" db:"revokedAt"`
	Companion  string `json:"companion" db:"companion"`
}

// QR is what the page draws as a QR code.
type QR struct {
	Kind string `json:"kind"` // apple-profile, davx5 or url
	Text string `json:"text"`
}

// Created is the answer to creating a device; the password is shown once.
type Created struct {
	Device     Device `json:"device"`
	Username   string `json:"username"`
	Password   string `json:"password"`
	Server     string `json:"server"`
	QR         QR     `json:"qr"`
	ProfileURL string `json:"profileUrl"`
}

// Service creates and verifies device passwords.
type Service struct {
	app       core.App
	publicURL func() string
	now       func() time.Time

	mu       sync.Mutex
	verified map[string]verifiedEntry // by device id
	touched  map[string]time.Time     // by device id: when lastSeenAt was last written
}

type verifiedEntry struct {
	digest [sha256.Size]byte
	hash   string
}

// New returns the device service. publicURL returns the server address people reach Harbour at ("" when unset).
func New(app core.App, publicURL func() string) *Service {
	return &Service{app: app, publicURL: publicURL, now: time.Now, verified: map[string]verifiedEntry{}, touched: map[string]time.Time{}}
}

// PublicURL returns a publicURL function: the configured address (HARBOUR_PUBLIC_URL), else the household's own.
func PublicURL(app core.App, configured string) func() string {
	return func() string { return household.PublicURL(app, configured) }
}

var (
	platforms = map[string]bool{"ios": true, "macos": true, "android": true, "thunderbird": true, "other": true}
	bookSets  = map[string]bool{"all": true, "family": true, "mine": true}
)

func apiError(status int, msg string) error {
	return router.NewApiError(status, msg, nil)
}

// nameError is the 400 of a name out of bounds, naming the field (data.name) so the form can mark it.
func nameError() error {
	return router.NewBadRequestError("Give the device a name of 1 to 100 characters.", map[string]any{"name": "1 to 100 characters"})
}

func newSecret() (secret, hash string, err error) {
	raw := make([]byte, secretBytes)
	if _, err := rand.Read(raw); err != nil {
		return "", "", fmt.Errorf("generate device password: %w", err)
	}
	secret = strings.ToLower(secretEncoding.EncodeToString(raw))
	h, err := bcrypt.GenerateFromPassword([]byte(secret), bcrypt.DefaultCost)
	if err != nil {
		return "", "", fmt.Errorf("hash device password: %w", err)
	}
	return secret, string(h), nil
}

func dateString(t time.Time) string { return t.UTC().Format(dateLayout) }

// Create stores a new device for the owner and returns its password, shown once. An adult's iOS or macOS device with
// all books gets a companion row for Only mine, made in the same transaction.
func (s *Service) Create(ctx context.Context, owner *household.Person, in CreateInput) (*Created, error) {
	in.Name = strings.TrimSpace(in.Name)
	if owner.Role != household.RoleAdult {
		return nil, apiError(403, "A kid has no device password: a kid does not sign in.")
	}
	if in.Books == "" {
		in.Books = "all"
	}
	switch {
	case in.Name == "" || len([]rune(in.Name)) > 100:
		return nil, nameError()
	case !platforms[in.Platform]:
		return nil, apiError(400, "Platform must be ios, macos, android, thunderbird or other.")
	case !bookSets[in.Books]:
		return nil, apiError(400, "Books must be all, family or mine.")
	}
	base := s.publicURL()
	if base == "" {
		base = strings.TrimRight(in.Origin, "/")
	}
	if base == "" {
		return nil, apiError(409, "Harbour does not know its own address: the admin sets HARBOUR_PUBLIC_URL on the server.")
	}
	var live int
	err := s.app.DB().NewQuery("SELECT COUNT(*) FROM devices WHERE user = {:u} AND revokedAt = '' AND companion = ''").Bind(dbx.Params{"u": owner.ID}).Row(&live)
	if err != nil {
		return nil, fmt.Errorf("count devices: %w", err)
	}
	if live >= MaxLive {
		return nil, apiError(400, fmt.Sprintf("At most %d devices; revoke one you no longer use.", MaxLive))
	}

	apple := in.Platform == "ios" || in.Platform == "macos"
	withCompanion := apple && in.Books == "all"
	books := in.Books
	if withCompanion {
		books = "family"
	}
	secret, hash, err := newSecret()
	if err != nil {
		return nil, err
	}
	var companionSecret, companionHash string
	if withCompanion {
		if companionSecret, companionHash, err = newSecret(); err != nil {
			return nil, err
		}
	}

	var token, setupHash, sealed string
	var expires time.Time
	var mainID, companionID string
	if apple {
		raw := make([]byte, 16)
		if _, err := rand.Read(raw); err != nil {
			return nil, fmt.Errorf("generate setup token: %w", err)
		}
		token = hex.EncodeToString(raw)
		sum := sha256.Sum256([]byte(token))
		setupHash = hex.EncodeToString(sum[:])
		expires = s.now().Add(SetupTTL)
	}

	col, err := s.app.FindCachedCollectionByNameOrId("devices")
	if err != nil {
		return nil, err
	}
	err = s.app.RunInTransaction(func(tx core.App) error {
		rec := core.NewRecord(col)
		rec.Set("user", owner.ID)
		rec.Set("name", in.Name)
		rec.Set("kind", "dav")
		rec.Set("platform", in.Platform)
		rec.Set("books", books)
		rec.Set("hash", hash)
		if err := tx.Save(rec); err != nil {
			return fmt.Errorf("save device: %w", err)
		}
		mainID = rec.Id
		var comp *core.Record
		if withCompanion {
			comp = core.NewRecord(col)
			comp.Set("user", owner.ID)
			comp.Set("name", companionName(in.Name))
			comp.Set("kind", "dav")
			comp.Set("platform", in.Platform)
			comp.Set("books", "mine")
			comp.Set("hash", companionHash)
			comp.Set("companion", mainID)
			if err := tx.Save(comp); err != nil {
				return fmt.Errorf("save companion device: %w", err)
			}
			companionID = comp.Id
		}
		if apple {
			// The passwords wait sealed until the profile is fetched; only the token's hash is stored.
			box, err := secrets.ForApp(tx)
			if err != nil {
				return err
			}
			payload, _ := json.Marshal(setupPayload{Device: mainID + "." + secret, Companion: companionIDPassword(companionID, companionSecret)})
			if sealed, err = sealedString(box, payload, mainID); err != nil {
				return err
			}
			rec.Set("setupHash", setupHash)
			rec.Set("setupSealed", sealed)
			rec.Set("setupExpiresAt", dateString(expires))
			if err := tx.Save(rec); err != nil {
				return fmt.Errorf("save device setup: %w", err)
			}
		}
		return nil
	})
	if err != nil {
		return nil, err
	}

	username := owner.Email
	if username == "" {
		username = owner.ID
	}
	password := mainID + "." + secret
	out := &Created{Username: username, Password: password, Server: base + "/dav/"}
	if out.Device, err = s.one(mainID); err != nil {
		return nil, err
	}
	switch {
	case apple:
		out.QR = QR{Kind: "apple-profile", Text: base + "/api/devices/setup/" + token}
		out.ProfileURL = out.QR.Text
	case in.Platform == "android":
		host := strings.TrimPrefix(strings.TrimPrefix(base, "https://"), "http://")
		out.QR = QR{Kind: "davx5", Text: "davx5://" + url.QueryEscape(username) + ":" + url.QueryEscape(password) + "@" + host + "/dav/"}
	default:
		out.QR = QR{Kind: "url", Text: out.Server}
	}
	return out, nil
}

// Verify checks the Basic auth pair. The user name must be the owner's e-mail address (any case) or user id.
func (s *Service) Verify(username, password string) (*Credential, error) {
	id, secret, ok := strings.Cut(password, ".")
	if !ok || id == "" || secret == "" || len(id) > 32 {
		return nil, errBadCredentials
	}
	var row struct {
		User  string `db:"user"`
		Hash  string `db:"hash"`
		Books string `db:"books"`
		Email string `db:"email"`
	}
	err := s.app.DB().NewQuery(`SELECT d.user AS user, d.hash AS hash, d.books AS books, COALESCE(u.email, '') AS email
		FROM devices d JOIN users u ON u.id = d.user WHERE d.id = {:id} AND d.revokedAt = '' AND d.hash != '' AND COALESCE(u.disabled, 0) = 0`).Bind(dbx.Params{"id": id}).One(&row)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, errBadCredentials
	}
	if err != nil {
		return nil, fmt.Errorf("read device: %w", err)
	}
	if !(row.Email != "" && strings.EqualFold(strings.TrimSpace(username), row.Email)) && username != row.User {
		return nil, errBadCredentials
	}

	digest := sha256.Sum256([]byte(password))
	s.mu.Lock()
	cached, hit := s.verified[id]
	s.mu.Unlock()
	if !hit || cached.hash != row.Hash || subtle.ConstantTimeCompare(cached.digest[:], digest[:]) != 1 {
		if compareHash([]byte(row.Hash), []byte(secret)) != nil {
			return nil, errBadCredentials
		}
		s.mu.Lock()
		s.verified[id] = verifiedEntry{digest: digest, hash: row.Hash}
		s.mu.Unlock()
	}
	return &Credential{DeviceID: id, UserID: row.User, Books: row.Books}, nil
}

// errBadCredentials is returned for every kind of failure, so a client cannot tell a wrong user from a wrong secret.
var errBadCredentials = errors.New("invalid credentials")

// IsBadCredentials reports whether err is the answer to a wrong user, secret or revoked device.
func IsBadCredentials(err error) bool { return errors.Is(err, errBadCredentials) }

// Touch records the use of a device: lastSeenAt at most once a minute, and the client family from User-Agent.
func (s *Service) Touch(c *Credential, userAgent string) {
	now := s.now()
	s.mu.Lock()
	last, seen := s.touched[c.DeviceID]
	if seen && now.Sub(last) < lastSeenEvery {
		s.mu.Unlock()
		return
	}
	s.touched[c.DeviceID] = now
	s.mu.Unlock()
	_, err := s.app.DB().NewQuery("UPDATE devices SET lastSeenAt = {:t}, lastClient = {:c} WHERE id = {:id} AND revokedAt = ''").
		Bind(dbx.Params{"t": dateString(now), "c": ClientOf(userAgent), "id": c.DeviceID}).Execute()
	if err != nil {
		s.app.Logger().Warn("devices: update lastSeenAt", "error", err)
	}
}

// ClientOf reads the client family from a User-Agent: ios, macos, davx5, thunderbird or other.
func ClientOf(ua string) string {
	low := strings.ToLower(ua)
	switch {
	case strings.Contains(low, "davx5") || strings.Contains(low, "davdroid") || strings.Contains(low, "ical4android"):
		return "davx5"
	case strings.Contains(low, "thunderbird") || strings.Contains(low, "lightning") || strings.Contains(low, "mozilla calendar"):
		return "thunderbird"
	case strings.HasPrefix(low, "ios/") || strings.Contains(low, "iphone") || strings.Contains(low, "ipad") || strings.Contains(low, "iphone os"):
		return "ios"
	case strings.HasPrefix(low, "macos/") || strings.Contains(low, "mac os x") || strings.Contains(low, "macos") || strings.Contains(low, "darwin"):
		return "macos"
	}
	return "other"
}

const selectDevice = `SELECT id, name, platform, books, created, COALESCE(lastSeenAt, '') AS lastSeenAt, COALESCE(lastClient, '') AS lastClient,
	COALESCE(revokedAt, '') AS revokedAt, COALESCE(companion, '') AS companion FROM devices`

func (s *Service) one(id string) (Device, error) {
	var d Device
	err := s.app.DB().NewQuery(selectDevice + " WHERE id = {:id}").Bind(dbx.Params{"id": id}).One(&d)
	if errors.Is(err, sql.ErrNoRows) {
		return d, ErrNotFound
	}
	return d, err
}

// List returns a person's devices, newest first: the live ones and those revoked within 30 days.
func (s *Service) List(ctx context.Context, userID string) ([]Device, error) {
	out := []Device{}
	err := s.app.DB().NewQuery(selectDevice + " WHERE user = {:u} AND (revokedAt = '' OR revokedAt > {:since}) ORDER BY created DESC, id").
		Bind(dbx.Params{"u": userID, "since": dateString(s.now().Add(-RevokedKept))}).All(&out)
	if err != nil {
		return nil, fmt.Errorf("list devices: %w", err)
	}
	return out, nil
}

// HouseholdDevice is a device in the admin's list of everyone's devices.
type HouseholdDevice struct {
	User       string `json:"user" db:"user"`
	ID         string `json:"id" db:"id"`
	Name       string `json:"name" db:"name"`
	Platform   string `json:"platform" db:"platform"`
	LastSeenAt string `json:"lastSeenAt" db:"lastSeenAt"`
	LastClient string `json:"lastClient" db:"lastClient"`
}

// ListAll returns every person's live devices (companions are shown under their device, not here).
func (s *Service) ListAll(ctx context.Context) ([]HouseholdDevice, error) {
	out := []HouseholdDevice{}
	err := s.app.DB().NewQuery(`SELECT user, id, name, platform, COALESCE(lastSeenAt, '') AS lastSeenAt, COALESCE(lastClient, '') AS lastClient
		FROM devices WHERE revokedAt = '' AND companion = '' ORDER BY user, created DESC, id`).All(&out)
	if err != nil {
		return nil, fmt.Errorf("list household devices: %w", err)
	}
	return out, nil
}

// owned loads a device the actor may change: their own, or anyone's for an admin.
func (s *Service) owned(actor *household.Person, id string) (Device, string, error) {
	var row struct {
		User string `db:"user"`
	}
	err := s.app.DB().NewQuery("SELECT user FROM devices WHERE id = {:id}").Bind(dbx.Params{"id": id}).One(&row)
	if errors.Is(err, sql.ErrNoRows) {
		return Device{}, "", ErrNotFound
	}
	if err != nil {
		return Device{}, "", err
	}
	if row.User != actor.ID && !(actor.Admin && actor.Role == household.RoleAdult) {
		return Device{}, "", ErrNotFound
	}
	d, err := s.one(id)
	return d, row.User, err
}

// Rename changes the name of a device and of its companion.
func (s *Service) Rename(ctx context.Context, actor *household.Person, id, name string) (Device, error) {
	name = strings.TrimSpace(name)
	if name == "" || len([]rune(name)) > 100 {
		return Device{}, nameError()
	}
	d, _, err := s.owned(actor, id)
	if err != nil {
		return Device{}, err
	}
	if d.Companion != "" { // the Only mine row follows its device
		return Device{}, ErrNotFound
	}
	_, err = s.app.DB().NewQuery("UPDATE devices SET name = CASE WHEN id = {:id} THEN {:n} ELSE {:c} END, updated = {:now} WHERE id = {:id} OR companion = {:id}").
		Bind(dbx.Params{"id": id, "n": name, "c": companionName(name), "now": dateString(s.now())}).Execute()
	if err != nil {
		return Device{}, fmt.Errorf("rename device: %w", err)
	}
	return s.one(id)
}

// Revoke sets revokedAt and clears the hash and the pending profile, for the device and its companion. The next DAV
// request with the password fails. The owner revokes their own; an admin may revoke anyone's.
func (s *Service) Revoke(ctx context.Context, actor *household.Person, id string) error {
	if _, _, err := s.owned(actor, id); err != nil {
		return err
	}
	var ids []string
	err := s.app.DB().NewQuery("SELECT id FROM devices WHERE (id = {:id} OR companion = {:id}) AND revokedAt = ''").Bind(dbx.Params{"id": id}).Column(&ids)
	if err != nil {
		return fmt.Errorf("find devices to revoke: %w", err)
	}
	now := dateString(s.now())
	for _, did := range ids {
		_, err := s.app.DB().NewQuery("UPDATE devices SET revokedAt = {:t}, hash = '', setupHash = '', setupSealed = '', setupExpiresAt = '', updated = {:t} WHERE id = {:id}").
			Bind(dbx.Params{"t": now, "id": did}).Execute()
		if err != nil {
			return fmt.Errorf("revoke device %s: %w", did, err)
		}
		s.forget(did)
	}
	return nil
}

// forget drops what is remembered about a revoked password.
func (s *Service) forget(id string) {
	s.mu.Lock()
	delete(s.verified, id)
	delete(s.touched, id)
	s.mu.Unlock()
}

// PurgeRevoked deletes devices revoked longer ago than olderThan, for the daily dav-purge job.
func (s *Service) PurgeRevoked(ctx context.Context, olderThan time.Duration) (int, error) {
	res, err := s.app.DB().NewQuery("DELETE FROM devices WHERE revokedAt != '' AND revokedAt < {:t}").
		Bind(dbx.Params{"t": dateString(s.now().Add(-olderThan))}).Execute()
	if err != nil {
		return 0, fmt.Errorf("purge devices: %w", err)
	}
	n, _ := res.RowsAffected()
	return int(n), nil
}

const companionSuffix = " · Only mine"

// companionName is the companion row's name: the device's name with the suffix, its base cut to keep the whole
// within the column's 100 characters.
func companionName(name string) string {
	r := []rune(name)
	if max := 100 - len([]rune(companionSuffix)); len(r) > max {
		r = r[:max]
	}
	return strings.TrimSpace(string(r)) + companionSuffix
}
