// @file calendar.go
// @description The calendar service: its types, the household facts every answer needs (display zone, people, settings), the viewer's view of a collection, and the JSON shapes of docs/api/calendars.md.
// Used by: internal/server (wiring), internal/contacts (With us, Coming up), tests.
//
// calendar sits over calstore, recur and visibility. Every answer that carries calendar data passes through
// visibility for the caller; this file keeps the one place that decides a viewer's level for an object.
package calendar

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"strings"
	"time"

	"ganigeorgiev.com/pocketbase/pocketbase/core"
	"ganigeorgiev.com/pocketbase/pocketbase/tools/router"

	"harbour/internal/calstore"
	"harbour/internal/calstore/ical"
	"harbour/internal/contentline"
	"harbour/internal/household"
	"harbour/internal/videolink"
	"harbour/internal/visibility"
)

// ProdID is the PRODID of objects Harbour writes.
const ProdID = "-//Harbour//Calendar 1//EN"

// Service is the calendar API.
type Service struct {
	app     core.App
	store   *calstore.Store
	vis     *visibility.Service
	source  SourceResolver
	plan    PlanResolver
	inviter Inviter
	pusher  Pusher

	term termCache
}

// New creates the service and plugs the computed calendars (Dinners, Birthdays, Public holidays) and the term rewriter into the store.
func New(app core.App, store *calstore.Store, vis *visibility.Service) *Service {
	s := &Service{app: app, store: store, vis: vis}
	store.RegisterComputed("meals", &mealsProvider{s: s})
	store.RegisterComputed("birthdays", &birthdaysProvider{s: s})
	store.RegisterComputed(HolidaysKind, &holidaysProvider{s: s})
	store.RegisterRewriter(s.TermRewriter())
	return s
}

// ---- household facts ----------------------------------------------------------------------------------------

// settings are the keys of household.settings the calendar reads.
type settings struct {
	TermCalendar string `json:"termCalendar"`
	PhoneRegion  string `json:"phoneRegion"`
	// Country is the household's chosen country for public holidays: a code, "none", or "" to follow the zone.
	Country string `json:"country"`
}

// facts are the household's zone, people and settings, read once per request.
type facts struct {
	TZ         *time.Location
	DinnerTime string
	Settings   settings
	People     []*core.Record
	// Cards are the person cards of the Family book, which a drop-off or pick-up may name instead of a member;
	// read once, when an event first needs them. Nil without the people read (basics).
	Cards *familyCards
}

func (s *Service) basics() (facts, error) {
	f := facts{TZ: time.UTC, DinnerTime: "18:00"}
	h, err := household.Get(s.app)
	if err != nil && !errors.Is(err, household.ErrNoHousehold) {
		return f, err
	}
	if h != nil {
		if tz, err := time.LoadLocation(h.GetString("timeZone")); err == nil && h.GetString("timeZone") != "" {
			f.TZ = tz
		}
		if dt := strings.TrimSpace(h.GetString("dinnerTime")); len(dt) == 5 {
			f.DinnerTime = dt
		}
		if raw := h.GetString("settings"); raw != "" {
			_ = json.Unmarshal([]byte(raw), &f.Settings) // unreadable settings mean no term calendar
		}
	}
	return f, nil
}

func (s *Service) facts() (facts, error) {
	f, err := s.basics()
	if err != nil {
		return f, err
	}
	if f.People, err = household.People(s.app); err != nil {
		return f, err
	}
	f.Cards = &familyCards{s: s}
	return f, nil
}

func (f facts) person(id string) *core.Record {
	for _, p := range f.People {
		if p.Id == id {
			return p
		}
	}
	return nil
}

// everyone is who a Family event with nobody named is for: the adults and kids.
func (f facts) everyone() []string {
	var ids []string
	for _, p := range f.People {
		if r := p.GetString("role"); r == "adult" || r == "kid" {
			ids = append(ids, p.Id)
		}
	}
	return ids
}

