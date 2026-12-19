// @file feed.go
// @description Publish a calendar as a link: a secret, revocable, read-only .ics address for a calendar the person owns (or the Family calendar, for an adult), at one of two levels, busy times only or full details. GET/PUT/DELETE /api/calendar/collections/{id}/feed manage it; GET /api/feed/{token}/calendar.ics serves it without a sign-in (docs/api/calendars.md, Publish a calendar as a link).
// Used by: routes.go.
//
// The token is made like a sitter link's (newToken): only its hash is looked up, and it is also sealed so the owner can copy the link again. What is served passes through visibility as a reader who is not the owner (RedactCalendar at the link's level): a private event shows as busy, a leave-out one is left out, a work calendar is never above busy. Alarms, guests and Harbour's own properties never leave. An unknown, revoked or ended link answers the same 404, the address is rate limited, and the answer is never cached.
package share

import (
	"context"
	"encoding/base64"
	"fmt"
	"net/http"
	"strings"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
	"ganigeorgiev.com/pocketbase/pocketbase/tools/router"
	"ganigeorgiev.com/pocketbase/pocketbase/tools/types"

	"harbour/internal/calstore"
	"harbour/internal/contentline"
	"harbour/internal/household"
	"harbour/internal/props"
	"harbour/internal/secrets"
	"harbour/internal/visibility"
)

// The levels a feed offers.
const (
	FeedBusy       = "busy"
	FeedEverything = "everything"
)

// FeedJSON is a published calendar link as its owner sees it.
type FeedJSON struct {
	Active      bool    `json:"active"`
	Level       string  `json:"level,omitempty"`
	URL         string  `json:"url,omitempty"`
	Created     string  `json:"created,omitempty"`
	Fetches     int     `json:"fetches,omitempty"`
	LastFetched *string `json:"lastFetched"`
}

// feedReader is who a feed is served to: a reader who is not the owner, so the owner-only exemptions (private, leave-out) do not apply.
var feedReader = visibility.Viewer{Kind: "user", User: "feed-reader"}

// canPublish says whether the person may publish the calendar: their own local calendar, or the Family calendar for an adult.
func canPublish(p *household.Person, c *calstore.Collection) bool {
	if c.Kind != "calendar" || c.Computed != "" || (c.Source != "local" && c.Source != "") {
		return false
	}
	if c.Owner == "" {
		return p.Role == household.RoleAdult
	}
	return c.Owner == p.ID && (p.Role == household.RoleAdult || p.Role == household.RoleKid)
}

func (s *Service) publishable(e *core.RequestEvent) (*household.Person, *calstore.Collection, error) {
	p, err := household.Require(e, household.RoleAdult, household.RoleKid)
	if err != nil {
		return nil, nil, err
	}
	c, err := s.store.Collection(e.Request.Context(), e.Request.PathValue("id"))
	if err != nil || c == nil {
		return nil, nil, router.NewNotFoundError("That calendar does not exist.", nil)
	}
	if !canPublish(p, c) {
		// A calendar the person cannot see is not found; one they can see but do not own cannot be published.
		return nil, nil, router.NewForbiddenError("Only the owner can publish this calendar as a link.", nil)
	}
	return p, c, nil
}

func (s *Service) baseURL(e *core.RequestEvent) string {
	if s.opt.PublicURL != nil {
		if u := s.opt.PublicURL(); u != "" {
			return u
		}
	}
	return household.RequestOrigin(e)
}

func (s *Service) activeFeed(calendar string) (*core.Record, error) {
	var recs []*core.Record
	err := s.app.RecordQuery("calendar_feeds").AndWhere(dbx.HashExp{"calendar": calendar}).AndWhere(dbx.NewExp("revokedAt = ''")).OrderBy("`calendar_feeds`.`created` DESC").Limit(1).All(&recs)
	if err != nil || len(recs) == 0 {
		return nil, err
	}
	return recs[0], nil
}

