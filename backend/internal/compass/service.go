// @file service.go
// @description Harbour's side of Compass: where it is (HARBOUR_COMPASS_URL and HARBOUR_COMPASS_TOKEN from Yard
// first, else Settings › Compass), which features the admins left on, and which ones Compass can do now (its
// capabilities). A feature runs only when its switch is on and Compass lists its task; without Compass Harbour behaves
// the same otherwise.
// Used by: routes.go, internal/server (wiring), internal/mail (the AI worker, through the mail.AI interface).
//
// Settings live in the plain table `compass_config` (migration 052): `url`, `token` (sealed with the household key,
// context "compass:token", never logged or returned) and `off.<feature>` for a feature switched off.
package compass

import (
	"context"
	"encoding/base64"
	"fmt"
	"slices"
	"strings"
	"sync"
	"time"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"

	"harbour/internal/secrets"
)

// Features are the switches admins have, each on unless switched off.
var Features = []string{"gist", "lines", "replies", "recipe"}

// TaskOf is the Compass task each feature needs.
var TaskOf = map[string]string{
	"gist":    "thread_gist",
	"lines":   "mail_line",
	"replies": "quick_replies",
	"recipe":  "recipe",
}

const tokenContext = "compass:token"

// Service ties Compass to Harbour.
type Service struct {
	app    core.App
	Client *Client
	// envURL and envToken come from HARBOUR_COMPASS_URL and HARBOUR_COMPASS_TOKEN; when either is set, Settings
	// cannot change them.
	envURL, envToken string

	mu     sync.Mutex
	loaded bool
	stored storedConfig
	// onChange is told when the address, the token or a switch changes (the mail worker looks for work again).
	onChange func()
}

type storedConfig struct {
	url, token string
	off        map[string]bool
}

// New returns the service.
func New(app core.App, envURL, envToken string) *Service {
	s := &Service{app: app, envURL: strings.TrimRight(strings.TrimSpace(envURL), "/"), envToken: strings.TrimSpace(envToken)}
	s.Client = NewClient(s.config)
	return s
}

// OnChange sets what is told when Settings › Compass changes.
func (s *Service) OnChange(fn func()) { s.onChange = fn }

// Managed reports whether the environment (Yard) sets Compass: Settings then shows no address or token fields.
func (s *Service) Managed() bool { return s.envURL != "" || s.envToken != "" }

func (s *Service) load() storedConfig {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.loaded {
		return s.stored
	}
	st := storedConfig{off: map[string]bool{}}
	var rows []struct {
		Key   string `db:"key"`
		Value string `db:"value"`
	}
	if err := s.app.DB().NewQuery("SELECT key, value FROM compass_config").All(&rows); err != nil {
		return st // the table missing (a test app before 052) is "nothing set"
	}
	for _, r := range rows {
		switch {
		case r.Key == "url":
			st.url = r.Value
		case r.Key == "token":
			st.token = s.openToken(r.Value)
		case strings.HasPrefix(r.Key, "off."):
			st.off[strings.TrimPrefix(r.Key, "off.")] = r.Value == "1"
		}
	}
	s.stored, s.loaded = st, true
	return st
}

func (s *Service) openToken(v string) string {
	raw, err := base64.StdEncoding.DecodeString(v)
	if err != nil {
		return ""
	}
	box, err := secrets.ForApp(s.app)
	if err != nil {
		return ""
	}
	plain, err := box.Open(raw, tokenContext)
	if err != nil {
		return ""
	}
	return string(plain)
}

func (s *Service) config() Config {
	if s.Managed() {
		return Config{URL: s.envURL, Token: s.envToken, Managed: true}
	}
	st := s.load()
	return Config{URL: st.url, Token: st.token}
}

// Configured reports whether an address and a token are known.
func (s *Service) Configured() bool { return s.config().On() }

// Switch reports whether admins left a feature on.
func (s *Service) Switch(feature string) bool { return !s.load().off[feature] }

// Can reports whether a feature may run now: configured, switched on, and offered by Compass.
func (s *Service) Can(ctx context.Context, feature string) bool {
	if !s.Configured() || !s.Switch(feature) {
		return false
	}
	caps, err := s.Client.Capabilities(ctx)
	return err == nil && caps.HasTask(TaskOf[feature])
}

