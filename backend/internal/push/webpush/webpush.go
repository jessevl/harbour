// @file webpush.go
// @description Web push on the standard library: message encryption with aes128gcm (RFC 8291) and VAPID authorization (RFC 8292). No network, no state.
// Used by: internal/push (send.go), internal/push/fakepush (Decrypt, VerifyVAPID).
//
// Written on crypto/ecdh, crypto/hkdf, crypto/aes and crypto/ecdsa instead of webpush-go. One record per
// message (payloads are at most 3 KiB), padding delimiter 0x02. The tests pin Encrypt to RFC 8291's worked example.
package webpush

import (
	"crypto/aes"
	"crypto/cipher"
	"crypto/ecdh"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/hkdf"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/binary"
	"encoding/json"
	"errors"
	"fmt"
	"math/big"
	"net/url"
	"strings"
	"time"
)

// MaxPayload is the largest plaintext one record takes (RFC 8030 allows 4096 bytes of body).
const MaxPayload = 3 * 1024

// DefaultRecordSize is the record size announced in the header.
const DefaultRecordSize uint32 = 4096

// Subscription is what the browser's PushSubscription holds.
type Subscription struct {
	Endpoint string
	P256dh   string // base64url, uncompressed P-256 point
	Auth     string // base64url, 16 bytes
}

var b64 = base64.RawURLEncoding

// Encode is base64url without padding, the encoding of every key in web push.
func Encode(b []byte) string { return b64.EncodeToString(b) }

// Decode reads base64url, with or without padding.
func Decode(s string) ([]byte, error) { return b64.DecodeString(strings.TrimRight(s, "=")) }

// Encrypt encrypts payload for the subscription with a fresh sender key and salt. rs is the record size (0: 4096).
func Encrypt(sub Subscription, payload []byte, rs uint32) ([]byte, error) {
	sender, err := ecdh.P256().GenerateKey(rand.Reader)
	if err != nil {
		return nil, fmt.Errorf("webpush: sender key: %w", err)
	}
	salt := make([]byte, 16)
	if _, err := rand.Read(salt); err != nil {
		return nil, fmt.Errorf("webpush: salt: %w", err)
	}
	return encrypt(sub, payload, rs, sender, salt)
}

func encrypt(sub Subscription, payload []byte, rs uint32, sender *ecdh.PrivateKey, salt []byte) ([]byte, error) {
	if rs == 0 {
		rs = DefaultRecordSize
	}
	if len(payload) > MaxPayload {
		return nil, fmt.Errorf("webpush: payload of %d bytes is over %d", len(payload), MaxPayload)
	}
	if int(rs) < len(payload)+1+16 {
		return nil, errors.New("webpush: record size too small for the payload")
	}
	uaPub, err := Decode(sub.P256dh)
	if err != nil {
		return nil, fmt.Errorf("webpush: p256dh: %w", err)
	}
	auth, err := Decode(sub.Auth)
	if err != nil || len(auth) != 16 {
		return nil, errors.New("webpush: auth must be 16 bytes")
	}
	uaKey, err := ecdh.P256().NewPublicKey(uaPub)
	if err != nil {
		return nil, fmt.Errorf("webpush: p256dh is not a P-256 point: %w", err)
	}
	secret, err := sender.ECDH(uaKey)
	if err != nil {
		return nil, fmt.Errorf("webpush: ecdh: %w", err)
	}
	asPub := sender.PublicKey().Bytes()
	gcm, nonce, err := deriveAEAD(secret, auth, uaPub, asPub, salt)
	if err != nil {
		return nil, err
	}
	plain := append(append([]byte{}, payload...), 0x02)
	out := make([]byte, 0, 16+4+1+len(asPub)+len(plain)+16)
	out = append(out, salt...)
	out = binary.BigEndian.AppendUint32(out, rs)
	out = append(out, byte(len(asPub)))
	out = append(out, asPub...)
	return gcm.Seal(out, nonce, plain, nil), nil
}

// deriveAEAD is RFC 8291 section 3.3 and 3.4 with RFC 8188's content encryption key and nonce.
func deriveAEAD(secret, auth, uaPub, asPub, salt []byte) (cipher.AEAD, []byte, error) {
	keyInfo := append(append([]byte("WebPush: info\x00"), uaPub...), asPub...)
	ikm, err := hkdf.Key(sha256.New, secret, auth, string(keyInfo), 32)
	if err != nil {
		return nil, nil, fmt.Errorf("webpush: ikm: %w", err)
	}
	cek, err := hkdf.Key(sha256.New, ikm, salt, "Content-Encoding: aes128gcm\x00", 16)
	if err != nil {
		return nil, nil, fmt.Errorf("webpush: cek: %w", err)
	}
	nonce, err := hkdf.Key(sha256.New, ikm, salt, "Content-Encoding: nonce\x00", 12)
	if err != nil {
		return nil, nil, fmt.Errorf("webpush: nonce: %w", err)
	}
	block, err := aes.NewCipher(cek)
	if err != nil {
		return nil, nil, err
	}
	gcm, err := cipher.NewGCM(block)
	if err != nil {
		return nil, nil, err
	}
	return gcm, nonce, nil
}

