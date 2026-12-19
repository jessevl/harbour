// @file fuzz_test.go
// @description Fuzzes Expand and Span: no panic on any parsed object, and a bounded run time (the candidate cap).
// Used by: go test -fuzz FuzzExpand (30 s in CI).
package recur

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
	"time"

	"harbour/internal/contentline"
)

func FuzzExpand(f *testing.F) {
	if raw, err := os.ReadFile(filepath.Join("..", "..", "..", "shared", "recur-vectors.json")); err == nil {
		var file struct {
			Cases []vectorCase `json:"cases"`
		}
		if json.Unmarshal(raw, &file) == nil {
			for _, c := range file.Cases {
				f.Add([]byte(c.ICS))
			}
		}
	}
	for _, rule := range []string{
		"FREQ=SECONDLY", "FREQ=MINUTELY;INTERVAL=2147483647", "FREQ=YEARLY;BYMONTH=2;BYMONTHDAY=31", "FREQ=MONTHLY;BYSETPOS=-1;BYDAY=MO,TU,WE,TH,FR",
		"FREQ=WEEKLY;UNTIL=99991231T235959Z", "FREQ=DAILY;COUNT=2147483647", "FREQ=YEARLY;BYWEEKNO=53;BYDAY=MO", "FREQ=HOURLY;BYHOUR=3;BYMINUTE=61",
	} {
		f.Add([]byte("BEGIN:VCALENDAR\r\nBEGIN:VEVENT\r\nUID:f\r\nDTSTART;TZID=Europe/Amsterdam:20260328T023000\r\nDURATION:PT1H\r\nRRULE:" + rule + "\r\nEND:VEVENT\r\nEND:VCALENDAR\r\n"))
	}
	ams, err := time.LoadLocation("Europe/Amsterdam")
	if err != nil {
		f.Fatal(err)
	}
	f.Fuzz(func(t *testing.T, data []byte) {
		root, err := contentline.Parse(data)
		if err != nil {
			return
		}
		began := time.Now()
		opt := Options{From: time.Date(2026, 1, 1, 0, 0, 0, 0, ams), To: time.Date(2027, 1, 1, 0, 0, 0, 0, ams), Display: ams, MaxInstances: 500,
			ClosedDay: func(d Date) bool { return d.Day%7 == 0 }}
		got, err := Expand(root, opt)
		if err == nil {
			for _, in := range got {
				if in.End.Before(in.Start) && !in.Override {
					t.Fatalf("end before start: %v", in)
				}
			}
		}
		_, _, _, _ = Span(root, ams)
		if d := time.Since(began); d > 10*time.Second {
			t.Fatalf("took %v: the candidate cap did not hold", d)
		}
	})
}