func (s *Service) feedJSON(e *core.RequestEvent, rec *core.Record) (FeedJSON, error) {
	out := FeedJSON{Active: true, Level: rec.GetString("level"), Created: rec.GetDateTime("created").Time().Format("2006-01-02T15:04:05Z07:00"), Fetches: rec.GetInt("fetches")}
	if t := rec.GetDateTime("lastFetchedAt"); !t.IsZero() {
		v := t.Time().Format("2006-01-02T15:04:05Z07:00")
		out.LastFetched = &v
	}
	box, err := secrets.ForApp(s.app)
	if err != nil {
		return out, fmt.Errorf("open the secret box: %w", err)
	}
	if sealed := rec.GetString("tokenSealed"); sealed != "" {
		raw, err := decodeSealed(sealed)
		if err == nil {
			if token, err := box.Open(raw, "feed:"+rec.Id); err == nil {
				out.URL = s.baseURL(e) + "/api/feed/" + string(token) + "/calendar.ics"
			}
		}
	}
	return out, nil
}

func (s *Service) feedGet(e *core.RequestEvent) error {
	if _, _, err := s.publishable(e); err != nil {
		return err
	}
	e.Response.Header().Set("Cache-Control", "no-store")
	rec, err := s.activeFeed(e.Request.PathValue("id"))
	if err != nil {
		return e.InternalServerError("", err)
	}
	if rec == nil {
		return e.JSON(http.StatusOK, FeedJSON{})
	}
	out, err := s.feedJSON(e, rec)
	if err != nil {
		return e.InternalServerError("", err)
	}
	return e.JSON(http.StatusOK, out)
}

// feedPut makes (or replaces) the calendar's link: the old one stops working at once.
func (s *Service) feedPut(e *core.RequestEvent) error {
	p, c, err := s.publishable(e)
	if err != nil {
		return err
	}
	var in struct {
		Level string `json:"level"`
	}
	if err := e.BindBody(&in); err != nil {
		return fieldsError(e, "The request body is not readable.", map[string]string{"body": err.Error()})
	}
	switch {
	case in.Level != FeedBusy && in.Level != FeedEverything:
		return fieldsError(e, "Choose busy times or full details.", map[string]string{"level": "must be busy or everything"})
	case in.Level == FeedEverything && c.Work:
		return fieldsError(e, "A work calendar can only be published as busy times.", map[string]string{"level": "a work calendar shows busy times only"})
	}
	if err := s.revokeFeeds(c.ID); err != nil {
		return e.InternalServerError("", err)
	}
	col, err := s.app.FindCollectionByNameOrId("calendar_feeds")
	if err != nil {
		return e.InternalServerError("", err)
	}
	token, hash, err := newToken()
	if err != nil {
		return e.InternalServerError("", err)
	}
	rec := core.NewRecord(col)
	rec.Set("calendar", c.ID)
	rec.Set("level", in.Level)
	rec.Set("tokenHash", hash)
	rec.Set("createdBy", p.ID)
	if err := s.app.Save(rec); err != nil {
		return e.InternalServerError("", err)
	}
	// The sealed token is written after the id is known: it is bound to the row, so a copied value is of no use elsewhere.
	box, err := secrets.ForApp(s.app)
	if err != nil {
		return e.InternalServerError("", err)
	}
	sealed, err := box.Seal([]byte(token), "feed:"+rec.Id)
	if err != nil {
		return e.InternalServerError("", err)
	}
	rec.Set("tokenSealed", encodeSealed(sealed))
	if err := s.app.Save(rec); err != nil {
		return e.InternalServerError("", err)
	}
	out, err := s.feedJSON(e, rec)
	if err != nil {
		return e.InternalServerError("", err)
	}
	e.Response.Header().Set("Cache-Control", "no-store")
	return e.JSON(http.StatusCreated, out)
}

func (s *Service) revokeFeeds(calendar string) error {
	_, err := s.app.DB().NewQuery("UPDATE calendar_feeds SET revokedAt = {:now} WHERE calendar = {:c} AND revokedAt = ''").
		Bind(dbx.Params{"now": types.NowDateTime().String(), "c": calendar}).Execute()
	return err
}

func (s *Service) feedRevoke(e *core.RequestEvent) error {
	_, c, err := s.publishable(e)
	if err != nil {
		return err
	}
	if err := s.revokeFeeds(c.ID); err != nil {
		return e.InternalServerError("", err)
	}
	return e.NoContent(http.StatusNoContent)
}