// Decrypt is what a user agent does with a body (the fake push service uses it). uaPriv is the subscription's private key.
func Decrypt(body []byte, uaPriv *ecdh.PrivateKey, auth []byte) ([]byte, error) {
	if len(body) < 21 {
		return nil, errors.New("webpush: body too short")
	}
	salt := body[:16]
	idlen := int(body[20])
	if len(body) < 21+idlen+17 {
		return nil, errors.New("webpush: body too short")
	}
	asPub := body[21 : 21+idlen]
	asKey, err := ecdh.P256().NewPublicKey(asPub)
	if err != nil {
		return nil, fmt.Errorf("webpush: sender key: %w", err)
	}
	secret, err := uaPriv.ECDH(asKey)
	if err != nil {
		return nil, err
	}
	gcm, nonce, err := deriveAEAD(secret, auth, uaPriv.PublicKey().Bytes(), asPub, salt)
	if err != nil {
		return nil, err
	}
	plain, err := gcm.Open(nil, nonce, body[21+idlen:], nil)
	if err != nil {
		return nil, fmt.Errorf("webpush: cannot decrypt: %w", err)
	}
	for i := len(plain) - 1; i >= 0; i-- {
		if plain[i] == 0 {
			continue
		}
		if plain[i] == 0x02 {
			return plain[:i], nil
		}
		break
	}
	return nil, errors.New("webpush: no padding delimiter")
}

// VAPID returns the Authorization header value for a push to endpoint's origin: `vapid t=<jwt>, k=<public key>`
// (RFC 8292 section 2). subject is a mailto: or https: URL. exp is when the token ends (at most 24 hours ahead).
func VAPID(endpoint, subject string, key *ecdsa.PrivateKey, exp time.Time) (string, error) {
	u, err := url.Parse(endpoint)
	if err != nil || u.Scheme == "" || u.Host == "" {
		return "", fmt.Errorf("webpush: endpoint %q has no origin", endpoint)
	}
	claims, err := json.Marshal(map[string]any{"aud": u.Scheme + "://" + u.Host, "exp": exp.Unix(), "sub": subject})
	if err != nil {
		return "", err
	}
	signing := b64.EncodeToString([]byte(`{"typ":"JWT","alg":"ES256"}`)) + "." + b64.EncodeToString(claims)
	sum := sha256.Sum256([]byte(signing))
	r, s, err := ecdsa.Sign(rand.Reader, key, sum[:])
	if err != nil {
		return "", fmt.Errorf("webpush: sign: %w", err)
	}
	sig := make([]byte, 64)
	r.FillBytes(sig[:32])
	s.FillBytes(sig[32:])
	pub, err := PublicKey(key)
	if err != nil {
		return "", err
	}
	return "vapid t=" + signing + "." + b64.EncodeToString(sig) + ", k=" + Encode(pub), nil
}

// PublicKey is the uncompressed point of the key, as browsers take it for applicationServerKey.
func PublicKey(key *ecdsa.PrivateKey) ([]byte, error) {
	e, err := key.PublicKey.ECDH()
	if err != nil {
		return nil, fmt.Errorf("webpush: public key: %w", err)
	}
	return e.Bytes(), nil
}

// Claims are the fields of a VAPID token.
type Claims struct {
	Aud string `json:"aud"`
	Exp int64  `json:"exp"`
	Sub string `json:"sub"`
}

// VerifyVAPID checks an Authorization header's signature under its k and returns k and the claims. It is what a push
// service does; the fake push service also checks aud and exp.
func VerifyVAPID(header string) (pub []byte, c Claims, err error) {
	var t, k string
	for _, part := range strings.Split(header, ",") {
		part = strings.TrimSpace(strings.TrimPrefix(strings.TrimSpace(part), "vapid "))
		switch {
		case strings.HasPrefix(part, "t="):
			t = part[2:]
		case strings.HasPrefix(part, "k="):
			k = part[2:]
		}
	}
	if t == "" || k == "" {
		return nil, c, errors.New("webpush: header has no t or k")
	}
	if pub, err = Decode(k); err != nil {
		return nil, c, err
	}
	key, err := ecdh.P256().NewPublicKey(pub)
	if err != nil {
		return nil, c, errors.New("webpush: k is not a P-256 point")
	}
	raw := key.Bytes()
	pk := ecdsa.PublicKey{Curve: elliptic.P256(), X: new(big.Int).SetBytes(raw[1:33]), Y: new(big.Int).SetBytes(raw[33:])}
	parts := strings.Split(t, ".")
	if len(parts) != 3 {
		return nil, c, errors.New("webpush: token is not a JWT")
	}
	sig, err := Decode(parts[2])
	if err != nil || len(sig) != 64 {
		return nil, c, errors.New("webpush: bad signature encoding")
	}
	sum := sha256.Sum256([]byte(parts[0] + "." + parts[1]))
	if !ecdsa.Verify(&pk, sum[:], new(big.Int).SetBytes(sig[:32]), new(big.Int).SetBytes(sig[32:])) {
		return nil, c, errors.New("webpush: signature does not verify")
	}
	body, err := Decode(parts[1])
	if err != nil {
		return nil, c, err
	}
	if err := json.Unmarshal(body, &c); err != nil {
		return nil, c, err
	}
	return pub, c, nil
}
