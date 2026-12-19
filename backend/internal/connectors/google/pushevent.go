// @file pushevent.go
// @description Writing an event changed in Harbour to Google: events.import for a new one (the UID stays), events.patch with If-Match for an edit (only the fields that differ, and the recurrence only when it differs), changed instances patched one by one, EXDATEs as deleted instances, and events.delete.
// Used by: provider.go (Push).
//
// A series is read first (events.get and the list of its instances by iCalUID). If it is not at the version Harbour last saw, nothing is
// sent: ErrPreconditionRemote, and the next check brings Google's version (the provider wins). Writes ask for sendUpdates=none,
// so editing an event with guests sends them nothing.
package google

import (
	"context"
	"errors"
	"net/http"
	"net/url"
	"sort"
	"strings"
	"time"

	"harbour/internal/connectors"
	"harbour/internal/contentline"
	"harbour/internal/recur"
)

func (p *Provider) pushEvent(ctx context.Context, c *connectors.Conn, calID string, op connectors.PushOp) (string, string, error) {
	switch op.Kind {
	case "delete":
		u, err := eventURL(calID, op.RemoteID, url.Values{"sendUpdates": {"none"}})
		if err != nil {
			return "", "", err
		}
		_, err = p.call(ctx, c, http.MethodDelete, u, map[string]string{"If-Match": masterEtag(op.IfVersion)}, nil, 404, 410)
		return op.RemoteID, "", err
	case "create":
		return p.createEvent(ctx, c, calID, op)
	}
	return p.updateEvent(ctx, c, calID, op)
}

func eventURL(calID, id string, q url.Values) (string, error) {
	path := "/calendars/" + url.PathEscape(calID) + "/events"
	if id != "" {
		path += "/" + url.PathEscape(id)
	}
	return apiURL(calBase, path, q)
}

func (p *Provider) createEvent(ctx context.Context, c *connectors.Conn, calID string, op connectors.PushOp) (string, string, error) {
	ls, err := parseLocal(op.Data)
	if err != nil {
		return "", "", connectors.Unmappable(err)
	}
	body := ls.Master
	body["iCalUID"] = ls.UID
	if ls.Series {
		rec := append([]string(nil), ls.Recurrence...)
		keys := make([]int64, 0, len(ls.ExdateText))
		for k := range ls.ExdateText {
			keys = append(keys, k)
		}
		sort.Slice(keys, func(i, j int) bool { return keys[i] < keys[j] })
		for _, k := range keys {
			rec = append(rec, ls.ExdateText[k])
		}
		body["recurrence"] = rec
	}
	u, err := eventURL(calID, "import", nil)
	if err != nil {
		return "", "", err
	}
	rep, err := p.call(ctx, c, http.MethodPost, u, nil, body)
	if err != nil {
		return "", "", err
	}
	created, err := decode(rep.Body)
	if err != nil {
		return "", "", err
	}
	id := str(created["id"])
	if ls.Series && len(ls.Overrides) > 0 {
		sr := &series{master: created}
		if err := p.applyInstances(ctx, c, calID, ls, sr); err != nil {
			return id, "", err
		}
	}
	version, err := p.currentVersion(ctx, c, calID, id)
	return id, version, err
}

func (p *Provider) updateEvent(ctx context.Context, c *connectors.Conn, calID string, op connectors.PushOp) (string, string, error) {
	ls, err := parseLocal(op.Data)
	if err != nil {
		return "", "", connectors.Unmappable(err)
	}
	remote, err := p.getEvent(ctx, c, calID, op.RemoteID)
	if err != nil {
		return "", "", err
	}
	if remote == nil || str(remote["status"]) == "cancelled" {
		return "", "", connectors.ErrPreconditionRemote // gone at Google: the next check removes it here
	}
	sr, err := p.readSeries(ctx, c, calID, remote)
	if err != nil {
		return "", "", err
	}
	if versionOf(remote, sr.excs) != op.IfVersion {
		return "", "", connectors.ErrPreconditionRemote
	}
	payload := diff(ls.Master, remote)
	if ls.Series || len(asList(remote["recurrence"])) > 0 {
		if rec := keptRecurrence(ls, remote); !sameStrings(rec, stringsOf(remote["recurrence"])) {
			payload["recurrence"] = rec
		}
	}
	if len(payload) > 0 {
		u, err := eventURL(calID, op.RemoteID, url.Values{"sendUpdates": {"none"}})
		if err != nil {
			return "", "", err
		}
		rep, err := p.call(ctx, c, http.MethodPatch, u, map[string]string{"If-Match": str(remote["etag"])}, payload)
		if err != nil {
			return "", "", err
		}
		if sr.master, err = decode(rep.Body); err != nil {
			return "", "", err
		}
	}
	if len(asList(sr.master["recurrence"])) > 0 {
		if err := p.applyInstances(ctx, c, calID, ls, sr); err != nil {
			return "", "", err
		}
	}
	version, err := p.currentVersion(ctx, c, calID, op.RemoteID)
	return op.RemoteID, version, err
}

