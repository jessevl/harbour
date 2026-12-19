// @file imgproxy.go
// @description The image proxy (docs/api/mail.md "Reading"): signed tokens for the images of a message, GET /api/mail/img/{token} with no sign-in (the token is the authority, valid one hour), the fetch through netguard (no private addresses, 5 MiB, 10 s, no cookies, no Referer), sniffing (PNG, JPEG, GIF, WebP, AVIF; never SVG) and the blank 1x1 PNG every refusal answers. Inline parts named by cid: references are served through the same URL shape, because the document's Content-Security-Policy allows images from /api/mail/img/ and data: only.
// Used by: routes_read.go (tokens are signed while a body is built; the route is registered there).
//
// A token holds {u: person, m: message, i: image index, p: part number (inline parts), e: expiry}. The index refers
// to the message's remote images in document order: the proxy reads the message again (from the cache, else the
// provider) and takes the i-th, so a token never carries a URL a person could swap. A remote image is fetched only for
// a sender the person allowed (senders.go); an inline part needs no allowance, it is part of the message.
package mail

import (
	"bytes"
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"image"
	"image/png"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"time"

	"ganigeorgiev.com/pocketbase/pocketbase/core"

	"harbour/internal/household"
	"harbour/internal/netguard"
)

const (
	imgTokenTTL   = time.Hour
	imgMaxBytes   = 5 << 20
	imgFetchLimit = 10 * time.Second
	imgListCap    = 128
)

type imgToken struct {
	U string `json:"u"`
	M string `json:"m"`
	I int    `json:"i"`
	P string `json:"p,omitempty"`
	E int64  `json:"e"`
}

var blankPNG = func() []byte {
	var b bytes.Buffer
	_ = png.Encode(&b, image.NewNRGBA(image.Rect(0, 0, 1, 1))) // zero value: fully transparent
	return b.Bytes()
}()

// signImg makes the URL path part of a token.
func (s *Service) signImg(t imgToken) (string, error) {
	box, err := s.box()
	if err != nil {
		return "", err
	}
	payload, err := json.Marshal(t)
	if err != nil {
		return "", fmt.Errorf("encode image token: %w", err)
	}
	m := hmac.New(sha256.New, box.Derive("mail-img"))
	m.Write(payload)
	enc := base64.RawURLEncoding
	return enc.EncodeToString(payload) + "." + enc.EncodeToString(m.Sum(nil)), nil
}

// verifyImg checks a token's signature and expiry.
func (s *Service) verifyImg(tok string) (imgToken, bool) {
	var t imgToken
	a, b, ok := strings.Cut(tok, ".")
	if !ok {
		return t, false
	}
	enc := base64.RawURLEncoding
	payload, err1 := enc.DecodeString(a)
	sig, err2 := enc.DecodeString(b)
	box, err3 := s.box()
	if err1 != nil || err2 != nil || err3 != nil {
		return t, false
	}
	m := hmac.New(sha256.New, box.Derive("mail-img"))
	m.Write(payload)
	if !hmac.Equal(m.Sum(nil), sig) || json.Unmarshal(payload, &t) != nil {
		return t, false
	}
	return t, time.Now().Unix() <= t.E
}

// imageClient is the client remote images are fetched with.
func (s *Service) imageClient() *http.Client {
	s.imgOnce.Do(func() {
		base := s.deps.ImageClient
		if base == nil {
			base = netguard.NewClient(netguard.Options{Timeout: imgFetchLimit, MaxRedirects: 3})
		}
		c := *base
		check := base.CheckRedirect
		c.CheckRedirect = func(req *http.Request, via []*http.Request) error {
			req.Header.Del("Referer") // net/http adds one when it follows a redirect
			if check != nil {
				return check(req, via)
			}
			return nil
		}
		s.imgClient = &c
	})
	return s.imgClient
}

// imgLists remembers the remote image URLs of messages recently read, so the twelve images of a newsletter do not
// parse and sanitize the message twelve times.
type imgLists struct {
	mu sync.Mutex
	m  map[string][]string
}

func (l *imgLists) get(id string) ([]string, bool) {
	l.mu.Lock()
	defer l.mu.Unlock()
	v, ok := l.m[id]
	return v, ok
}

func (l *imgLists) put(id string, urls []string) {
	l.mu.Lock()
	defer l.mu.Unlock()
	if l.m == nil || len(l.m) >= imgListCap {
		l.m = map[string][]string{}
	}
	l.m[id] = urls
}

// remoteImages lists a message's remote image URLs in the order the body numbers them.
func (s *Service) remoteImages(ctx context.Context, msg *core.Record) ([]string, error) {
	if urls, ok := s.imgURLs.get(msg.Id); ok {
		return urls, nil
	}
	raw, err := s.MessageRaw(ctx, msg)
	if err != nil {
		return nil, err
	}
	var urls []string
	_, err = ReadMessage(raw, ReadOptions{ImageURL: func(_ int, u string) string {
		urls = append(urls, u)
		return "x" // kept; only the list matters here
	}})
	if err != nil {
		return nil, err
	}
	s.imgURLs.put(msg.Id, urls)
	return urls, nil
}