// present keeps the ids of people still in the household, in order. Without the people read (basics), it keeps all.
func (f facts) present(ids []string) []string {
	out := make([]string, 0, len(ids))
	for _, id := range ids {
		if f.People == nil || f.person(id) != nil {
			out = append(out, id)
		}
	}
	return out
}

// zone resolves the tz query parameter; "" is the household's zone.
func (f facts) zone(name string) (*time.Location, error) {
	if name == "" {
		return f.TZ, nil
	}
	return time.LoadLocation(name)
}

// ---- viewers and collections ----------------------------------------------------------------------------------

// view is a collection with the caller's level.
type view struct {
	C        calstore.Collection
	Level    visibility.Level
	ReadOnly bool
}

// calendars lists the calendar collections the viewer sees at busy or above, in the order of calendars.md.
func (s *Service) calendars(ctx context.Context, v visibility.Viewer) ([]view, error) {
	vs, err := s.vis.Collections(ctx, v, "calendar")
	if err != nil {
		return nil, err
	}
	out := make([]view, len(vs))
	for i, x := range vs {
		out[i] = view{C: x.Collection, Level: x.Level, ReadOnly: x.ReadOnly}
	}
	return out, nil
}

// viewOf returns the viewer's view of one collection; ok is false when the viewer sees nothing of it.
func (s *Service) viewOf(ctx context.Context, v visibility.Viewer, id string) (view, bool, error) {
	c, err := s.store.Collection(ctx, id)
	if errors.Is(err, calstore.ErrNotFound) {
		return view{}, false, nil
	}
	if err != nil {
		return view{}, false, err
	}
	lvl, err := s.vis.CollectionLevel(ctx, v, c)
	if err != nil {
		return view{}, false, err
	}
	if lvl < visibility.Busy {
		return view{}, false, nil
	}
	return view{C: *c, Level: lvl, ReadOnly: !s.vis.CanWrite(ctx, v, c)}, true, nil
}

// objectView is a stored object with the viewer's level for it and its collection.
type objectView struct {
	Obj   calstore.Object
	Coll  view
	Level visibility.Level
}

// openObject loads an object by id for a viewer. ok is false when it is missing or the viewer sees nothing of it.
func (s *Service) openObject(ctx context.Context, v visibility.Viewer, id string) (objectView, bool, error) {
	obj, err := s.store.ObjectByID(ctx, id)
	if errors.Is(err, calstore.ErrNotFound) {
		return objectView{}, false, nil
	}
	if err != nil {
		return objectView{}, false, err
	}
	cv, ok, err := s.viewOf(ctx, v, obj.Collection)
	if err != nil || !ok || cv.C.Kind != "calendar" {
		return objectView{}, false, err
	}
	lvl := s.vis.ObjectLevel(v, &cv.C, cv.Level, obj.Index)
	if lvl < visibility.Busy {
		return objectView{}, false, nil
	}
	return objectView{Obj: *obj, Coll: cv, Level: lvl}, true, nil
}

// ---- JSON shapes ----------------------------------------------------------------------------------------------------

// CollectionJSON is a calendar as GET /api/calendar/collections lists it.
type CollectionJSON struct {
	ID          string `json:"id"`
	Kind        string `json:"kind"`
	Slug        string `json:"slug"`
	Name        string `json:"name"`
	Hue         string `json:"hue"`
	Description string `json:"description"`
	Owner       string `json:"owner"`
	Family      bool   `json:"family"`
	Source      string `json:"source"`
	Computed    string `json:"computed"`
	Component   string `json:"component"`
	Work        bool   `json:"work"`
	LeaveOut    bool   `json:"leaveOut"`
	ReadOnly    bool   `json:"readOnly"`
	Level       string `json:"level"`
	Order       int    `json:"order"`
	DavPath     string `json:"davPath"`
	Modseq      int64  `json:"modseq"`
	RuleEpoch   int64  `json:"ruleEpoch"`
	// Origin is the origin line of the calendar's events for the viewer: "Your calendar", "Outlook (work) · read-only".
	Origin string `json:"origin"`
	// AlarmTimed and AlarmDay are the default reminder of the calendar: a duration trigger, "" for none. New web events get it unless they carry reminders of their own.
	AlarmTimed string `json:"alarmTimed"`
	AlarmDay   string `json:"alarmDay"`
}

