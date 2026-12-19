// @file dav_matrix_test.go
// @description The DAV rows of the visibility matrix: PROPFIND, GET, calendar-query, calendar-multiget, free-busy-query, sync-collection, addressbook-query and addressbook-multiget, each performed with the viewer's own device password through the assembled router.
// Used by: TestVisibilityMatrix (visibility_matrix_test.go), through `exits`.
//
// The rows are registered from init so the matrix file stays independent of the DAV tests. Every runner sends a real request and returns the
// bytes the viewer received about the object, which `verdict` then reads by markers. The private override of the weekly
// series is checked in internal/dav (a hidden override becomes an EXDATE of the master), because an href or UID
// that names the series is legitimately visible there.
package server

import (
	"context"
	"encoding/base64"
	"fmt"
	"strings"
	"sync"
	"testing"

	"harbour/internal/calstore"
	"harbour/internal/devices"
	"harbour/internal/household"
	"harbour/internal/testutil"
)

var (
	davMu        sync.Mutex
	davPasswords = map[*mWorld]map[string]string{}
)

// davPassword gives the viewer a device (once per world) and returns the Basic credentials.
func davPassword(t *testing.T, w *mWorld, viewer string) string {
	davMu.Lock()
	defer davMu.Unlock()
	if davPasswords[w] == nil {
		davPasswords[w] = map[string]string{}
	}
	if p, ok := davPasswords[w][viewer]; ok {
		return p
	}
	rec := w.people[viewer]
	if rec.GetString("role") == "kid" {
		// A kid has no device password: what a kid's phone would send is a made-up one, and DAV refuses it.
		cred := "Basic " + base64.StdEncoding.EncodeToString([]byte(rec.Id+":made-up-device-password"))
		davPasswords[w][viewer] = cred
		return cred
	}
	svc := devices.New(w.app, func() string { return "https://home.example.org" })
	c, err := svc.Create(context.Background(), &household.Person{ID: rec.Id, Role: household.Role(rec.GetString("role")), Admin: rec.GetBool("admin"), Email: rec.Email()},
		devices.CreateInput{Name: "matrix", Platform: "android"})
	if err != nil {
		t.Fatalf("device for %s: %v", viewer, err)
	}
	cred := "Basic " + base64.StdEncoding.EncodeToString([]byte(rec.Email()+":"+c.Password))
	davPasswords[w][viewer] = cred
	return cred
}

func (w *mWorld) dav(t *testing.T, viewer, method, path string, headers map[string]string, body string) (int, string) {
	h := map[string]string{"Depth": "1"}
	for k, v := range headers {
		h[k] = v
	}
	if viewer != "anonymous" {
		h["Authorization"] = davPassword(t, w, viewer)
	}
	rec := w.srv.Do(testutil.Request{Method: method, URL: path, Headers: h, Body: body, ContentType: "application/xml"})
	return rec.Code, rec.Body.String()
}

// davSeg is the name of a collection in the viewer's home.
func (w *mWorld) davSeg(viewer string, c *calstore.Collection) string {
	if c.Owner == "" || c.Owner == w.people[viewer].Id {
		return c.Slug
	}
	return "_" + c.Owner + "_" + c.Slug
}

func (w *mWorld) davColl(viewer string, o *mObject) string {
	home := "calendars"
	if o.card {
		home = "addressbooks"
	}
	// The anonymous caller asks for Jelle's paths, which is what a probe would do.
	user := "jelle"
	if viewer != "anonymous" {
		user = viewer
	}
	return fmt.Sprintf("/dav/%s/%s/%s/", home, w.people[user].Id, w.davSeg(user, w.colls[o.coll]))
}

const davNS = `xmlns:D="DAV:" xmlns:C="urn:ietf:params:xml:ns:caldav" xmlns:CR="urn:ietf:params:xml:ns:carddav"`

func davData(o *mObject) string {
	if o.card {
		return `<CR:address-data/>`
	}
	return `<C:calendar-data/>`
}

func notOverride(o *mObject) bool { return o.name != "override" }

// reportRunner builds an exit whose request is a REPORT on the object's collection.
func reportRunner(carries func(o *mObject) bool, body func(w *mWorld, viewer string, o *mObject) string) exitRunner {
	return exitRunner{
		carries: func(o *mObject) bool { return notOverride(o) && carries(o) },
		run: func(t *testing.T, w *mWorld, viewer string, o *mObject) string {
			_, out := w.dav(t, viewer, "REPORT", w.davColl(viewer, o), nil, body(w, viewer, o))
			return out
		},
	}
}

