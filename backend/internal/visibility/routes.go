// @file routes.go
// @description The /api/visibility endpoints (docs/api/calendars.md, Visibility): a collection's rules, an owner's defaults and the "as each sees it" preview. Also the hooks that raise the rule epoch on role changes and check rules.
// Used by: internal/server (registerRoutes).
//
// Every handler starts with household.Require. The preview returns calendar data, so it declares itself as an exit and
// passes each instance through RedactCalendar for the viewer it shows.
package visibility

import (
	"context"
	"errors"
	"net/http"
	"sort"
	"strings"
	"time"

	"ganigeorgiev.com/pocketbase/dbx"
	validation "ganigeorgiev.com/pocketbase/ozzo-validation/v4"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
	"ganigeorgiev.com/pocketbase/pocketbase/tools/hook"
	"ganigeorgiev.com/pocketbase/pocketbase/tools/router"

	"harbour/internal/calstore"
	"harbour/internal/contentline"
	"harbour/internal/household"
	"harbour/internal/recur"
)

// RegisterRoutes binds the visibility endpoints and the hooks that go with them.
func RegisterRoutes(r *router.Router[*core.RequestEvent], s *Service) {
	Exit("GET /api/visibility/preview")
	r.GET("/api/visibility/collections/{id}", s.getCollection)
	r.PUT("/api/visibility/collections/{id}", s.putCollection)
	r.GET("/api/visibility/defaults", s.getDefaults)
	r.PUT("/api/visibility/defaults", s.putDefaults)
	r.GET("/api/visibility/preview", s.preview)
	s.RegisterHooks()
}

// RegisterHooks raises every collection's rule epoch when a person's role changes, and checks that a rule belongs to
// a collection or to an owner, never both. The ids make a second registration replace the first.
func (s *Service) RegisterHooks() {
	s.app.OnRecordAfterUpdateSuccess("users").Bind(&hook.Handler[*core.RecordEvent]{
		Id: "harbour_visibility_role",
		Func: func(e *core.RecordEvent) error {
			if err := e.Next(); err != nil {
				return err
			}
			if e.Record.GetString("role") != e.Record.Original().GetString("role") {
				s.invalidate()
				if err := s.bumpWhere(context.Background(), nil); err != nil {
					e.App.Logger().Warn("visibility: raise rule epoch after a role change", "error", err)
				}
			}
			return nil
		},
	})
	s.app.OnRecordValidate("visibility_rules").Bind(&hook.Handler[*core.RecordEvent]{
		Id: "harbour_visibility_rule_shape",
		Func: func(e *core.RecordEvent) error {
			hasC, hasO := e.Record.GetString("collection") != "", e.Record.GetString("owner") != ""
			if hasC == hasO {
				return validation.Errors{"collection": validation.NewError("validation_rule_target", "Set either a collection or an owner.")}
			}
			return e.Next()
		},
	})
	s.app.OnRecordAfterCreateSuccess("visibility_rules").BindFunc(func(e *core.RecordEvent) error { s.invalidate(); return e.Next() })
	s.app.OnRecordAfterUpdateSuccess("visibility_rules").BindFunc(func(e *core.RecordEvent) error { s.invalidate(); return e.Next() })
	s.app.OnRecordAfterDeleteSuccess("visibility_rules").BindFunc(func(e *core.RecordEvent) error { s.invalidate(); return e.Next() })
}

// ViewerRow is one row of the rules page: a person or a group of viewers and the level they get.
type ViewerRow struct {
	Viewer    string   `json:"viewer"`
	Label     string   `json:"label"`
	Members   []string `json:"members"`
	Level     string   `json:"level"`
	From      string   `json:"from"`
	Cap       string   `json:"cap"`
	Available bool     `json:"available"`
}

// CollectionRules is the answer for one collection.
type CollectionRules struct {
	Collection string      `json:"collection"`
	LeaveOut   bool        `json:"leaveOut"`
	Viewers    []ViewerRow `json:"viewers"`
}

type person struct {
	id, name, role string
}

func (s *Service) people() ([]person, error) {
	var rows []struct {
		ID   string `db:"id"`
		Name string `db:"name"`
		Role string `db:"role"`
	}
	if err := s.app.DB().NewQuery("SELECT id, name, role FROM users ORDER BY name, id").All(&rows); err != nil {
		return nil, err
	}
	out := make([]person, len(rows))
	for i, r := range rows {
		out[i] = person{r.ID, r.Name, r.Role}
	}
	return out, nil
}

