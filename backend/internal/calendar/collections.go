// @file collections.go
// @description The calendar collections API: list, create, change and delete a calendar (calendars.md, Collections).
// Used by: routes.go.
package calendar

import (
	"context"
	"errors"
	"net/http"
	"regexp"
	"strings"

	"harbour/internal/calstore"
	"harbour/internal/household"
	"harbour/internal/visibility"
	"harbour/migrations"
)

// Collections lists the calendars the viewer sees, in pane order.
func (s *Service) Collections(ctx context.Context, v visibility.Viewer) ([]CollectionJSON, error) {
	vs, err := s.calendars(ctx, v)
	if err != nil {
		return nil, err
	}
	f, err := s.facts()
	if err != nil {
		return nil, err
	}
	o := s.originsFor(v, f)
	out := make([]CollectionJSON, len(vs))
	for i, x := range vs {
		out[i] = collectionJSON(o, x)
	}
	return out, nil
}

// CreateCollectionInput is the body of POST /api/calendar/collections.
type CreateCollectionInput struct {
	Name string `json:"name"`
	Hue  string `json:"hue"`
	Work bool   `json:"work"`
}

func validHue(h string) bool {
	for _, x := range migrations.Hues {
		if x == h {
			return true
		}
	}
	return false
}

var nonSlug = regexp.MustCompile(`[^a-z0-9]+`)

// slugFor makes a slug from a name: letters and digits, dashes between, a letter first.
func slugFor(name string) string {
	s := strings.Trim(nonSlug.ReplaceAllString(strings.ToLower(name), "-"), "-")
	if s == "" || s[0] < 'a' || s[0] > 'z' {
		s = "c-" + s
	}
	if len(s) > 36 {
		s = strings.Trim(s[:36], "-")
	}
	return s
}

// CreateCollection makes a local calendar of the caller's own.
func (s *Service) CreateCollection(ctx context.Context, v visibility.Viewer, in CreateCollectionInput) (*CollectionJSON, error) {
	fields := map[string]string{}
	if n := strings.TrimSpace(in.Name); n == "" || len(n) > 100 {
		fields["name"] = "1 to 100 characters"
	}
	if !validHue(in.Hue) {
		fields["hue"] = "one of the ten hues"
	}
	if len(fields) > 0 {
		return nil, badFields("Some fields are wrong.", fields)
	}
	if v.User == "" {
		return nil, forbidden("You may not add calendars.")
	}
	base := slugFor(in.Name)
	for i := 1; i < 100; i++ {
		slug := base
		if i > 1 {
			slug = base + "-" + itoa(i)
		}
		c, err := s.store.CreateCollection(ctx, calstore.Collection{
			Owner: v.User, Kind: "calendar", Component: "VEVENT", Slug: slug, Name: strings.TrimSpace(in.Name), Hue: in.Hue,
			Source: "local", Work: in.Work, LeaveOut: in.Work, Order: 20,
		})
		if errors.Is(err, calstore.ErrExists) {
			continue
		}
		if err != nil {
			return nil, err
		}
		cv, _, err := s.viewOf(ctx, v, c.ID)
		if err != nil {
			return nil, err
		}
		j := s.oneCollectionJSON(v, cv)
		return &j, nil
	}
	return nil, badFields("Choose another name.", map[string]string{"name": "too many calendars with this name"})
}

func itoa(n int) string {
	var b []byte
	for n > 0 {
		b = append([]byte{byte('0' + n%10)}, b...)
		n /= 10
	}
	return string(b)
}

// PatchCollectionInput is the body of PATCH /api/calendar/collections/{id}.
type PatchCollectionInput struct {
	Name        *string `json:"name"`
	Hue         *string `json:"hue"`
	Description *string `json:"description"`
	Work        *bool   `json:"work"`
	LeaveOut    *bool   `json:"leaveOut"`
	Order       *int    `json:"order"`
	// AlarmTimed and AlarmDay are the default reminder for events with a time and for all-day events: a duration such as "-PT15M", "" for none.
	AlarmTimed *string `json:"alarmTimed"`
	AlarmDay   *string `json:"alarmDay"`
}

// canManage says whether the viewer may change or delete a collection: its owner, or an adult for the family space.
func canManage(v visibility.Viewer, c *calstore.Collection) bool {
	if c.Owner != "" {
		return c.Owner == v.User
	}
	return v.Role == household.RoleAdult
}

// PatchCollection changes a calendar.
func (s *Service) PatchCollection(ctx context.Context, v visibility.Viewer, id string, in PatchCollectionInput) (*CollectionJSON, error) {
	cv, ok, err := s.viewOf(ctx, v, id)
	if err != nil {
		return nil, err
	}
	if !ok || cv.C.Kind != "calendar" {
		return nil, apiNotFound("Calendar")
	}
	if !canManage(v, &cv.C) {
		return nil, forbidden("You may not change this calendar.")
	}
	if cv.C.Computed != "" {
		return nil, badFields("This calendar is computed.", map[string]string{"id": "computed calendars cannot be changed"})
	}
	if in.Hue != nil && !validHue(*in.Hue) {
		return nil, badFields("Some fields are wrong.", map[string]string{"hue": "one of the ten hues"})
	}
	for field, v := range map[string]*string{"alarmTimed": in.AlarmTimed, "alarmDay": in.AlarmDay} {
		if v != nil && !calstore.ValidAlarm(*v) {
			return nil, badFields("Some fields are wrong.", map[string]string{field: "empty or a duration such as -PT15M"})
		}
	}
	if in.Name != nil && (strings.TrimSpace(*in.Name) == "" || len(*in.Name) > 100) {
		return nil, badFields("Some fields are wrong.", map[string]string{"name": "1 to 100 characters"})
	}
	if _, err := s.store.UpdateCollection(ctx, id, calstore.CollectionPatch{
		Name: in.Name, Hue: in.Hue, Description: in.Description, Work: in.Work, LeaveOut: in.LeaveOut, Order: in.Order, AlarmTimed: in.AlarmTimed, AlarmDay: in.AlarmDay,
	}); err != nil {
		return nil, err
	}
	cv, _, err = s.viewOf(ctx, v, id)
	if err != nil {
		return nil, err
	}
	j := s.oneCollectionJSON(v, cv)
	return &j, nil
}

// DeleteCollection deletes a calendar with its events when name is its name.
func (s *Service) DeleteCollection(ctx context.Context, v visibility.Viewer, id, name string) error {
	cv, ok, err := s.viewOf(ctx, v, id)
	if err != nil {
		return err
	}
	if !ok || cv.C.Kind != "calendar" {
		return apiNotFound("Calendar")
	}
	if !canManage(v, &cv.C) {
		return forbidden("You may not delete this calendar.")
	}
	switch {
	case cv.C.Slug == "personal" && cv.C.Owner != "":
		return &reqError{Status: http.StatusConflict, Message: "The personal calendar cannot be deleted."}
	case cv.C.Owner == "":
		return &reqError{Status: http.StatusConflict, Message: "The family calendars cannot be deleted."}
	case cv.C.Computed != "":
		return &reqError{Status: http.StatusConflict, Message: "Computed calendars cannot be deleted."}
	case name != cv.C.Name:
		return badFields("Type the calendar's name to delete it.", map[string]string{"name": "does not match"})
	}
	return s.store.DeleteCollection(ctx, id)
}

// oneCollectionJSON shapes a single collection for the viewer; the origin line falls back to the bare names when the household cannot be read.
func (s *Service) oneCollectionJSON(v visibility.Viewer, cv view) CollectionJSON {
	f, _ := s.facts()
	return collectionJSON(s.originsFor(v, f), cv)
}