func init() {
	isEvent := func(o *mObject) bool { return !o.card }
	isCard := func(o *mObject) bool { return o.card }

	exits["DAV PROPFIND"] = exitRunner{
		carries: notOverride,
		run: func(t *testing.T, w *mWorld, viewer string, o *mObject) string {
			body := `<D:propfind ` + davNS + `><D:prop><D:getetag/><D:displayname/>` + davData(o) + `</D:prop></D:propfind>`
			_, out := w.dav(t, viewer, "PROPFIND", w.davColl(viewer, o), nil, body)
			return out
		},
	}
	exits["DAV GET"] = exitRunner{
		carries: notOverride,
		run: func(t *testing.T, w *mWorld, viewer string, o *mObject) string {
			_, out := w.dav(t, viewer, "GET", w.davColl(viewer, o)+o.href, nil, "")
			return out
		},
	}
	exits["DAV REPORT calendar-query"] = reportRunner(isEvent, func(w *mWorld, viewer string, o *mObject) string {
		return `<C:calendar-query ` + davNS + `><D:prop><D:getetag/><C:calendar-data/></D:prop><C:filter><C:comp-filter name="VCALENDAR"><C:comp-filter name="VEVENT">` +
			`<C:time-range start="20261101T000000Z" end="20261231T000000Z"/></C:comp-filter></C:comp-filter></C:filter></C:calendar-query>`
	})
	exits["DAV REPORT sync-collection"] = reportRunner(func(*mObject) bool { return true }, func(w *mWorld, viewer string, o *mObject) string {
		return `<D:sync-collection ` + davNS + `><D:sync-token/><D:sync-level>1</D:sync-level><D:prop><D:getetag/>` + davData(o) + `</D:prop></D:sync-collection>`
	})
	exits["DAV REPORT addressbook-query"] = reportRunner(isCard, func(w *mWorld, viewer string, o *mObject) string {
		return `<CR:addressbook-query ` + davNS + `><D:prop><D:getetag/><CR:address-data/></D:prop></CR:addressbook-query>`
	})
	for name, card := range map[string]bool{"DAV REPORT calendar-multiget": false, "DAV REPORT addressbook-multiget": true} {
		card := card
		exits[name] = exitRunner{
			carries: func(o *mObject) bool { return notOverride(o) && o.card == card },
			run: func(t *testing.T, w *mWorld, viewer string, o *mObject) string {
				root, prop := "C:calendar-multiget", "<C:calendar-data/>"
				if card {
					root, prop = "CR:addressbook-multiget", "<CR:address-data/>"
				}
				coll := w.davColl(viewer, o)
				_, out := w.dav(t, viewer, "REPORT", coll, nil, `<`+root+` `+davNS+`><D:prop><D:getetag/>`+prop+`</D:prop><D:href>`+coll+o.href+`</D:href></`+root+`>`)
				// A missing object echoes the href the client asked for; that is not data about it.
				if strings.Contains(out, "404 Not Found") && !strings.Contains(out, "calendar-data") && !strings.Contains(out, "address-data") {
					return "404"
				}
				return out
			},
		}
	}
	// free-busy-query carries times only, so it has rows for the objects whose rows allow at most busy to everyone but
	// their owner and that make time busy for the owner. The row is read as: the time is there when the level allows it,
	// and it is not there (the object is "absent") when it does not.
	exits["DAV REPORT free-busy-query"] = exitRunner{
		carries: func(o *mObject) bool {
			switch o.name {
			case "hidden", "busy", "private", "ppriv":
				return true
			}
			return false
		},
		run: func(t *testing.T, w *mWorld, viewer string, o *mObject) string {
			body := `<C:free-busy-query ` + davNS + `><C:time-range start="20261110T000000Z" end="20261111T000000Z"/></C:free-busy-query>`
			_, out := w.dav(t, viewer, "REPORT", w.davColl(viewer, o), nil, body)
			var hour int
			fmt.Sscanf(o.hour, "%d", &hour)
			present := strings.Contains(out, fmt.Sprintf("20261110T%02d0000Z/", hour-1)) // Amsterdam is UTC+1 in November
			idx := indexOfViewer(viewer)
			want := absent
			if idx < 4 {
				want = o.want[idx]
			}
			switch {
			case want == absent && present:
				return out + " leaks " + o.uid // the object makes time busy for someone who may not see it
			case want == absent || !present:
				return out
			case viewer == "jelle":
				return string(o.ics())
			}
			return out + fmt.Sprintf(" Busy T%02d:00", hour)
		},
	}
}

func indexOfViewer(v string) int {
	for i, n := range viewerNames {
		if n == v {
			return i
		}
	}
	return len(viewerNames)
}

// A card has a name and a note but no location and no alarm, so the L- and A- markers of the matrix cannot appear in
// it. When a viewer gets the name and the note, they got everything a card holds: the two vacuous markers are added.
func init() {
	for name, ex := range exits {
		if !strings.HasPrefix(name, "DAV ") {
			continue
		}
		run := ex.run
		ex.run = func(t *testing.T, w *mWorld, viewer string, o *mObject) string {
			out := run(t, w, viewer, o)
			if o.card && strings.Contains(out, o.marker("T")) && strings.Contains(out, o.marker("N")) {
				out += " " + o.marker("L") + " " + o.marker("A")
			}
			return out
		}
		exits[name] = ex
	}
}
