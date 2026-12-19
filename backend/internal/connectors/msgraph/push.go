// @file push.go
// @description Pushing to Graph: creating, updating (If-Match with the master's ETag, 412 left for the next pull) and deleting events and contacts, with a series' exceptions and cancelled occurrences reconciled through its instances.
// Used by: the framework (Provider.Push).
//
// A series is only sent what changed: Graph drops a series' exceptions when its start or recurrence is written, so an edit
// of the title leaves both out. The version Push returns is read back the same way Pull computes it, so the next pull sees its
// own write as already synced.
package msgraph

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"strings"
	"time"

	"harbour/internal/connectors"
)

// errNoPattern: a recurrence Graph has no pattern for (hourly, several month days, week numbers).
var errNoPattern = errors.New("msgraph: a recurrence Graph cannot express")

const utcPrefer = `outlook.timezone="UTC"`

// Push implements connectors.Provider.
func (p *Provider) Push(ctx context.Context, c *connectors.Conn, r connectors.Remote, op connectors.PushOp) (string, string, error) {
	if r.Kind == "addressbook" {
		return p.pushContact(ctx, c, op)
	}
	return p.pushEvent(ctx, c, r, op)
}

func (p *Provider) pushEvent(ctx context.Context, c *connectors.Conn, r connectors.Remote, op connectors.PushOp) (string, string, error) {
	if op.Kind == "delete" {
		_, err := p.call(ctx, c, http.MethodDelete, "/me/events/"+url.PathEscape(op.RemoteID), map[string]string{"If-Match": masterEtag(op.IfVersion)}, nil, http.StatusNotFound)
		return op.RemoteID, "", err
	}
	pe, err := icsToGraph(op.Data)
	if errors.Is(err, errNoPattern) {
		if op.Kind == "update" { // keep what Outlook has; the edit stays in Harbour (a recurrence Graph cannot express)
			return op.RemoteID, op.IfVersion, nil
		}
		if pe, err = icsToGraphSingle(op.Data); err != nil {
			return "", "", connectors.Unmappable(err)
		}
	}
	if err != nil {
		return "", "", connectors.Unmappable(fmt.Errorf("map event for Microsoft: %w", err))
	}
	hdr := map[string]string{"Prefer": utcPrefer}
	var id string
	var remote obj
	switch op.Kind {
	case "create":
		rep, err := p.call(ctx, c, http.MethodPost, "/me/calendars/"+url.PathEscape(r.ID)+"/events", hdr, pe.Master)
		if err != nil {
			return "", "", err
		}
		if err := json.Unmarshal(rep.Body, &remote); err != nil {
			return "", "", fmt.Errorf("microsoft graph sent something that is not JSON")
		}
		id = str(remote["id"])
	default:
		id = op.RemoteID
		var current obj
		if err := p.getJSON(ctx, c, "/me/events/"+url.PathEscape(id), hdr, &current); err != nil {
			if errors.Is(err, errNotFound) { // deleted at Outlook meanwhile: the next pull brings the deletion
				return "", "", connectors.ErrPreconditionRemote
			}
			return "", "", err
		}
		trimUnchanged(pe.Master, current)
		hdr["If-Match"] = masterEtag(op.IfVersion)
		rep, err := p.call(ctx, c, http.MethodPatch, "/me/events/"+url.PathEscape(id), hdr, pe.Master)
		if err != nil {
			return "", "", err
		}
		if err := json.Unmarshal(rep.Body, &remote); err != nil {
			return "", "", fmt.Errorf("microsoft graph sent something that is not JSON")
		}
	}
	if id == "" {
		return "", "", fmt.Errorf("microsoft graph did not give the new event an id")
	}
	if !pe.Series {
		return id, str(remote["@odata.etag"]), nil
	}
	if len(pe.Overrides) > 0 || len(pe.Exdates) > 0 {
		if err := p.reconcile(ctx, c, id, pe); err != nil {
			return "", "", err
		}
	}
	from, to := p.window(c)
	master, excs, err := p.readSeries(ctx, c, id, [2]string{from, to})
	if err != nil {
		return "", "", err
	}
	return id, versionOf(master, excs), nil
}

// icsToGraphSingle maps an event whose recurrence Graph cannot express as a single event (its first occurrence).
func icsToGraphSingle(data []byte) (*pushEvent, error) {
	text := strings.Join(filterLines(string(data), "RRULE", "EXDATE"), "\r\n") + "\r\n"
	return icsToGraph([]byte(text))
}

