// @file drift.go
// @description Add to Drift (docs/api/mail.md): the person's Drift address (`GET` and `PUT /api/me/drift`, kept in their preferences) and the task text of an event finding or a whole thread, "Sports day · due Fri 13 Nov · <link to the thread>". Tasks live in Drift: Harbour only builds the text; the app copies it ("Copied for Drift") and opens the address until Drift has its own quick-add.
// Used by: routes_findings.go, internal/server (SetPublicURL).
package mail

import (
	"context"
	"encoding/json"
	"fmt"
	"net"
	"net/http"
	"net/url"
	"strings"
	"time"

	"ganigeorgiev.com/pocketbase/pocketbase/tools/router"

	"harbour/internal/extract"
	"harbour/internal/household"
)

// DriftText is the answer of the two drift routes.
type DriftText struct {
	Text string `json:"text"`
	URL  string `json:"url"`
}

// SetPublicURL gives the address the links back to Harbour start with; without it the household's own address is used.
func (s *Service) SetPublicURL(fn func() string) { s.publicURL = fn }

func (s *Service) baseURL() string {
	if s.publicURL != nil {
		return strings.TrimRight(s.publicURL(), "/")
	}
	if h, err := household.Get(s.app); err == nil {
		return strings.TrimRight(h.GetString("publicUrl"), "/")
	}
	return ""
}

// driftURL reads the Drift address in a person's preferences.
func (s *Service) driftURL(personID string) string {
	u, err := s.app.FindRecordById("users", personID)
	if err != nil {
		return ""
	}
	var prefs struct {
		Drift struct {
			URL string `json:"url"`
		} `json:"drift"`
	}
	_ = u.UnmarshalJSONField("preferences", &prefs)
	return prefs.Drift.URL
}

// GetDrift is GET /api/me/drift.
func (s *Service) GetDrift(p *household.Person) map[string]string {
	return map[string]string{"url": s.driftURL(p.ID)}
}

// SetDrift is PUT /api/me/drift: an https address, an http one on the local network, or "" to remove it.
func (s *Service) SetDrift(p *household.Person, raw string) (map[string]string, error) {
	raw = strings.TrimSpace(raw)
	if raw != "" {
		u, err := url.Parse(raw)
		if err != nil || u.Host == "" || (u.Scheme != "https" && !(u.Scheme == "http" && onLAN(u.Hostname()))) {
			return nil, &FieldError{"url", "Use an https address, or an http one on your own network."}
		}
		raw = strings.TrimRight(u.String(), "/")
	}
	u, err := s.app.FindRecordById("users", p.ID)
	if err != nil {
		return nil, fmt.Errorf("find user %s: %w", p.ID, err)
	}
	prefs := map[string]any{}
	if err := u.UnmarshalJSONField("preferences", &prefs); err != nil || prefs == nil {
		prefs = map[string]any{}
	}
	prefs["drift"] = map[string]string{"url": raw}
	u.Set("preferences", prefs)
	if err := s.app.Save(u); err != nil {
		return nil, fmt.Errorf("save preferences of %s: %w", p.ID, err)
	}
	return map[string]string{"url": raw}, nil
}

// onLAN reports a host name or address of the local network: localhost, .local, .lan, or a private address.
func onLAN(host string) bool {
	h := strings.ToLower(host)
	if h == "localhost" || strings.HasSuffix(h, ".local") || strings.HasSuffix(h, ".lan") || !strings.Contains(h, ".") {
		return true
	}
	ip := net.ParseIP(h)
	return ip != nil && (ip.IsPrivate() || ip.IsLoopback())
}

// DriftFinding is POST /api/mail/findings/{id}/drift: the task text, and the finding remembers it was copied.
func (s *Service) DriftFinding(ctx context.Context, p *household.Person, id string) (DriftText, error) {
	rec, thread, _, unlock, err := s.loadFinding(p, id)
	if err != nil {
		return DriftText{}, err
	}
	defer unlock()
	kind := rec.GetString("kind")
	if kind != extract.KindEvent {
		return DriftText{}, router.NewApiError(http.StatusConflict, "This cannot be added to Drift.", nil)
	}
	if st := rec.GetString("state"); st == extract.StateSuperseded || st == StateDismissed {
		return DriftText{}, router.NewApiError(http.StatusConflict, "A later message replaced this, or you dismissed it.", nil)
	}
	view := viewOfFinding(rec)
	title, due := s.driftTitle(view)
	out := DriftText{Text: driftLine(title, due, s.threadLink(thread.Id)), URL: s.driftURL(p.ID)}
	rec.Set("drift", map[string]string{"copiedAt": time.Now().UTC().Format(time.RFC3339)})
	if err := s.app.Save(rec); err != nil {
		return DriftText{}, fmt.Errorf("save finding %s: %w", id, err)
	}
	return out, nil
}

// DriftThread is POST /api/mail/threads/{id}/drift: the whole thread as one task.
func (s *Service) DriftThread(_ context.Context, p *household.Person, id string) (DriftText, error) {
	t, _, err := s.loadThreadOfAccount(p, id)
	if err != nil {
		return DriftText{}, err
	}
	return DriftText{Text: driftLine(t.GetString("subject"), "", s.threadLink(t.Id)), URL: s.driftURL(p.ID)}, nil
}

func (s *Service) threadLink(thread string) string { return s.baseURL() + "/mail/t/" + thread }

// driftTitle is the task's title and due date: an event's summary on its day.
func (s *Service) driftTitle(f FindingView) (title, due string) {
	var e eventPayload
	_ = json.Unmarshal(f.Event, &e)
	return e.Summary, dayOf(e.Start.Date, e.Start.DateTime)
}

func dayOf(date, dateTime string) string {
	if date == "" && len(dateTime) >= 10 {
		date = dateTime[:10]
	}
	if t, err := time.Parse("2006-01-02", date); err == nil {
		return t.Format("Mon 2 Jan")
	}
	return ""
}

func driftLine(title, due, link string) string {
	parts := []string{title}
	if due != "" {
		parts = append(parts, "due "+due)
	}
	return strings.Join(append(parts, link), " · ")
}
