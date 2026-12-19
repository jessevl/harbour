// @file keys.go
// @description The VAPID key pair: an ECDSA P-256 key made on first start, kept in the one-row `push_keys` table with the private half sealed by `secrets`.
// Used by: send.go (the Authorization header), routes.go (GET /api/push/key).
package push

import (
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/x509"
	"database/sql"
	"errors"
	"fmt"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"

	"harbour/internal/push/webpush"
	"harbour/internal/secrets"
)

const sealContext = "push_keys:vapid"

type vapidKey struct {
	priv   *ecdsa.PrivateKey
	public string // base64url point
}

// vapid returns the key, making and storing it when there is none yet.
func (s *Service) vapid() (*vapidKey, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.key != nil {
		return s.key, nil
	}
	box, err := secrets.ForApp(s.app)
	if err != nil {
		return nil, fmt.Errorf("push: open secrets: %w", err)
	}
	var row struct {
		Private string `db:"private"`
	}
	err = s.app.DB().NewQuery("SELECT `private` FROM push_keys LIMIT 1").One(&row)
	if err == nil {
		sealed, derr := webpush.Decode(row.Private)
		if derr == nil {
			der, oerr := box.Open(sealed, sealContext)
			if oerr == nil {
				if k, perr := x509.ParseECPrivateKey(der); perr == nil {
					return s.remember(k)
				}
			}
		}
		// A key that cannot be opened (the secret key was lost) is replaced: subscribers resubscribe.
		if _, derr := s.app.DB().NewQuery("DELETE FROM push_keys").Execute(); derr != nil {
			return nil, fmt.Errorf("push: replace key: %w", derr)
		}
	} else if !errors.Is(err, sql.ErrNoRows) {
		return nil, fmt.Errorf("push: read key: %w", err)
	}
	k, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		return nil, fmt.Errorf("push: generate key: %w", err)
	}
	der, err := x509.MarshalECPrivateKey(k)
	if err != nil {
		return nil, err
	}
	sealed, err := box.Seal(der, sealContext)
	if err != nil {
		return nil, err
	}
	pub, err := webpush.PublicKey(k)
	if err != nil {
		return nil, err
	}
	id := core.GenerateDefaultRandomId()
	now := s.opts.Now().UTC().Format("2006-01-02 15:04:05.000Z")
	if _, err := s.app.DB().NewQuery("INSERT INTO push_keys (id, public, `private`, created, updated) VALUES ({:id}, {:pub}, {:priv}, {:now}, {:now})").
		Bind(dbx.Params{"id": id, "pub": webpush.Encode(pub), "priv": webpush.Encode(sealed), "now": now}).Execute(); err != nil {
		return nil, fmt.Errorf("push: store key: %w", err)
	}
	return s.remember(k)
}

func (s *Service) remember(k *ecdsa.PrivateKey) (*vapidKey, error) {
	pub, err := webpush.PublicKey(k)
	if err != nil {
		return nil, err
	}
	s.key = &vapidKey{priv: k, public: webpush.Encode(pub)}
	return s.key, nil
}
