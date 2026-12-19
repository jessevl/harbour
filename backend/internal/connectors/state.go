// @file state.go
// @description Connector states and the buoy's words: ok, syncing, failing after three failures or half an hour (a feed whose link has refused for a day says so), revoked at once; the check history; the realtime messages `connectors` and `sources`.
// Used by: sync.go, live.go, move.go, routes.go.
//
// The words are made here so every screen says the same thing ("Outlook not reachable"). The history keeps an error
// code, never the provider's error text: that text could carry a URL or a token.
package connectors

import (
	"errors"
	"fmt"
	"time"
	"unicode/utf8"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"

	"harbour/internal/household"
	"harbour/internal/realtime"
)

// Topics published to clients.
const (
	TopicConnectors = "connectors"
	TopicSources    = "sources"
)

// failingAfter is how many failed checks in a row, or how long since the first, make a connector `failing`.
const (
	failingCount = 3
	failingSpan  = 30 * time.Minute
	logKeep      = 50
	maxNote      = 2000 // bytes of a history row's note
	// linkBrokenAfter is how long a feed's link must keep answering 401 to 410 before the words say it no longer works
	// rather than that it is not reachable (a bot check or a redeploy passes within it).
	linkBrokenAfter = 24 * time.Hour
)

// displayName is what the buoy calls a connector.
func displayName(rec *core.Record) string {
	switch rec.GetString("provider") {
	case "microsoft":
		return "Outlook"
	case "google":
		return "Google"
	case "icloud":
		return "iCloud"
	}
	if l := rec.GetString("label"); l != "" {
		return l
	}
	return "Calendar"
}

func wordsFailing(rec *core.Record) string { return displayName(rec) + " not reachable" }
func wordsLinkBroken(rec *core.Record) string {
	return displayName(rec) + " link no longer works"
}
func wordsRevoked(rec *core.Record) string {
	return displayName(rec) + " needs you to sign in again"
}

// errorCode reduces an error to a short code for the history.
func errorCode(err error) string {
	var rl *RateLimitedError
	var ref *RefusedError
	switch {
	case err == nil:
		return ""
	case errors.As(err, &ref):
		return "refused"
	case errors.Is(err, ErrRevoked):
		return "revoked"
	case errors.Is(err, ErrUnreachable):
		return "unreachable"
	case errors.As(err, &rl):
		return "rate-limited"
	case errors.Is(err, ErrTooLarge):
		return "too-large"
	case errors.Is(err, ErrNotCalendar):
		return "not-calendar"
	case errors.Is(err, ErrTooMany):
		return "too-many"
	case errors.Is(err, ErrIncomplete):
		return "incomplete"
	case errors.Is(err, ErrLinkBroken):
		return "link-broken"
	}
	return "error"
}

// Stats is what one check did.
type Stats struct {
	Added, Changed, Removed int
	Status                  int
	Note                    string
}

func (s *Stats) add(o Stats) {
	s.Added += o.Added
	s.Changed += o.Changed
	s.Removed += o.Removed
	if o.Status != 0 {
		s.Status = o.Status
	}
	if o.Note != "" {
		if s.Note != "" {
			s.Note += "; "
		}
		s.Note += o.Note
	}
}

// Any reports whether the check changed anything.
func (s Stats) Any() bool { return s.Added+s.Changed+s.Removed > 0 }

// logCheck writes one history row and keeps the last 50.
func (r *Registry) logCheck(id string, st Stats, err error) {
	result := "unchanged"
	switch {
	case err != nil:
		result = "failed"
	case st.Any():
		result = "changed"
	}
	note := st.Note
	if len(note) > maxNote { // many refused objects in one check: the first ones say enough
		cut := maxNote
		for cut > 0 && !utf8.RuneStart(note[cut]) {
			cut--
		}
		note = note[:cut] + "; and more"
	}
	now := r.Now()
	_, _ = r.app.DB().NewQuery("INSERT INTO connector_log (id, connector, at, result, status, added, changed, removed, error, note) VALUES ({:id}, {:c}, {:at}, {:res}, {:st}, {:a}, {:ch}, {:rm}, {:err}, {:note})").
		Bind(dbx.Params{"id": core.GenerateDefaultRandomId(), "c": id, "at": now.UTC().Format("2006-01-02 15:04:05.000000Z"), "res": result, "st": st.Status,
			"a": st.Added, "ch": st.Changed, "rm": st.Removed, "err": errorCode(err), "note": note}).Execute()
	_, _ = r.app.DB().NewQuery("DELETE FROM connector_log WHERE connector = {:c} AND at < (SELECT at FROM connector_log WHERE connector = {:c} ORDER BY at DESC LIMIT 1 OFFSET {:keep})").
		Bind(dbx.Params{"c": id, "keep": logKeep - 1}).Execute()
}