func filterLines(s string, drop ...string) []string {
	var out []string
	for _, l := range strings.Split(strings.ReplaceAll(s, "\r\n", "\n"), "\n") {
		skip := false
		for _, d := range drop {
			if strings.HasPrefix(strings.ToUpper(l), d+":") || strings.HasPrefix(strings.ToUpper(l), d+";") {
				skip = true
			}
		}
		if !skip && l != "" {
			out = append(out, l)
		}
	}
	return out
}

// shapeOf reduces a recurrence to what decides whether it changed (the start date and zone follow the event's start).
func shapeOf(rec obj) string {
	pat, rng := sub(rec, "pattern"), sub(rec, "range")
	keep := obj{}
	for _, k := range []string{"type", "interval", "daysOfWeek", "dayOfMonth", "month", "index", "firstDayOfWeek"} {
		if v, ok := pat[k]; ok {
			keep["p."+k] = v
		}
	}
	for _, k := range []string{"type", "endDate", "numberOfOccurrences"} {
		if v, ok := rng[k]; ok {
			keep["r."+k] = v
		}
	}
	raw, _ := json.Marshal(keep)
	return string(raw)
}

// trimUnchanged removes from a series' payload what would reset its exceptions at Graph and did not change.
func trimUnchanged(payload, current obj) {
	if str(current["type"]) != "seriesMaster" {
		return
	}
	if payload["recurrence"] != nil && shapeOf(sub(payload, "recurrence")) == shapeOf(sub(current, "recurrence")) {
		delete(payload, "recurrence")
	}
	ps, ok1 := graphTime(sub(payload, "start"))
	cs, ok2 := graphTime(sub(current, "start"))
	pe, ok3 := graphTime(sub(payload, "end"))
	ce, ok4 := graphTime(sub(current, "end"))
	if ok1 && ok2 && ok3 && ok4 && ps.Equal(cs) && pe.Equal(ce) && isTrue(payload, "isAllDay") == isTrue(current, "isAllDay") {
		delete(payload, "start")
		delete(payload, "end")
	}
}

// reconcile writes a series' overrides and cancelled occurrences to the instances they belong to.
func (p *Provider) reconcile(ctx context.Context, c *connectors.Conn, id string, pe *pushEvent) error {
	from, to := p.window(c)
	all, err := p.instancesOf(ctx, c, id, [2]string{from, to})
	if err != nil {
		return err
	}
	byStart := map[time.Time]obj{}
	for _, x := range all {
		if t, ok := originalStart(x); ok && !isTrue(x, "isCancelled") {
			byStart[t.UTC()] = x
		}
	}
	hdr := map[string]string{"Prefer": utcPrefer}
	for _, o := range pe.Overrides {
		if inst, ok := byStart[o.RID.UTC()]; ok {
			if _, err := p.call(ctx, c, http.MethodPatch, "/me/events/"+url.PathEscape(str(inst["id"])), hdr, o.Payload); err != nil {
				return err
			}
		}
	}
	for _, t := range pe.Exdates {
		if inst, ok := byStart[t.UTC()]; ok {
			if _, err := p.call(ctx, c, http.MethodDelete, "/me/events/"+url.PathEscape(str(inst["id"])), nil, nil, http.StatusNotFound); err != nil {
				return err
			}
		}
	}
	return nil
}

func (p *Provider) pushContact(ctx context.Context, c *connectors.Conn, op connectors.PushOp) (string, string, error) {
	if op.Kind == "delete" {
		_, err := p.call(ctx, c, http.MethodDelete, "/me/contacts/"+url.PathEscape(op.RemoteID), map[string]string{"If-Match": op.IfVersion}, nil, http.StatusNotFound)
		return op.RemoteID, "", err
	}
	payload, err := vcardToGraph(op.Data)
	if err != nil {
		return "", "", connectors.Unmappable(fmt.Errorf("map contact for Microsoft: %w", err))
	}
	var rep *graphReply
	id := op.RemoteID
	if op.Kind == "create" {
		rep, err = p.call(ctx, c, http.MethodPost, "/me/contacts", nil, payload)
	} else {
		rep, err = p.call(ctx, c, http.MethodPatch, "/me/contacts/"+url.PathEscape(id), map[string]string{"If-Match": op.IfVersion}, payload)
	}
	if err != nil {
		return "", "", err
	}
	var out obj
	if err := json.Unmarshal(rep.Body, &out); err != nil {
		return "", "", fmt.Errorf("microsoft graph sent something that is not JSON")
	}
	if op.Kind == "create" {
		id = str(out["id"])
	}
	return id, str(out["@odata.etag"]), nil
}