// DavPath is where the viewer's phone finds a collection (dav.md: own slug, family and computed ones by slug, others' as _<owner>_<slug>).
func DavPath(viewer string, c *calstore.Collection) string {
	home := "calendars"
	if c.Kind == "addressbook" {
		home = "addressbooks"
	}
	slug := c.Slug
	if c.Owner != "" && c.Owner != viewer {
		slug = "_" + c.Owner + "_" + c.Slug
	}
	return "/dav/" + home + "/" + viewer + "/" + slug + "/"
}

func collectionJSON(o *origins, v view) CollectionJSON {
	c := v.C
	viewer := o.viewer.User
	return CollectionJSON{
		ID: c.ID, Kind: c.Kind, Slug: c.Slug, Name: c.Name, Hue: c.Hue, Description: c.Description, Owner: c.Owner,
		Family: c.Family(), Source: c.Source, Computed: c.Computed, Component: c.Component, Work: c.Work, LeaveOut: c.LeaveOut,
		ReadOnly: v.ReadOnly, Level: v.Level.String(), Order: c.Order, DavPath: DavPath(viewer, &c), Modseq: c.Modseq, RuleEpoch: c.RuleEpoch,
		Origin: o.line(v), AlarmTimed: c.AlarmTimed, AlarmDay: c.AlarmDay,
	}
}

// ObjectJSON is an object with its overrides, as the viewer may see them.
type ObjectJSON struct {
	ID         string          `json:"id"`
	Collection string          `json:"collection"`
	Href       string          `json:"href"`
	UID        string          `json:"uid"`
	ETag       string          `json:"etag"`
	Level      string          `json:"level"`
	ReadOnly   bool            `json:"readOnly"`
	Updated    string          `json:"updated"`
	Master     ical.Event      `json:"master"`
	Overrides  []ical.Override `json:"overrides"`
	// Conference is the join address the provider gave the master (videolink.Conference), for a viewer who sees it in
	// full; the panel finds a video call in it and in the fields it edits.
	Conference string `json:"conference,omitempty"`
}

// objectJSON redacts the object for the viewer. root is the parsed text.
func (s *Service) objectJSON(v visibility.Viewer, ov objectView, root *contentline.Component, tz *time.Location) (ObjectJSON, error) {
	master, overrides, err := ical.Read(root, tz)
	if err != nil {
		return ObjectJSON{}, fmt.Errorf("read %s: %w", ov.Obj.Href, err)
	}
	out := ObjectJSON{
		ID: ov.Obj.ID, Collection: ov.Obj.Collection, Href: ov.Obj.Href, UID: ov.Obj.UID, Level: ov.Level.String(),
		ETag: visibility.RedactedETag(ov.Obj.ETag, ov.Level), ReadOnly: ov.Coll.ReadOnly || ov.Level < visibility.Everything,
		Updated: ov.Obj.Updated.UTC().Format("2006-01-02 15:04:05.000Z"), Overrides: []ical.Override{},
	}
	master = ical.ForClient(master, root, tz)
	for i := range overrides {
		overrides[i].Event = ical.ForClient(overrides[i].Event, root, tz)
	}
	out.Master = redactEvent(master, ov.Level, ov.Coll.C.Work)
	if ov.Level == visibility.Everything {
		for _, c := range root.Children {
			if c.Name == "VEVENT" && c.Get("RECURRENCE-ID") == nil {
				out.Conference = videolink.Conference(c)
				break
			}
		}
	}
	comps := overrideComponents(root)
	for i, o := range overrides {
		lvl := ov.Level
		if i < len(comps) {
			lvl = visibility.Min(lvl, s.vis.ComponentLevel(v, &ov.Coll.C, ov.Coll.Level, comps[i]))
		}
		if lvl < visibility.Busy {
			continue
		}
		o.Event = redactEvent(o.Event, lvl, ov.Coll.C.Work)
		out.Overrides = append(out.Overrides, o)
	}
	return out, nil
}