// succeed records a finished check: ok again, counters cleared.
func (r *Registry) succeed(rec *core.Record, st Stats) error {
	before := rec.GetString("state") + "|" + rec.GetString("stateWords")
	now := r.Now()
	rec.Set("state", "ok")
	rec.Set("stateWords", "")
	rec.Set("failCount", 0)
	r.setTime(rec, "firstFailAt", time.Time{})
	r.setTime(rec, "lastSyncAt", now)
	if st.Any() {
		r.setTime(rec, "lastChangeAt", now)
	}
	r.touchFeed(rec, st)
	if rec.GetDateTime("since").IsZero() {
		r.setTime(rec, "since", now)
	}
	if err := r.app.Save(rec); err != nil {
		return fmt.Errorf("save connector %s: %w", rec.Id, err)
	}
	r.logCheck(rec.Id, st, nil)
	r.publish(rec, before != "ok|")
	return nil
}

// fail records a failed check and maps the error to a state: revoked at once, failing after three in a row or half an
// hour. It returns the delay to wait before the next check (zero for a revoked connector, which stops).
func (r *Registry) fail(rec *core.Record, err error) time.Duration {
	before := rec.GetString("state") + "|" + rec.GetString("stateWords")
	now := r.Now()
	var rl *RateLimitedError
	sched := scheduleOf(rec)
	delay := sched.interval()
	switch {
	case errors.Is(err, ErrRevoked):
		rec.Set("state", "revoked")
		rec.Set("stateWords", wordsRevoked(rec))
		delay = 0
	case errors.As(err, &rl):
		delay = max(rl.After, delay)
		r.count(rec, now)
	default:
		r.count(rec, now)
		n := rec.GetInt("failCount")
		first := rec.GetDateTime("firstFailAt").Time()
		if n >= failingCount || (!first.IsZero() && now.Sub(first) > failingSpan) {
			rec.Set("state", "failing")
			rec.Set("stateWords", wordsFailing(rec))
			if errors.Is(err, ErrLinkBroken) && !first.IsZero() && now.Sub(first) >= linkBrokenAfter {
				rec.Set("stateWords", wordsLinkBroken(rec))
			}
		} else if rec.GetString("state") == "syncing" {
			rec.Set("state", "ok")
		}
		if rec.GetString("state") == "failing" {
			delay = min(delay<<min(max(n-1, 0), 6), failingSpan)
		}
	}
	if serr := r.app.Save(rec); serr != nil {
		return delay
	}
	r.logCheck(rec.Id, Stats{}, err)
	r.publish(rec, before != rec.GetString("state")+"|"+rec.GetString("stateWords"))
	if rec.GetString("state") == "revoked" {
		r.restartMail(rec.Id) // its mail account finds the refusal at once and shows `reconnect`
	}
	return delay
}

func (r *Registry) count(rec *core.Record, now time.Time) {
	rec.Set("failCount", rec.GetInt("failCount")+1)
	if rec.GetDateTime("firstFailAt").IsZero() {
		r.setTime(rec, "firstFailAt", now)
	}
}

// publish tells open screens: the owner gets the full message, other adults the short one; `sources` goes to the owner
// (and to every adult when the connector is a family feed) when the state words changed.
func (r *Registry) publish(rec *core.Record, sources bool) {
	if len(r.app.SubscriptionsBroker().Clients()) == 0 {
		return
	}
	owner := rec.GetString("user")
	loc := r.zone()
	full := map[string]any{"id": rec.Id, "state": rec.GetString("state"), "stateWords": rec.GetString("stateWords"),
		"lastSyncAt": rfc(r.timeOf(rec, "lastSyncAt"), loc), "moving": r.movingOf(rec.Id)}
	short := map[string]any{"id": rec.Id, "state": rec.GetString("state"), "stateWords": rec.GetString("stateWords")}
	realtime.Publish(r.app, TopicConnectors, func(viewer *core.Record) (any, bool) {
		switch {
		case viewer.Id == owner:
			return full, true
		case viewer.GetString("role") == string(household.RoleAdult):
			return short, true
		}
		return nil, false
	})
	if sources {
		realtime.Publish(r.app, TopicSources, func(viewer *core.Record) (any, bool) {
			return map[string]any{"changed": true}, viewer.Id == owner
		})
	}
}

// PublishSources tells a person their buoy list changed (a mail account's state, say).
func (r *Registry) PublishSources(user string) {
	realtime.Publish(r.app, TopicSources, func(viewer *core.Record) (any, bool) {
		return map[string]any{"changed": true}, viewer.Id == user
	})
}
