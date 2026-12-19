// @file client.go
// @description The client of Compass, the suite's local AI companion service (its contract is compass/docs/api.md):
// health, capabilities and text tasks. Every call carries the app's token and an `X-Priority` (`now` when a person
// waits, `later` for background work). Any failure is "no AI result this time": callers never show a Compass error to
// a person except in Settings › Compass's Test.
// Used by: service.go, routes.go, internal/mail (the AI worker).
//
// The address is the admin's or Yard's, never a reader's. Mail text goes to it, so an address an admin typed is reached
// only on the household's own network: netguard's LocalOnly dialer checks the resolved address of every connection
// (a redirect's included), so a public server never receives mail (address.go). Yard's address is trusted: netguard
// with that one host allowed. Answers are read capped.
package compass

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"sync"
	"time"

	kitcompass "github.com/jessevl/frameer/go/compass"

	"harbour/internal/netguard"
)

// Priorities of a call.
const (
	Now   = "now"
	Later = "later"
)

// Caps is what GET /v1/capabilities answers.
type Caps struct {
	Version string            `json:"version"`
	Device  string            `json:"device"`
	Models  map[string]string `json:"models"`
	Tasks   []string          `json:"tasks"`
	Loading []json.RawMessage `json:"loading"`
}

// HasTask reports whether Compass offers a text task.
func (c *Caps) HasTask(task string) bool {
	if c == nil {
		return false
	}
	for _, t := range c.Tasks {
		if t == task {
			return true
		}
	}
	return false
}

// TextResult is the answer of a text task.
type TextResult struct {
	Task   string          `json:"task"`
	Model  string          `json:"model"`
	Output json.RawMessage `json:"output"`
	Ms     int             `json:"ms"`
	Cached bool            `json:"cached"`
}

// Error is a call Compass answered with an error (the kit's).
type Error = kitcompass.Error

// ErrOff means no Compass is configured.
var ErrOff = errors.New("compass: not configured")

// Config is where Compass is and the app's token. Managed is set when Yard's environment gave them; otherwise only the
// local network is reached.
type Config struct {
	URL, Token string
	Managed    bool
}

// On reports whether both parts are set.
func (c Config) On() bool { return c.URL != "" && c.Token != "" }

// Client calls Compass. Config is read on every call, so a change in Settings takes effect at once.
type Client struct {
	// HTTP replaces the netguard client when set (tests).
	HTTP   *http.Client
	Config func() Config

	mu       sync.Mutex
	guarded  *http.Client
	guardFor string
	caps     *Caps
	capsAt   time.Time
	capsFor  Config
	capsErr  error
	capsTTL  time.Duration
	nowClock func() time.Time
}

// NewClient returns a client reading its address and token from cfg.
func NewClient(cfg func() Config) *Client {
	return &Client{Config: cfg, capsTTL: 10 * time.Minute, nowClock: time.Now}
}

// client returns the HTTP client for an address: for Yard's, netguard with only that address's host allowed; for an
// admin's, netguard reaching the local network only. It is made again when the host or the rule changes. A model call
// may wait minutes behind others, hence the long timeout.
func (c *Client) client(cfg Config) *http.Client {
	if c.HTTP != nil {
		return c.HTTP
	}
	host := ""
	if u, err := url.Parse(cfg.URL); err == nil {
		host = u.Hostname()
	}
	key := "local:" + host
	if cfg.Managed {
		key = "yard:" + host
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.guarded == nil || c.guardFor != key {
		opts := netguard.Options{Timeout: 10 * time.Minute, LocalOnly: true}
		if cfg.Managed {
			opts = netguard.Options{Timeout: 10 * time.Minute, AllowHosts: []string{host}}
		}
		c.guarded = netguard.NewClient(opts)
		c.guardFor = key
	}
	return c.guarded
}

const maxJSON = 4 << 20

func (c *Client) request(ctx context.Context, method, path, priority string, body any) (*http.Response, error) {
	cfg := c.Config()
	if !cfg.On() {
		return nil, ErrOff
	}
	var b []byte
	ctype := ""
	if body != nil {
		var err error
		if b, err = json.Marshal(body); err != nil {
			return nil, err
		}
		ctype = "application/json"
	}
	var t kitcompass.Transport
	res, _, err := t.Do(ctx, kitcompass.Request{HTTP: c.client(cfg), URL: cfg.URL, Token: cfg.Token, Method: method, Path: path, Priority: priority, ContentType: ctype, Body: b})
	return res, err
}

func decode(res *http.Response, out any) error {
	defer res.Body.Close()
	return json.NewDecoder(io.LimitReader(res.Body, maxJSON)).Decode(out)
}

// Health asks GET /v1/health (no token needed, but the address must be set).
func (c *Client) Health(ctx context.Context) (string, error) {
	cfg := c.Config()
	if cfg.URL == "" {
		return "", ErrOff
	}
	h, err := kitcompass.GetHealth(ctx, c.client(cfg), cfg.URL)
	return h.Status, err
}

// Capabilities returns what Compass offers, read at most every ten minutes (and again after a change of address or
// token, or when Forget was called). A failure, or an answer while Compass still loads its models (no tasks yet), is
// remembered for a minute only, so the features start soon after Compass is ready.
func (c *Client) Capabilities(ctx context.Context) (*Caps, error) {
	cfg := c.Config()
	if !cfg.On() {
		return nil, ErrOff
	}
	c.mu.Lock()
	now := c.nowClock()
	if c.capsFor == cfg && !c.capsAt.IsZero() {
		ttl := c.capsTTL
		if c.capsErr != nil || c.caps == nil || len(c.caps.Loading) > 0 || len(c.caps.Tasks) == 0 {
			ttl = time.Minute // down, or still loading its models: the tasks come once it is ready
		}
		if now.Sub(c.capsAt) < ttl {
			caps, err := c.caps, c.capsErr
			c.mu.Unlock()
			return caps, err
		}
	}
	c.mu.Unlock()
	caps, err := c.fetchCaps(ctx)
	c.mu.Lock()
	c.caps, c.capsErr, c.capsAt, c.capsFor = caps, err, now, cfg
	c.mu.Unlock()
	return caps, err
}

func (c *Client) fetchCaps(ctx context.Context) (*Caps, error) {
	ctx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	res, err := c.request(ctx, http.MethodGet, "/v1/capabilities", "", nil)
	if err != nil {
		return nil, err
	}
	var caps Caps
	if err := decode(res, &caps); err != nil {
		return nil, fmt.Errorf("compass capabilities: %w", err)
	}
	return &caps, nil
}

// Forget drops the remembered capabilities (a 503 loading, a change in Settings).
func (c *Client) Forget() {
	c.mu.Lock()
	c.capsAt = time.Time{}
	c.mu.Unlock()
}

func (c *Client) noteFailure(err error) {
	if kitcompass.IsLoading(err) {
		c.Forget()
	}
}

// Text runs a text task and waits for its answer.
func (c *Client) Text(ctx context.Context, task string, input any, priority string) (*TextResult, error) {
	res, err := c.request(ctx, http.MethodPost, "/v1/text/"+task, priority, map[string]any{"input": input})
	if err != nil {
		c.noteFailure(err)
		return nil, err
	}
	var out TextResult
	if err := decode(res, &out); err != nil {
		return nil, fmt.Errorf("compass %s: %w", task, err)
	}
	return &out, nil
}