func sniffImage(b []byte) string {
	switch {
	case bytes.HasPrefix(b, []byte("\x89PNG\r\n\x1a\n")):
		return "image/png"
	case bytes.HasPrefix(b, []byte("\xff\xd8\xff")):
		return "image/jpeg"
	case bytes.HasPrefix(b, []byte("GIF87a")), bytes.HasPrefix(b, []byte("GIF89a")):
		return "image/gif"
	case len(b) >= 12 && string(b[:4]) == "RIFF" && string(b[8:12]) == "WEBP":
		return "image/webp"
	case len(b) >= 12 && string(b[4:8]) == "ftyp" && (string(b[8:12]) == "avif" || string(b[8:12]) == "avis"):
		return "image/avif"
	}
	return ""
}

var errNoImage = errors.New("no image")

// fetchImage downloads a remote image through netguard.
func (s *Service) fetchImage(ctx context.Context, raw string) ([]byte, error) {
	u, err := url.Parse(raw)
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" {
		return nil, errNoImage
	}
	ctx, cancel := context.WithTimeout(ctx, imgFetchLimit)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, u.String(), nil)
	if err != nil {
		return nil, errNoImage
	}
	req.Header.Set("Accept", "image/png,image/jpeg,image/gif,image/webp,image/avif,image/*;q=0.5")
	req.Header.Set("User-Agent", "Mozilla/5.0 (compatible; Harbour)")
	resp, err := s.imageClient().Do(req)
	if err != nil {
		return nil, fmt.Errorf("fetch image: %w", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, errNoImage
	}
	return netguard.ReadLimited(resp.Body, imgMaxBytes)
}

// imageBytes resolves a verified token to the bytes to serve.
func (s *Service) imageBytes(ctx context.Context, t imgToken) ([]byte, error) {
	msg, err := s.app.FindRecordById("mail_messages", t.M)
	if err != nil {
		return nil, errNoImage
	}
	person, err := s.app.FindRecordById("users", t.U)
	if err != nil {
		return nil, errNoImage
	}
	p := &household.Person{ID: person.Id, Role: household.Role(person.GetString("role"))}
	thread, err := s.app.FindRecordById("mail_threads", msg.GetString("thread"))
	if err != nil || !s.canReadThread(p, thread) {
		return nil, errNoImage
	}
	if t.P != "" { // an inline part of the message itself
		raw, err := s.MessageRaw(ctx, msg)
		if err != nil {
			return nil, err
		}
		part := PartOf(raw, t.P)
		if part == nil {
			return nil, errNoImage
		}
		return part.Data, nil
	}
	if !s.imagesAllowed(p.ID, msg.GetString("fromAddr")) {
		return nil, errNoImage
	}
	urls, err := s.remoteImages(ctx, msg)
	if err != nil {
		return nil, err
	}
	if t.I < 0 || t.I >= len(urls) {
		return nil, errNoImage
	}
	return s.fetchImage(ctx, urls[t.I])
}

func (s *Service) imgHandler(e *core.RequestEvent) error {
	h := e.Response.Header()
	h.Set("X-Content-Type-Options", "nosniff")
	h.Set("Content-Security-Policy", "default-src 'none'; sandbox")
	blank := func() error {
		h.Set("Cache-Control", "no-store") // an allowance given a moment later must show at once
		return e.Blob(http.StatusOK, "image/png", blankPNG)
	}
	t, ok := s.verifyImg(e.Request.PathValue("token"))
	if !ok {
		return blank()
	}
	if !s.imgRate.allow(t.U, time.Now()) {
		h.Set("Retry-After", "1")
		return e.JSON(http.StatusTooManyRequests, map[string]any{"status": http.StatusTooManyRequests, "message": "Too many images at once."})
	}
	data, err := s.imageBytes(e.Request.Context(), t)
	if err != nil {
		if !errors.Is(err, errNoImage) && !errors.Is(err, netguard.ErrBlocked) && !errors.Is(err, netguard.ErrTooLarge) {
			s.app.Logger().Debug("mail: image not served", "message", t.M, "error", err)
		}
		return blank()
	}
	typ := sniffImage(data)
	if typ == "" {
		return blank() // not an image, or an SVG
	}
	h.Set("Cache-Control", "private, max-age=3600")
	return e.Blob(http.StatusOK, typ, data)
}

// imgRatePerSecond is the proxy's limit per user in the token (docs/api/mail.md, Rate limits).
const imgRatePerSecond = 50

// imgRate counts a user's requests in the current second.
type imgRate struct {
	mu     sync.Mutex
	second int64
	counts map[string]int
}

// allow reports whether the user may fetch another image in this second.
func (r *imgRate) allow(user string, now time.Time) bool {
	r.mu.Lock()
	defer r.mu.Unlock()
	if sec := now.Unix(); sec != r.second || r.counts == nil {
		r.second, r.counts = sec, map[string]int{}
	}
	r.counts[user]++
	return r.counts[user] <= imgRatePerSecond
}