// Text runs a text task.
func (s *Service) Text(ctx context.Context, task string, input any, priority string) (*TextResult, error) {
	return s.Client.Text(ctx, task, input, priority)
}

// Patch is a change from Settings › Compass; nil fields stay.
type Patch struct {
	URL      *string         `json:"url"`
	Token    *string         `json:"token"`
	Switches map[string]bool `json:"switches"`
}

// ErrManaged means the address and token come from the environment.
var ErrManaged = fmt.Errorf("compass: set by Yard")

// Save stores a change. An empty token clears it; the address must be empty or a local one (CheckAddress).
func (s *Service) Save(p Patch) error {
	if s.Managed() && (p.URL != nil || p.Token != nil) {
		return ErrManaged
	}
	set := map[string]string{}
	var del []string
	if p.URL != nil {
		u := strings.TrimRight(strings.TrimSpace(*p.URL), "/")
		if u != "" {
			if err := CheckAddress(u); err != nil {
				return err
			}
		}
		if u == "" {
			del = append(del, "url")
		} else {
			set["url"] = u
		}
	}
	if p.Token != nil {
		t := strings.TrimSpace(*p.Token)
		if t == "" {
			del = append(del, "token")
		} else {
			box, err := secrets.ForApp(s.app)
			if err != nil {
				return fmt.Errorf("compass token: %w", err)
			}
			sealed, err := box.Seal([]byte(t), tokenContext)
			if err != nil {
				return fmt.Errorf("compass token: %w", err)
			}
			set["token"] = base64.StdEncoding.EncodeToString(sealed)
		}
	}
	for f, on := range p.Switches {
		if !slices.Contains(Features, f) {
			return fmt.Errorf("compass: unknown feature %q", f)
		}
		if on {
			del = append(del, "off."+f)
		} else {
			set["off."+f] = "1"
		}
	}
	err := s.app.RunInTransaction(func(tx core.App) error {
		for k, v := range set {
			if _, err := tx.DB().NewQuery("INSERT INTO compass_config (key, value) VALUES ({:k}, {:v}) ON CONFLICT(key) DO UPDATE SET value = excluded.value").
				Bind(dbx.Params{"k": k, "v": v}).Execute(); err != nil {
				return fmt.Errorf("save compass %s: %w", k, err)
			}
		}
		for _, k := range del {
			if _, err := tx.DB().NewQuery("DELETE FROM compass_config WHERE key = {:k}").Bind(dbx.Params{"k": k}).Execute(); err != nil {
				return fmt.Errorf("clear compass %s: %w", k, err)
			}
		}
		return nil
	})
	if err != nil {
		return err
	}
	s.mu.Lock()
	s.loaded = false
	s.mu.Unlock()
	s.Client.Forget()
	if s.onChange != nil {
		s.onChange()
	}
	return nil
}

// Status is what Settings › Compass shows.
type Status struct {
	Configured bool            `json:"configured"`
	Managed    bool            `json:"managed"`
	Ready      bool            `json:"ready"`
	Loading    bool            `json:"loading"`
	Model      string          `json:"model"`
	Device     string          `json:"device"`
	Can        map[string]bool `json:"can"`
	// Switches are the features the admins left on, for everyone: every adult's settings say which ones run.
	Switches map[string]bool `json:"switches"`
	// For admins only.
	URL      *string `json:"url,omitzero"`
	TokenSet *bool   `json:"tokenSet,omitzero"`
}

// StatusFor answers GET /api/compass; admins also get the address and whether a token is set.
func (s *Service) StatusFor(ctx context.Context, admin bool) Status {
	st := Status{Configured: s.Configured(), Managed: s.Managed(), Can: map[string]bool{}, Switches: map[string]bool{}}
	var caps *Caps
	if st.Configured {
		cctx, cancel := context.WithTimeout(ctx, 3*time.Second)
		caps, _ = s.Client.Capabilities(cctx)
		cancel()
	}
	if caps != nil {
		st.Ready, st.Loading, st.Model, st.Device = true, len(caps.Loading) > 0, caps.Models["text"], caps.Device
	}
	for _, f := range Features {
		st.Can[f] = caps != nil && s.Switch(f) && caps.HasTask(TaskOf[f])
		st.Switches[f] = s.Switch(f)
	}
	if admin {
		cfg := s.config()
		url, set := cfg.URL, cfg.Token != ""
		st.URL, st.TokenSet = &url, &set
	}
	return st
}