// overrideComponents are the VEVENTs of root after the master, in the order ical.Read lists the overrides.
func overrideComponents(root *contentline.Component) []*contentline.Component {
	var comps []*contentline.Component
	var master *contentline.Component
	for _, c := range root.Children {
		if c.Name != "VEVENT" {
			continue
		}
		if c.Get("RECURRENCE-ID") == nil && master == nil {
			master = c
			continue
		}
		comps = append(comps, c)
	}
	if master == nil && len(comps) > 0 {
		comps = comps[1:]
	}
	return comps
}

// redactEvent is the JSON twin of the redaction levels (calendars.md, What each level keeps).
func redactEvent(ev ical.Event, level visibility.Level, work bool) ical.Event {
	return visibility.RedactEvent(ev, level, work)
}

// ---- errors ---------------------------------------------------------------------------------------------------------

// apiError writes PocketBase's error shape with data that is not a validation error (data.fields, data.object, data.card).
func apiError(e *core.RequestEvent, status int, message string, data map[string]any) error {
	if data == nil {
		data = map[string]any{}
	}
	return e.JSON(status, map[string]any{"status": status, "message": message, "data": data})
}

// fieldsError is a 400 whose data.fields names what is wrong.
func fieldsError(e *core.RequestEvent, message string, fields map[string]string) error {
	return apiError(e, http.StatusBadRequest, message, map[string]any{"fields": fields})
}

// fail maps store errors to API answers.
func fail(e *core.RequestEvent, err error) error {
	var apiErr *router.ApiError
	var invalid *calstore.InvalidError
	var conflict *calstore.UIDConflictError
	var rq *reqError
	switch {
	case errors.As(err, &apiErr):
		return apiErr
	case errors.As(err, &rq):
		return apiError(e, rq.Status, rq.Message, rq.Data)
	case errors.Is(err, calstore.ErrNotFound):
		return e.NotFoundError("Not found.", nil)
	case errors.Is(err, calstore.ErrReadOnly):
		return e.ForbiddenError("This calendar is read-only.", nil)
	case errors.Is(err, calstore.ErrRemoteUnavailable):
		return apiError(e, http.StatusServiceUnavailable, "The provider did not answer; nothing was changed.", nil)
	case errors.Is(err, calstore.ErrPrecondition):
		return apiError(e, http.StatusPreconditionFailed, "Someone changed this since you opened it.", nil)
	case errors.As(err, &invalid):
		return fieldsError(e, invalid.Message, map[string]string{invalid.Precondition: invalid.Message})
	case errors.As(err, &conflict):
		return apiError(e, http.StatusConflict, "Another event already has this UID.", nil)
	}
	return e.InternalServerError("", err)
}

// reqError is a refusal the service decides itself: a status, a message and optional data (data.fields, data.object).
type reqError struct {
	Status  int
	Message string
	Data    map[string]any
}

func (r *reqError) Error() string { return r.Message }

func badFields(message string, fields map[string]string) error {
	return &reqError{Status: http.StatusBadRequest, Message: message, Data: map[string]any{"fields": fields}}
}

func forbidden(message string) error {
	return &reqError{Status: http.StatusForbidden, Message: message}
}

var errTermCalendar = &reqError{Status: http.StatusConflict, Message: "Choose the school holidays calendar first"}

// readMaster reads the master event of a parsed object.
func readMaster(root *contentline.Component, f facts) (ical.Event, []ical.Override, error) {
	m, o, err := ical.Read(root, f.TZ)
	return m, o, err
}

func apiNotFound(what string) error {
	return &reqError{Status: http.StatusNotFound, Message: what + " not found."}
}

// Zone is the household's display zone.
func (s *Service) Zone() (*time.Location, error) {
	f, err := s.basics()
	return f.TZ, err
}
