// @file question_test.go
// @description Tests of Today's care question (family.CareToday) and of the calendar adapter that gives care the adults' busy events: zone, times, free events left out, no titles.
package care_test

import (
	"context"
	"testing"
	"time"

	"harbour/internal/calendar"
	"harbour/internal/calstore"
	"harbour/internal/care"
	"harbour/internal/visibility"
)

func TestTodaysCareQuestion(t *testing.T) {
	w := newWorld(t)
	ctx := context.Background()
	jelle, _ := w.srv.App.FindRecordById("users", w.ids["jelle"])
	nina, _ := w.srv.App.FindRecordById("users", w.ids["nina"])
	day := func(s string) dayTime { return dayTime(s) }

	// Wednesday: nobody picks up Tim at 16:45.
	q, err := w.svc.Question(ctx, jelle, day("2026-11-11").time(t))
	if err != nil || q == nil || q.Kind != "care" || q.Text != "Nobody picks up Tim at 16:45" || q.Date != "2026-11-11" || q.Action != "open-care" {
		t.Errorf("Wednesday = %+v, %v", q, err)
	}
	// Monday 16 November: every handoff has someone.
	if q, _ := w.svc.Question(ctx, jelle, day("2026-11-16").time(t)); q != nil {
		t.Errorf("Monday has a question: %+v", q)
	}
	// Kids and nobody get none.
	if q, _ := w.svc.Question(ctx, nina, day("2026-11-19").time(t)); q != nil {
		t.Errorf("a kid got %+v", q)
	}
	if q, _ := w.svc.Question(ctx, nil, day("2026-11-19").time(t)); q != nil {
		t.Errorf("nobody got %+v", q)
	}
}

func TestCalendarEventsAreReducedToPeopleAndTimes(t *testing.T) {
	w := newWorld(t)
	app := w.srv.App
	store := calstore.New(app)
	cal := calendar.New(app, store, visibility.New(app, store))
	jelle, _ := app.FindRecordById("users", w.ids["jelle"])
	events, err := care.CalendarEvents{Cal: cal}.Busy(context.Background(), jelle, "2026-11-11", "2026-11-11")
	if err != nil {
		t.Fatal(err)
	}
	if len(events) == 0 {
		t.Fatal("no events on 11 November")
	}
	train := false
	for _, e := range events {
		if e.Date != "2026-11-11" {
			t.Errorf("event on %s", e.Date)
		}
		if e.Start == "05:45" && e.End == "06:30" {
			train = true // "Train to Utrecht", in the household's zone and not UTC
		}
		if e.End <= e.Start && e.End != "23:59" {
			t.Errorf("event ends before it starts: %+v", e)
		}
	}
	if !train {
		t.Errorf("the 05:45 train is not in %+v", events)
	}
}

// dayTime is a date as the time Today passes to Question: midnight in the household's zone.
type dayTime string

func (d dayTime) time(t *testing.T) time.Time {
	t.Helper()
	tm, err := time.ParseInLocation("2006-01-02", string(d), time.FixedZone("CET", 3600))
	if err != nil {
		t.Fatal(err)
	}
	return tm
}
