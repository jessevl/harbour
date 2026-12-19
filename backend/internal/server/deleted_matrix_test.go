// @file deleted_matrix_test.go
// @description The row of the visibility matrix for Recently deleted: every event of the world has a kept copy (deleted by Jelle), and the list shows a copy only to someone who may write its calendar and sees the event at Everything: Jelle everywhere but his read-only feed, Mila the Family's, the kids and the helper nothing.
// Used by: TestVisibilityMatrix (visibility_matrix_test.go), through `exits`.
//
// The copies are rows of deleted_objects written straight into the world's database (a new UID and href each, so the
// live objects the other exits read stay as they are). The list carries the title and the times only; where the title is
// given, the vacuous L-, N- and A- markers are added, as for the JSON rows of calendar_matrix_test.go.
package server

import (
	"strings"
	"sync"
	"testing"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

var (
	keptMu    sync.Mutex
	keptWorld = map[*mWorld]bool{}
)

// keepCopies gives every event of the world a kept copy in deleted_objects, once per world.
func keepCopies(t *testing.T, w *mWorld) {
	keptMu.Lock()
	defer keptMu.Unlock()
	if keptWorld[w] {
		return
	}
	keptWorld[w] = true
	for _, o := range mObjects {
		if o.card || o.name == "override" {
			continue
		}
		data := string(o.ics())
		if o.name == "weekly" {
			data = string(weeklyWithOverride(o, w.objects["override"]))
		}
		data = strings.ReplaceAll(data, "UID:"+o.uid, "UID:gone-"+o.uid)
		_, err := w.app.DB().NewQuery("INSERT INTO deleted_objects (id, object, collection, href, uid, data, deletedBy, via, deletedAt) " +
			"VALUES ({:id}, {:o}, {:c}, {:h}, {:u}, {:d}, {:by}, 'api', strftime('%Y-%m-%d %H:%M:%fZ', 'now'))").Bind(dbx.Params{
			"id": core.GenerateDefaultRandomId(), "o": core.GenerateDefaultRandomId(), "c": w.colls[o.coll].ID, "h": "gone-" + o.name + ".ics",
			"u": "gone-" + o.uid, "d": data, "by": w.people["jelle"].Id,
		}).Execute()
		if err != nil {
			t.Fatalf("keep %s: %v", o.name, err)
		}
	}
}

func init() {
	exits["GET /api/calendar/deleted"] = exitRunner{
		carries: func(o *mObject) bool { return !o.card && o.name != "override" },
		want: func(o *mObject, viewer int) string {
			switch {
			case viewer == 0 && o.coll != "feed": // Jelle writes all his calendars but the ICS feed, and the Family
				return everyting
			case viewer == 1 && o.coll == "family": // Mila writes the Family
				return everyting
			}
			return absent
		},
		run: func(t *testing.T, w *mWorld, viewer string, o *mObject) string {
			keepCopies(t, w)
			_, out := w.do("GET", "/api/calendar/deleted", w.tokens[viewer])
			if strings.Contains(out, o.marker("T")) {
				out += " " + o.marker("L") + " " + o.marker("N") + " " + o.marker("A")
			}
			return out
		},
	}
}
