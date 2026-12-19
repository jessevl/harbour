// @file meals.go
// @description Dinners: reading the `meals` rows for a window, the validation and createdBy/updatedBy hooks, and the computed Dinners calendar phones see (one transparent event a day at the dinner time).
// Used by: range.go (the dinner row and the status line), hooks.go, calstore (computed collections).
//
// Meals are native rows read and written through PocketBase's record API; the rules are in migration 015.
// Care is changed through care and meals only through this record API, never by writing events.
package calendar

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"strings"
	"time"

	"ganigeorgiev.com/pocketbase/dbx"
	validation "ganigeorgiev.com/pocketbase/ozzo-validation/v4"
	"ganigeorgiev.com/pocketbase/pocketbase/core"

	"harbour/internal/calstore"
	"harbour/internal/calstore/ical"
	"harbour/internal/contentline"
	"harbour/internal/visibility"
)

// MealJSON is one dinner in a range answer.
type MealJSON struct {
	ID        string `json:"id"`
	Date      string `json:"date"`
	Dish      string `json:"dish"`
	Cook      string `json:"cook"`
	Verb      string `json:"verb"`
	Anyone    bool   `json:"anyone"`
	NoCooking bool   `json:"noCooking"`
	Reason    string `json:"reason"`
}

type mealRow struct {
	ID        string `db:"id"`
	Date      string `db:"date"`
	Dish      string `db:"dish"`
	Cook      string `db:"cook"`
	Verb      string `db:"verb"`
	Anyone    bool   `db:"anyone"`
	NoCooking bool   `db:"noCooking"`
	Reason    string `db:"reason"`
	Updated   string `db:"updated"`
}

const mealCols = "id, date, COALESCE(dish, '') AS dish, COALESCE(cook, '') AS cook, COALESCE(verb, '') AS verb, anyone, noCooking, COALESCE(reason, '') AS reason, updated"

// Planned says whether the dinner has an owner: a dish, anyone, or no cooking (the status line and the Sunday review count it).
func (m MealJSON) Planned() bool { return m.Dish != "" || m.Anyone || m.NoCooking }

// Meals lists the dinners from from (inclusive) to to (exclusive), YYYY-MM-DD, that the viewer may see; family reads it for Today and the review.
func (s *Service) Meals(ctx context.Context, v visibility.Viewer, from, to string) ([]MealJSON, error) {
	return s.mealsBetween(ctx, v, from, to)
}

func (r mealRow) json() MealJSON {
	return MealJSON{ID: r.ID, Date: r.Date, Dish: r.Dish, Cook: r.Cook, Verb: r.Verb, Anyone: r.Anyone, NoCooking: r.NoCooking, Reason: r.Reason}
}

func (s *Service) mealRows(from, to string) ([]mealRow, error) {
	var rows []mealRow
	err := s.app.DB().NewQuery("SELECT " + mealCols + " FROM meals WHERE date >= {:a} AND date < {:b} ORDER BY date").Bind(dbx.Params{"a": from, "b": to}).All(&rows)
	if err != nil {
		return nil, fmt.Errorf("read meals: %w", err)
	}
	return rows, nil
}

// mealsVisible says whether the viewer sees the Dinners calendar.
func (s *Service) mealsVisible(ctx context.Context, v visibility.Viewer) bool {
	c, err := s.store.CollectionBySlug(ctx, "", "calendar", "meals")
	if err != nil {
		return false
	}
	lvl, err := s.vis.CollectionLevel(ctx, v, c)
	return err == nil && lvl >= visibility.Titles
}

// mealsBetween lists the dinners from from (inclusive) to to (exclusive) that the viewer may see.
func (s *Service) mealsBetween(ctx context.Context, v visibility.Viewer, from, to string) ([]MealJSON, error) {
	out := []MealJSON{}
	if !s.mealsVisible(ctx, v) {
		return out, nil
	}
	rows, err := s.mealRows(from, to)
	if err != nil {
		return nil, err
	}
	for _, r := range rows {
		out = append(out, r.json())
	}
	return out, nil
}

// mealsVersion changes whenever a dinner is added, changed or removed.
func (s *Service) mealsVersion() (string, error) {
	var row struct {
		N       int    `db:"n"`
		Updated string `db:"u"`
		IDs     string `db:"ids"`
	}
	err := s.app.DB().NewQuery("SELECT COUNT(*) AS n, COALESCE(MAX(updated), '') AS u, COALESCE(MAX(rowid), 0) AS ids FROM meals").One(&row)
	if err != nil {
		return "", fmt.Errorf("meals version: %w", err)
	}
	return fmt.Sprintf("%d.%s.%s", row.N, row.Updated, row.IDs), nil
}

// ---- hooks -------------------------------------------------------------------------------------------------------

// RegisterMealHooks validates dinners whoever writes them and records who created and changed them.
func RegisterMealHooks(app core.App) {
	app.OnRecordValidate("meals").BindFunc(func(e *core.RecordEvent) error {
		if err := checkMeal(e.App, e.Record); err != nil {
			return err
		}
		return e.Next()
	})
	app.OnRecordCreateRequest("meals").BindFunc(func(e *core.RecordRequestEvent) error {
		if e.Auth != nil && e.Auth.Collection().Name == "users" {
			e.Record.Set("createdBy", e.Auth.Id)
			e.Record.Set("updatedBy", e.Auth.Id)
		}
		return e.Next()
	})
	app.OnRecordUpdateRequest("meals").BindFunc(func(e *core.RecordRequestEvent) error {
		if e.Auth != nil && e.Auth.Collection().Name == "users" {
			e.Record.Set("updatedBy", e.Auth.Id)
		}
		return e.Next()
	})
}

