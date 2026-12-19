// @file routes.go
// @description The Compass endpoints (docs/api/compass.md): GET /api/compass (anyone signed in: whether the AI
// features are on; admins also see the address, whether a token is set and the switches), PATCH /api/compass (admins:
// the address and token when Yard did not set them, and the switches) and POST /api/compass/test (admins: health and
// capabilities of the stored or given address and token, the stored token only for the stored address; always 200 with `ok`, so Settings can say what is wrong).
// Used by: internal/server (registerRoutes).
package compass

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"strings"
	"time"

	"ganigeorgiev.com/pocketbase/pocketbase/core"
	"ganigeorgiev.com/pocketbase/pocketbase/tools/router"

	"harbour/internal/household"
)

const maxBody = 16 << 10

// RegisterRoutes binds the Compass endpoints.
func RegisterRoutes(r *router.Router[*core.RequestEvent], s *Service) {
	r.GET("/api/compass", s.statusHandler)
	r.PATCH("/api/compass", s.patchHandler)
	r.POST("/api/compass/test", s.testHandler)
}

func (s *Service) statusHandler(e *core.RequestEvent) error {
	p, err := household.Require(e)
	if err != nil {
		return err
	}
	return e.JSON(http.StatusOK, s.StatusFor(e.Request.Context(), p.Admin && p.Role == household.RoleAdult))
}

func (s *Service) patchHandler(e *core.RequestEvent) error {
	if _, err := household.RequireAdmin(e); err != nil {
		return err
	}
	var p Patch
	if err := json.NewDecoder(http.MaxBytesReader(e.Response, e.Request.Body, maxBody)).Decode(&p); err != nil {
		return router.NewBadRequestError("Send JSON with url, token or switches.", nil)
	}
	if err := s.Save(p); err != nil {
		if errors.Is(err, ErrManaged) {
			return router.NewApiError(http.StatusConflict, "Yard sets the address and token.", nil)
		}
		if strings.HasPrefix(err.Error(), "compass: ") {
			return router.NewBadRequestError(sentence(err), nil)
		}
		return err
	}
	return e.JSON(http.StatusOK, s.StatusFor(e.Request.Context(), true))
}

// TestResult is the answer of POST /api/compass/test.
type TestResult struct {
	OK      bool              `json:"ok"`
	Message string            `json:"message,omitempty"`
	Version string            `json:"version,omitempty"`
	Device  string            `json:"device,omitempty"`
	Models  map[string]string `json:"models,omitempty"`
	Loading bool              `json:"loading,omitempty"`
	Missing []string          `json:"missing,omitempty"`
}

func (s *Service) testHandler(e *core.RequestEvent) error {
	if _, err := household.RequireAdmin(e); err != nil {
		return err
	}
	var body struct {
		URL   string `json:"url"`
		Token string `json:"token"`
	}
	_ = json.NewDecoder(http.MaxBytesReader(e.Response, e.Request.Body, maxBody)).Decode(&body)
	cfg := s.config()
	if !s.Managed() {
		if u := strings.TrimRight(strings.TrimSpace(body.URL), "/"); u != "" && u != cfg.URL {
			// The saved token goes only to the saved address: a new address is tested with a token typed for it.
			cfg.URL, cfg.Token = u, ""
		}
		if t := strings.TrimSpace(body.Token); t != "" {
			cfg.Token = t
		}
	}
	return e.JSON(http.StatusOK, Test(e.Request.Context(), cfg))
}

// sentence is a "compass: ..." error as a person reads it.
func sentence(err error) string {
	m := strings.TrimPrefix(err.Error(), "compass: ")
	return strings.ToUpper(m[:1]) + m[1:]
}

// Test checks an address and token: health, then capabilities, and which Harbour tasks are missing.
func Test(ctx context.Context, cfg Config) TestResult {
	if !cfg.Managed {
		if err := CheckAddress(cfg.URL); err != nil {
			return TestResult{Message: sentence(err)}
		}
	}
	if cfg.Token == "" {
		return TestResult{Message: "Give the token Compass made for Harbour"}
	}
	c := NewClient(func() Config { return cfg })
	ctx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	if _, err := c.Health(ctx); err != nil {
		return TestResult{Message: "No answer from that address"}
	}
	caps, err := c.Capabilities(ctx)
	if err != nil {
		var ce *Error
		if errors.As(err, &ce) && ce.Status == http.StatusUnauthorized {
			return TestResult{Message: "Compass does not know this token"}
		}
		return TestResult{Message: "Compass answered, but not with its capabilities"}
	}
	out := TestResult{OK: true, Version: caps.Version, Device: caps.Device, Models: caps.Models, Loading: len(caps.Loading) > 0}
	for _, f := range Features {
		if !caps.HasTask(TaskOf[f]) {
			out.Missing = append(out.Missing, f)
		}
	}
	return out
}