// canManage says who edits a collection's rules: its owner, or any adult for the family space.
func canManage(me *household.Person, c *calstore.Collection) bool {
	if c.Owner == "" {
		return me.Role == household.RoleAdult
	}
	return c.Owner == me.ID
}

// loadManaged loads the collection and checks the caller may see and manage it (404 when it is not theirs to see).
func (s *Service) loadManaged(e *core.RequestEvent, me *household.Person) (*calstore.Collection, error) {
	c, err := s.store.Collection(e.Request.Context(), e.Request.PathValue("id"))
	if errors.Is(err, calstore.ErrNotFound) {
		return nil, router.NewNotFoundError("Calendar not found.", nil)
	}
	if err != nil {
		return nil, e.InternalServerError("", err)
	}
	v := Viewer{Kind: "user", User: me.ID, Role: me.Role, Admin: me.Admin}
	lvl, err := s.CollectionLevel(e.Request.Context(), v, c)
	if err != nil {
		return nil, e.InternalServerError("", err)
	}
	if lvl < Busy || c.Kind == "addressbook" {
		return nil, router.NewNotFoundError("Calendar not found.", nil)
	}
	if !canManage(me, c) {
		return nil, router.NewForbiddenError("Only the owner can change who sees this calendar.", nil)
	}
	return c, nil
}

func (s *Service) rulesFor(ctx context.Context, me *household.Person, c *calstore.Collection) (*CollectionRules, error) {
	people, err := s.people()
	if err != nil {
		return nil, err
	}
	out := &CollectionRules{Collection: c.ID, LeaveOut: c.LeaveOut, Viewers: []ViewerRow{}}
	row := func(v Viewer, key, label string, members []string) error {
		res, err := s.Resolve(context.Background(), v, c)
		if err != nil {
			return err
		}
		out.Viewers = append(out.Viewers, ViewerRow{Viewer: key, Label: label, Members: members, Level: res.Level.String(), From: res.From, Cap: res.Cap.String(), Available: true})
		return nil
	}
	var kids []string
	for _, p := range people {
		switch {
		case p.id == me.ID || p.id == c.Owner:
		case p.role == string(household.RoleAdult):
			if err := row(Viewer{Kind: "user", User: p.id, Role: household.RoleAdult}, "user:"+p.id, p.name, []string{p.id}); err != nil {
				return nil, err
			}
		case p.role == string(household.RoleKid):
			kids = append(kids, p.id)
		}
	}
	if err := row(Viewer{Kind: "user", Role: household.RoleKid}, "role:kid", "Kids", append([]string{}, kids...)); err != nil {
		return nil, err
	}
	for _, web := range []struct{ key, label string }{{KindFamilyPage, "The web"}} {
		if err := row(Viewer{Kind: web.key}, web.key, web.label, []string{}); err != nil {
			return nil, err
		}
	}
	return out, nil
}

func (s *Service) getCollection(e *core.RequestEvent) error {
	me, err := household.Require(e)
	if err != nil {
		return err
	}
	c, err := s.loadManaged(e, me)
	if err != nil {
		return err
	}
	out, err := s.rulesFor(e.Request.Context(), me, c)
	if err != nil {
		return e.InternalServerError("", err)
	}
	return e.JSON(http.StatusOK, out)
}

// ruleBody is one entry of a PUT: a null level removes the rule.
type ruleBody struct {
	Viewer string  `json:"viewer"`
	Level  *string `json:"level"`
}

func (s *Service) changes(e *core.RequestEvent, in []ruleBody) ([]RuleChange, error) {
	out := make([]RuleChange, 0, len(in))
	for _, b := range in {
		if !ViewerRe.MatchString(b.Viewer) {
			return nil, e.BadRequestError("Unknown viewer "+b.Viewer+".", nil)
		}
		ch := RuleChange{Viewer: b.Viewer}
		if b.Level != nil {
			l, err := ParseLevel(*b.Level)
			if err != nil {
				return nil, e.BadRequestError("Unknown level "+*b.Level+".", nil)
			}
			ch.Level = &l
		}
		if strings.HasPrefix(b.Viewer, "user:") {
			var n int
			if err := s.app.DB().NewQuery("SELECT COUNT(*) FROM users WHERE id = {:id}").Bind(dbx.Params{"id": b.Viewer[5:]}).Row(&n); err != nil {
				return nil, e.InternalServerError("", err)
			}
			if n == 0 {
				return nil, e.BadRequestError("Unknown person in "+b.Viewer+".", nil)
			}
		}
		out = append(out, ch)
	}
	return out, nil
}

