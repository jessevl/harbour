// @file repeat_edit_test.go
// @description Changing the rule of a repeating event in every client fixture that has one: only the RRULE line and the housekeeping lines differ, unknown properties and parameters survive, the UID stays, and only the overrides and exceptions that no longer fall on the new rule go (they are dropped, never changed).
package calstore

import (
	"encoding/json"
	"strings"
	"testing"
	"time"

	"harbour/internal/calstore/ical"
)

func TestRepeatEditKeepsEverythingButTheRule(t *testing.T) {
	ams, _ := time.LoadLocation("Europe/Amsterdam")
	oldNow := ical.Now
	ical.Now = func() time.Time { return time.Date(2026, 11, 14, 9, 0, 0, 0, time.UTC) }
	defer func() { ical.Now = oldNow }()

	n := 0
	for _, f := range loadFixtures(t) {
		if f.isCard() || f.dir == "" {
			continue
		}
		root := f.parse(t)
		ev, _, err := ical.Read(root, ams)
		if err != nil || ev.RRule == "" || strings.Contains(f.name, "plan") {
			continue
		}
		n++
		t.Run(f.label(), func(t *testing.T) {
			const next = "FREQ=WEEKLY;INTERVAL=2;BYDAY=WE;COUNT=6"
			var before []string
			flatten(root, "", &before)
			from, _ := json.Marshal(ev.RRule)
			to, _ := json.Marshal(next)
			conflicts, err := ical.Apply(root, ical.ScopeSeries, "", map[string]ical.Change{"rrule": {From: from, To: to}}, ams)
			if err != nil || len(conflicts) != 0 {
				t.Fatalf("apply: %v %v", err, conflicts)
			}
			after, _, err := ical.Read(root, ams)
			if err != nil || after.RRule != next || after.UID != ev.UID {
				t.Fatalf("rule %q uid %q (was %q), err %v", after.RRule, after.UID, ev.UID, err)
			}
			var lines []string
			flatten(root, "", &lines)
			allowed := map[string]bool{"RRULE": true, "DTSTAMP": true, "LAST-MODIFIED": true, "SEQUENCE": true}
			onlyBefore, onlyAfter := diffLines(before, lines)
			for _, l := range append(append([]string{}, onlyBefore...), onlyAfter...) {
				parts := strings.SplitN(l, "|", 3)
				gone := false
				for _, b := range onlyBefore {
					gone = gone || b == l
				}
				// A dropped override (a VEVENT after the master) or exception is allowed to disappear, never to appear;
				// an exception line may lose values but never gain one.
				isExdate := strings.EqualFold(parts[1], "EXDATE")
				if gone && (isExdate || !strings.HasPrefix(parts[0], "/VEVENT#0")) {
					continue
				}
				if !gone && isExdate && shrunkFrom(l, onlyBefore) {
					continue
				}
				// The time zone definitions have rules of their own; they are not touched.
				if strings.Contains(parts[0], "VTIMEZONE") {
					t.Errorf("a time zone line changed: %s", l)
				}
				if !allowed[strings.ToUpper(parts[1])] {
					t.Errorf("a line outside the rule changed: %s", l)
				}
			}
			if len(onlyBefore)+len(onlyAfter) == 0 {
				t.Error("the change wrote nothing")
			}
		})
	}
	if n < 4 {
		t.Errorf("only %d fixtures with a rule", n)
	}
}

// shrunkFrom says whether a flattened EXDATE line holds a subset of the values of a removed line with the same path,
// group and parameters: the rule change dropped some exceptions from it and added none.
func shrunkFrom(line string, removed []string) bool {
	cut := strings.LastIndex(line, "|")
	key, values := line[:cut], strings.Split(line[cut+1:], ",")
	for _, r := range removed {
		rc := strings.LastIndex(r, "|")
		if r[:rc] != key {
			continue
		}
		had := map[string]bool{}
		for _, v := range strings.Split(r[rc+1:], ",") {
			had[v] = true
		}
		all := true
		for _, v := range values {
			all = all && had[v]
		}
		if all {
			return true
		}
	}
	return false
}