// checkMeal enforces calendars.md, Dinners, Validation.
func checkMeal(app core.App, r *core.Record) error {
	errs := validation.Errors{}
	dish := strings.TrimSpace(r.GetString("dish"))
	anyone, noCooking := r.GetBool("anyone"), r.GetBool("noCooking")
	if _, err := time.Parse("2006-01-02", r.GetString("date")); err != nil {
		errs["date"] = validation.NewError("validation_invalid_date", "The date must be YYYY-MM-DD.")
	}
	if dish == "" && !anyone && !noCooking {
		errs["dish"] = validation.NewError("validation_required", "A dinner needs a dish, anyone or no cooking.")
	}
	if r.GetString("reason") != "" && !noCooking {
		errs["reason"] = validation.NewError("validation_invalid_reason", "A reason goes with no cooking only.")
	}
	if cook := r.GetString("cook"); cook != "" {
		if rec, err := app.FindRecordById("users", cook); err != nil || rec == nil {
			errs["cook"] = validation.NewError("validation_invalid_cook", "The cook must be a person of the household.")
		}
	}
	if len(errs) > 0 {
		return errs
	}
	return nil
}

// ---- the computed Dinners calendar ---------------------------------------------------------------------------------

type mealsProvider struct{ s *Service }

// Version is a hash of the dinners and the dinner time.
func (p *mealsProvider) Version(ctx context.Context, viewer string, c *calstore.Collection) (string, error) {
	v, err := p.s.mealsVersion()
	if err != nil {
		return "", err
	}
	f, err := p.s.basics()
	if err != nil {
		return "", err
	}
	sum := sha256.Sum256([]byte(v + "|" + f.DinnerTime + "|" + f.TZ.String()))
	return hex.EncodeToString(sum[:8]), nil
}

// List returns one event per dinner row.
func (p *mealsProvider) List(ctx context.Context, viewer string, c *calstore.Collection) ([]calstore.ComputedObject, error) {
	f, err := p.s.facts()
	if err != nil {
		return nil, err
	}
	var rows []mealRow
	if err := p.s.app.DB().NewQuery("SELECT " + mealCols + " FROM meals ORDER BY date").All(&rows); err != nil {
		return nil, fmt.Errorf("read meals: %w", err)
	}
	out := make([]calstore.ComputedObject, 0, len(rows))
	for _, r := range rows {
		root, err := mealEvent(r, f)
		if err != nil {
			continue // a row with an unreadable date is not an event
		}
		data := root.Bytes()
		ix, err := ical.ReadIndex(root, f.TZ)
		if err != nil {
			continue
		}
		out = append(out, calstore.ComputedObject{Href: "meal-" + r.Date + ".ics", UID: "meal-" + r.Date + "@harbour", ETag: calstore.ETagOf(data), Data: data, Index: ix})
	}
	return out, nil
}

// mealEvent is the phone's view of a dinner: an hour at the dinner time, transparent so it never makes anyone busy.
func mealEvent(r mealRow, f facts) (*contentline.Component, error) {
	day, err := time.Parse("2006-01-02", r.Date)
	if err != nil {
		return nil, err
	}
	var h, m int
	fmt.Sscanf(f.DinnerTime, "%d:%d", &h, &m)
	start := time.Date(day.Year(), day.Month(), day.Day(), h, m, 0, 0, f.TZ)
	stamp := start.UTC().Format("20060102T150405Z")
	if t, err := time.Parse("2006-01-02 15:04:05.000Z", r.Updated); err == nil {
		stamp = t.UTC().Format("20060102T150405Z")
	}
	root := contentline.NewComponent("VCALENDAR")
	root.Add(contentline.NewLine("VERSION", "2.0"))
	root.Add(contentline.NewLine("PRODID", ProdID))
	ev := contentline.NewComponent("VEVENT")
	root.AddChild(ev)
	ev.Add(contentline.NewTextLine("UID", "meal-"+r.Date+"@harbour"))
	ev.Add(contentline.NewLine("DTSTAMP", stamp))
	ds := contentline.NewLine("DTSTART", start.Format("20060102T150405"))
	ds.SetParam("TZID", f.TZ.String())
	de := contentline.NewLine("DTEND", start.Add(time.Hour).Format("20060102T150405"))
	de.SetParam("TZID", f.TZ.String())
	ev.Add(ds)
	ev.Add(de)
	ev.Add(contentline.NewTextLine("SUMMARY", mealSummary(r, f)))
	ev.Add(contentline.NewLine("TRANSP", "TRANSPARENT"))
	if err := root.Check(); err != nil {
		return nil, err
	}
	return root, nil
}

// mealSummary reads "Dinner: Pasta pesto (Jelle cooks)" or "Dinner: At Oma's, no cooking".
func mealSummary(r mealRow, f facts) string {
	title := strings.TrimSpace(r.Dish)
	switch {
	case r.NoCooking:
		if r.Reason != "" {
			title = r.Reason
		}
		if title == "" {
			return "Dinner: no cooking"
		}
		return "Dinner: " + title + ", no cooking"
	case title == "":
		title = "to be decided"
	}
	switch {
	case r.Anyone:
		return "Dinner: " + title + " (anyone)"
	case r.Cook != "":
		if p := f.person(r.Cook); p != nil {
			verb := r.Verb
			if verb == "" {
				verb = "cooks"
			}
			return "Dinner: " + title + " (" + p.GetString("name") + " " + verb + ")"
		}
	}
	return "Dinner: " + title
}