func (s *Service) putCollection(e *core.RequestEvent) error {
	me, err := household.Require(e)
	if err != nil {
		return err
	}
	c, err := s.loadManaged(e, me)
	if err != nil {
		return err
	}
	var body struct {
		LeaveOut *bool      `json:"leaveOut"`
		Rules    []ruleBody `json:"rules"`
	}
	if err := e.BindBody(&body); err != nil {
		return e.BadRequestError("Invalid request body.", err)
	}
	changes, err := s.changes(e, body.Rules)
	if err != nil {
		return err
	}
	if err := s.SetRules(e.Request.Context(), c.ID, changes, body.LeaveOut); err != nil {
		var ie *calstore.InvalidError
		if errors.As(err, &ie) {
			return e.BadRequestError(ie.Message, err)
		}
		return e.InternalServerError("", err)
	}
	c, err = s.store.Collection(e.Request.Context(), c.ID)
	if err != nil {
		return e.InternalServerError("", err)
	}
	out, err := s.rulesFor(e.Request.Context(), me, c)
	if err != nil {
		return e.InternalServerError("", err)
	}
	return e.JSON(http.StatusOK, out)
}

type defaultRow struct {
	Viewer string `json:"viewer"`
	Label  string `json:"label"`
	Level  string `json:"level"`
}

func (s *Service) defaultsFor(ownerID string) ([]defaultRow, error) {
	rules, err := s.OwnerDefaults(context.Background(), ownerID)
	if err != nil {
		return nil, err
	}
	people, err := s.people()
	if err != nil {
		return nil, err
	}
	names := map[string]string{}
	for _, p := range people {
		names[p.id] = p.name
	}
	out := make([]defaultRow, 0, len(rules))
	for _, r := range rules {
		label := r.Viewer
		switch {
		case strings.HasPrefix(r.Viewer, "user:"):
			label = names[r.Viewer[5:]]
		case strings.HasPrefix(r.Viewer, "role:"):
			label = strings.ToUpper(r.Viewer[5:6]) + r.Viewer[6:] + "s"
		}
		out = append(out, defaultRow{Viewer: r.Viewer, Label: label, Level: r.Level.String()})
	}
	return out, nil
}

func (s *Service) getDefaults(e *core.RequestEvent) error {
	me, err := household.Require(e)
	if err != nil {
		return err
	}
	rows, err := s.defaultsFor(me.ID)
	if err != nil {
		return e.InternalServerError("", err)
	}
	return e.JSON(http.StatusOK, map[string]any{"rules": rows})
}

func (s *Service) putDefaults(e *core.RequestEvent) error {
	me, err := household.Require(e)
	if err != nil {
		return err
	}
	var body struct {
		Rules []ruleBody `json:"rules"`
	}
	if err := e.BindBody(&body); err != nil {
		return e.BadRequestError("Invalid request body.", err)
	}
	changes, err := s.changes(e, body.Rules)
	if err != nil {
		return err
	}
	if err := s.SetOwnerDefaults(e.Request.Context(), me.ID, changes); err != nil {
		return e.InternalServerError("", err)
	}
	rows, err := s.defaultsFor(me.ID)
	if err != nil {
		return e.InternalServerError("", err)
	}
	return e.JSON(http.StatusOK, map[string]any{"rules": rows})
}

// previewViewer turns "user:<id>" or "role:<role>" into a viewer; a role is previewed as its least-privileged member.
func (s *Service) previewViewer(key string) (Viewer, string, bool) {
	switch {
	case strings.HasPrefix(key, "user:"):
		rec, err := s.app.FindRecordById("users", key[5:])
		if err != nil {
			return Viewer{}, "", false
		}
		return ViewerOf(rec), rec.GetString("name"), true
	case strings.HasPrefix(key, "role:"):
		role := household.Role(key[5:])
		return Viewer{Kind: "user", Role: role}, strings.ToUpper(string(role[:1])) + string(role[1:]) + "s", true
	case key == "family-page":
		return Viewer{Kind: key}, key, true
	}
	return Viewer{}, "", false
}

func (s *Service) displayZone() *time.Location {
	if h, err := household.Get(s.app); err == nil {
		if l, err := time.LoadLocation(h.GetString("timeZone")); err == nil {
			return l
		}
	}
	return time.UTC
}

