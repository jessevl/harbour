// @file reminders.go
// @description Event reminders by push: the `calendar-reminders` job, once a minute, reads the calendar as each person with a reminder subscription for the next 8 days and tells them the alarms that fell in the last 2 minutes. A reminder is sent once (a row in push_reminders is the claim), and only for events the person sees at Everything and that are for them.
// Used by: server wiring (SetPush, RegisterReminderJobs).
//
// Who hears: the people an event is for (its lanes); an event for nobody belongs to the calendar's owner, and a Family-calendar event for nobody goes to the adults (the kids follow their own switch only for what is theirs). Each person's own Range gives the level, so what the visibility matrix hides never rings (exit `PUSH reminder`). An event that moved has a new alarm time and rings again at it. The notice never falls back to e-mail.
package calendar

import (
	"context"
	"fmt"
	"slices"
	"time"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"

	"harbour/internal/household"
	"harbour/internal/jobs"
	"harbour/internal/push"
	"harbour/internal/visibility"
)

const (
	// reminderLate is how long after its time an alarm is still rung (the job runs every minute).
	reminderLate = 2 * time.Minute
	// reminderAhead is how far ahead the job reads the calendar.
	reminderAhead = 8 * 24 * time.Hour
	// reminderKeep is how long the rows of sent reminders are kept.
	reminderKeep = 30 * 24 * time.Hour
)

// Pusher is what the calendar needs of push.
type Pusher interface {
	Notify(ctx context.Context, userID string, n push.Notification) (string, error)
	UsersWith(group string) ([]string, error)
}

// SetPush plugs in push; without it no reminder is sent. Call it before the server starts.
func (s *Service) SetPush(p Pusher) { s.pusher = p }

// RegisterReminderJobs schedules `calendar-reminders` (every minute) and the purge of old rows (daily).
func RegisterReminderJobs(app core.App, s *Service) {
	jobs.Every(app, "calendar-reminders", "* * * * *", func() error { return s.SendReminders(context.Background()) })
	jobs.Every(app, "calendar-reminders-purge", "35 3 * * *", func() error {
		_, err := s.PurgeReminders(context.Background())
		return err
	})
}

// SendReminders tells every person with a reminder subscription the alarms that fell in the last two minutes.
func (s *Service) SendReminders(ctx context.Context) error {
	if s.pusher == nil {
		return nil
	}
	users, err := s.pusher.UsersWith(push.GroupReminder)
	if err != nil {
		return err
	}
	now := Now()
	var first error
	for _, id := range users {
		if err := s.remindOne(ctx, id, now); err != nil && first == nil {
			first = fmt.Errorf("reminders for %s: %w", id, err)
		}
	}
	return first
}

func (s *Service) remindOne(ctx context.Context, userID string, now time.Time) error {
	rec, err := s.app.FindRecordById("users", userID)
	if err != nil {
		return nil // the person is gone; their subscriptions go with them
	}
	v := visibility.ViewerOf(rec)
	f, err := s.facts()
	if err != nil {
		return err
	}
	// The window starts on the day of the oldest alarm that can still ring: an event that began earlier today may
	// carry an alarm "after the start".
	res, err := s.Range(ctx, v, RangeQuery{
		From: now.Add(-reminderLate).In(f.TZ).Format(time.DateOnly),
		To:   now.Add(reminderAhead).In(f.TZ).AddDate(0, 0, 1).Format(time.DateOnly),
	})
	if err != nil {
		return err
	}
	for _, in := range res.Instances {
		if !hears(v, in) {
			continue
		}
		for _, at := range in.Reminders {
			t, err := time.Parse(time.RFC3339, at)
			if err != nil || !t.After(now.Add(-reminderLate)) || t.After(now) {
				continue
			}
			if err := s.remind(ctx, userID, in, at, f.TZ, now); err != nil {
				return err
			}
		}
	}
	return nil
}

// hears reports whether the person is meant to hear the reminder of this instance: they see it at Everything, it is
// not cancelled, and it is theirs (a lane), or, for a Family event for nobody, they are an adult.
func hears(v visibility.Viewer, in InstanceJSON) bool {
	if in.Level != visibility.Everything.String() || in.cancelled || in.Status == "cancelled" {
		return false
	}
	if in.laneFamily {
		return v.Role == household.RoleAdult
	}
	return slices.Contains(in.Lanes, v.User)
}

// remind claims the reminder in push_reminders and, when the claim is new, sends it.
func (s *Service) remind(ctx context.Context, userID string, in InstanceJSON, at string, tz *time.Location, now time.Time) error {
	res, err := s.app.DB().NewQuery("INSERT OR IGNORE INTO push_reminders (id, `user`, object, instance, `at`, sentAt, created, updated) " +
		"VALUES ({:id}, {:user}, {:object}, {:instance}, {:at}, {:sent}, {:now}, {:now})").
		Bind(dbx.Params{"id": core.GenerateDefaultRandomId(), "user": userID, "object": in.Object, "instance": in.Key, "at": at,
			"sent": now.UTC().Format(time.RFC3339), "now": now.UTC().Format("2006-01-02 15:04:05.000Z")}).Execute()
	if err != nil {
		return fmt.Errorf("claim reminder: %w", err)
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return nil // rung before
	}
	start, err := time.Parse(time.RFC3339, in.Start)
	if err != nil {
		start = now
	}
	start = start.In(tz)
	when := start.Format("15:04")
	if in.AllDay {
		when = "All day"
	}
	body := when
	if place := orDefault(in.Location, in.Place); place != "" {
		body += " · " + place
	}
	_, err = s.pusher.Notify(ctx, userID, push.Notification{
		Kind: "reminder", Title: in.Summary, Body: body, NoMail: true,
		URL: "/calendar?date=" + start.Format(time.DateOnly) + "&event=" + in.Object,
		Tag: "rem-" + in.Key,
	})
	return err
}

// PurgeReminders deletes the rows of reminders sent more than 30 days ago.
func (s *Service) PurgeReminders(ctx context.Context) (int64, error) {
	res, err := s.app.DB().NewQuery("DELETE FROM push_reminders WHERE sentAt < {:before}").
		Bind(dbx.Params{"before": Now().UTC().Add(-reminderKeep).Format(time.RFC3339)}).WithContext(ctx).Execute()
	if err != nil {
		return 0, fmt.Errorf("purge reminders: %w", err)
	}
	return res.RowsAffected()
}