// keptRecurrence is the recurrence Harbour writes: its RRULE and RDATE lines, and the EXDATEs Google has in the recurrence itself.
// A new EXDATE is not written there: it deletes the instance (applyInstances), which is how Google cancels one.
func keptRecurrence(ls *localSeries, remote obj) []string {
	rec := append([]string(nil), ls.Recurrence...)
	have := remoteExdates(remote)
	for k, text := range ls.ExdateText {
		if have[k] {
			rec = append(rec, text)
		}
	}
	return rec
}

// remoteExdates are the instants of the EXDATE lines in a master's recurrence.
func remoteExdates(master obj) map[int64]bool {
	out := map[int64]bool{}
	lines, err := recurrenceLines(asList(master["recurrence"]))
	if err != nil {
		return out
	}
	root := contentline.NewComponent("VCALENDAR")
	for _, l := range lines {
		if l.Name != "EXDATE" {
			continue
		}
		if ts, _, _, err := recur.DateTime(l, root, time.UTC); err == nil {
			for _, t := range ts {
				out[t.Unix()] = true
			}
		}
	}
	return out
}

func stringsOf(v any) []string {
	var out []string
	for _, x := range asList(v) {
		out = append(out, str(x))
	}
	return out
}

func sameStrings(a, b []string) bool {
	a, b = append([]string(nil), a...), append([]string(nil), b...)
	sort.Strings(a)
	sort.Strings(b)
	return strings.Join(a, "\n") == strings.Join(b, "\n")
}

// applyInstances writes the changed instances and the cancelled ones of a series.
func (p *Provider) applyInstances(ctx context.Context, c *connectors.Conn, calID string, ls *localSeries, sr *series) error {
	byStart := map[int64]obj{}
	for _, x := range sr.excs {
		if t, _, _, ok := gtime(sub(x, "originalStartTime")); ok {
			byStart[t.Unix()] = x
		}
	}
	masterID := str(sr.master["id"])
	instance := func(t time.Time, allDay bool) string {
		if x := byStart[t.Unix()]; x != nil {
			return str(x["id"])
		}
		if allDay {
			return masterID + "_" + t.Format("20060102")
		}
		return masterID + "_" + t.UTC().Format("20060102T150405Z")
	}
	for _, ov := range ls.Overrides {
		x := byStart[ov.RID.Unix()]
		if x != nil && str(x["status"]) == "cancelled" {
			continue
		}
		d := ov.Payload
		delete(d, "reminders")
		if x != nil {
			d = diff(d, x)
		}
		if len(d) == 0 {
			continue
		}
		u, err := eventURL(calID, instance(ov.RID, ov.AllDay), url.Values{"sendUpdates": {"none"}})
		if err != nil {
			return err
		}
		if _, err := p.call(ctx, c, http.MethodPatch, u, nil, d); err != nil {
			return err
		}
	}
	have := remoteExdates(sr.master)
	for _, ex := range ls.Exdates {
		x := byStart[ex.At.Unix()]
		if have[ex.At.Unix()] || (x != nil && str(x["status"]) == "cancelled") {
			continue
		}
		u, err := eventURL(calID, instance(ex.At, ex.AllDay), url.Values{"sendUpdates": {"none"}})
		if err != nil {
			return err
		}
		if _, err := p.call(ctx, c, http.MethodDelete, u, nil, nil, 404, 410); err != nil {
			return err
		}
	}
	return nil
}

// currentVersion reads the series again and returns its version, the one the next pull computes.
func (p *Provider) currentVersion(ctx context.Context, c *connectors.Conn, calID, id string) (string, error) {
	master, err := p.getEvent(ctx, c, calID, id)
	if err != nil {
		return "", err
	}
	if master == nil {
		return "", errors.New("google: the event is gone after it was written")
	}
	sr, err := p.readSeries(ctx, c, calID, master)
	if err != nil {
		return "", err
	}
	return versionOf(master, sr.excs), nil
}