// feedServe is the public address: the calendar's events as one .ics at the link's level.
func (s *Service) feedServe(e *core.RequestEvent) error {
	if l := s.opt.PerAddress; l != nil && !l.Allow(e.RealIP()) {
		return tooMany()
	}
	h := e.Response.Header()
	h.Set("Cache-Control", "no-store")
	h.Set("Referrer-Policy", "no-referrer")
	token := strings.TrimSpace(e.Request.PathValue("token"))
	if token == "" || len(token) > 200 {
		return notFound()
	}
	rec, err := s.app.FindFirstRecordByData("calendar_feeds", "tokenHash", HashToken(token))
	if err != nil || !rec.GetDateTime("revokedAt").IsZero() {
		return notFound()
	}
	ctx := e.Request.Context()
	c, err := s.store.Collection(ctx, rec.GetString("calendar"))
	if err != nil || c == nil {
		return notFound()
	}
	// The link follows its creator: someone who is no longer allowed to publish the calendar ends it.
	user, err := s.app.FindRecordById("users", rec.GetString("createdBy"))
	if err != nil || !canPublish(&household.Person{ID: user.Id, Role: household.Role(user.GetString("role"))}, c) {
		return notFound()
	}
	level := visibility.Busy
	if rec.GetString("level") == FeedEverything && !c.Work {
		level = visibility.Everything
	}
	body, err := s.buildFeed(ctx, c, level)
	if err != nil {
		return e.InternalServerError("", err)
	}
	_, _ = s.app.DB().NewQuery("UPDATE calendar_feeds SET fetches = fetches + 1, lastFetchedAt = {:now} WHERE id = {:id}").
		Bind(dbx.Params{"id": rec.Id, "now": types.NowDateTime().String()}).Execute()
	h.Set("Content-Type", "text/calendar; charset=utf-8")
	h.Set("Content-Disposition", `inline; filename="calendar.ics"`)
	return e.Blob(http.StatusOK, "text/calendar; charset=utf-8", body)
}

// buildFeed writes the calendar's objects as one VCALENDAR, each seen at `level` by a reader who is not the owner.
func (s *Service) buildFeed(ctx context.Context, c *calstore.Collection, level visibility.Level) ([]byte, error) {
	objs, err := s.store.List(ctx, c.ID, true)
	if err != nil {
		return nil, fmt.Errorf("list %s: %w", c.ID, err)
	}
	out := contentline.NewComponent("VCALENDAR")
	out.Add(contentline.NewLine("VERSION", "2.0"))
	out.Add(contentline.NewLine("PRODID", "-//Harbour//Published calendar//EN"))
	out.Add(contentline.NewLine("CALSCALE", "GREGORIAN"))
	out.Add(contentline.NewTextLine("X-WR-CALNAME", c.Name))
	zones := map[string]bool{}
	for _, o := range objs {
		if o.Deleted || len(o.Data) == 0 {
			continue
		}
		root, err := contentline.Parse(o.Data)
		if err != nil {
			continue
		}
		lvl := s.vis.ObjectLevel(feedReader, c, level, o.Index)
		red := visibility.RedactCalendar(root, lvl, c, feedReader, s.vis)
		if red == nil {
			continue
		}
		red = red.Clone()
		for _, ch := range append([]*contentline.Component(nil), red.Children...) {
			switch ch.Name {
			case "VEVENT":
				scrub(ch)
				out.AddChild(ch)
			case "VTIMEZONE":
				if id := ch.Get("TZID"); id != nil && !zones[id.Value] {
					zones[id.Value] = true
					out.AddChild(ch)
				}
			}
		}
	}
	return out.Bytes(), nil
}

// scrub takes out what a public address must never carry: alarms, guests and Harbour's own properties (person ids, places).
func scrub(ev *contentline.Component) {
	for _, ch := range append([]*contentline.Component(nil), ev.Children...) {
		ev.RemoveChild(ch)
	}
	ev.Remove(func(l *contentline.Line) bool {
		name := strings.ToUpper(l.Name)
		return name == "ATTENDEE" || props.IsHarbour(name)
	})
}

// The sealed token is kept as base64url text in the row.
func encodeSealed(b []byte) string { return base64.RawURLEncoding.EncodeToString(b) }

func decodeSealed(s string) ([]byte, error) { return base64.RawURLEncoding.DecodeString(s) }