func (s *Service) preview(e *core.RequestEvent) error {
	me, err := household.Require(e)
	if err != nil {
		return err
	}
	q := e.Request.URL.Query()
	c, err := s.store.Collection(e.Request.Context(), q.Get("collection"))
	if err != nil {
		if errors.Is(err, calstore.ErrNotFound) {
			return e.NotFoundError("Calendar not found.", nil)
		}
		return e.InternalServerError("", err)
	}
	owner := Viewer{Kind: "user", User: me.ID, Role: me.Role, Admin: me.Admin}
	if lvl, err := s.CollectionLevel(e.Request.Context(), owner, c); err != nil {
		return e.InternalServerError("", err)
	} else if lvl < Busy || c.Kind != "calendar" {
		return e.NotFoundError("Calendar not found.", nil)
	}
	if !canManage(me, c) {
		return router.NewForbiddenError("Only the owner can preview who sees what.", nil)
	}
	zone := s.displayZone()
	day, err := time.ParseInLocation("2006-01-02", q.Get("date"), zone)
	if err != nil {
		return e.BadRequestError("Give the date as 2026-11-10.", err)
	}
	from, to := day, day.AddDate(0, 0, 1)

	objs, err := s.store.Window(e.Request.Context(), []string{c.ID}, from, to)
	if err != nil {
		return e.InternalServerError("", err)
	}
	type column struct {
		Viewer    string           `json:"viewer"`
		Label     string           `json:"label"`
		Instances []map[string]any `json:"instances"`
	}
	columns := []column{}
	for _, key := range strings.Split(q.Get("viewers"), ",") {
		key = strings.TrimSpace(key)
		if key == "" {
			continue
		}
		v, label, ok := s.previewViewer(key)
		if !ok {
			return e.BadRequestError("Unknown viewer "+key+".", nil)
		}
		col := column{Viewer: key, Label: label, Instances: []map[string]any{}}
		collLevel, err := s.CollectionLevel(e.Request.Context(), v, c)
		if err != nil {
			return e.InternalServerError("", err)
		}
		for _, o := range objs {
			lvl := s.ObjectLevel(v, c, collLevel, o.Index)
			root, err := contentline.Parse(o.Data)
			if err != nil || lvl == Hidden {
				continue
			}
			red := RedactCalendar(root, lvl, c, v, s)
			if red == nil {
				continue
			}
			insts, err := recur.Expand(red, recur.Options{From: from, To: to, Display: zone})
			if err != nil {
				continue
			}
			for _, in := range insts {
				if in.Cancelled {
					continue
				}
				col.Instances = append(col.Instances, instanceJSON(o.ID, lvl, in))
			}
		}
		sort.SliceStable(col.Instances, func(i, j int) bool {
			return col.Instances[i]["start"].(string) < col.Instances[j]["start"].(string)
		})
		columns = append(columns, col)
	}
	return e.JSON(http.StatusOK, map[string]any{"date": q.Get("date"), "columns": columns})
}

func instanceJSON(objectID string, lvl Level, in recur.Instance) map[string]any {
	text := func(name string) string {
		if l := in.Component.Get(name); l != nil {
			return l.Text()
		}
		return ""
	}
	m := map[string]any{
		"objectId": objectID,
		"start":    in.Start.Format(time.RFC3339),
		"end":      in.End.Format(time.RFC3339),
		"allDay":   in.DateOnly,
		"level":    lvl.String(),
		"summary":  text("SUMMARY"),
	}
	if loc := text("LOCATION"); loc != "" {
		m["location"] = loc
	}
	if !in.RecurrenceID.IsZero() {
		m["recurrenceId"] = in.RecurrenceID.Format(time.RFC3339)
	}
	if l := in.Component.Get("X-HARBOUR-FOR"); l != nil {
		m["for"] = l.TextList()
	}
	if lvl == Everything {
		if notes := text("DESCRIPTION"); notes != "" {
			m["notes"] = notes
		}
		var alarms []map[string]string
		for _, a := range in.Component.Find("VALARM") {
			al := map[string]string{}
			if l := a.Get("TRIGGER"); l != nil {
				al["trigger"] = l.Value
			}
			if l := a.Get("DESCRIPTION"); l != nil {
				al["description"] = l.Text()
			}
			alarms = append(alarms, al)
		}
		if alarms != nil {
			m["reminders"] = alarms
		}
	}
	return m
}
