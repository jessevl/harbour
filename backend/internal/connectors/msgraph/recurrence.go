// @file recurrence.go
// @description Graph's patternedRecurrence to an RRULE and back: daily, weekly, monthly and yearly patterns, absolute and relative, with an end date or a count. A rule Graph cannot express (hourly, several month days, week numbers) is refused on the way back.
// Used by: mapevent.go, mapevent_push.go.
package msgraph

import (
	"strconv"
	"strings"
	"time"
)

var (
	dowToICS   = map[string]string{"sunday": "SU", "monday": "MO", "tuesday": "TU", "wednesday": "WE", "thursday": "TH", "friday": "FR", "saturday": "SA"}
	dowFromICS = map[string]string{"SU": "sunday", "MO": "monday", "TU": "tuesday", "WE": "wednesday", "TH": "thursday", "FR": "friday", "SA": "saturday"}
	indexToICS = map[string]int{"first": 1, "second": 2, "third": 3, "fourth": 4, "last": -1}
	indexNames = map[int]string{1: "first", 2: "second", 3: "third", 4: "fourth", -1: "last"}
)

func intOf(v any) int {
	switch n := v.(type) {
	case float64:
		return int(n)
	case int:
		return n
	}
	return 0
}

func daysICS(v any) []string {
	var out []string
	for _, d := range asList(v) {
		if s, ok := dowToICS[strings.ToLower(str(d))]; ok {
			out = append(out, s)
		}
	}
	return out
}

// rruleOf turns Graph's recurrence into an RRULE value. allDay and loc decide how an end date is written.
func rruleOf(rec obj, allDay bool, loc *time.Location) string {
	pat, rng := sub(rec, "pattern"), sub(rec, "range")
	parts := []string{}
	add := func(k, v string) { parts = append(parts, k+"="+v) }
	interval := max(intOf(pat["interval"]), 1)
	days := daysICS(pat["daysOfWeek"])
	idx := indexToICS[strings.ToLower(str(pat["index"]))]
	if idx == 0 {
		idx = 1
	}
	switch str(pat["type"]) {
	case "daily":
		add("FREQ", "DAILY")
	case "weekly":
		add("FREQ", "WEEKLY")
	case "absoluteMonthly":
		add("FREQ", "MONTHLY")
	case "relativeMonthly":
		add("FREQ", "MONTHLY")
	case "absoluteYearly":
		add("FREQ", "YEARLY")
	case "relativeYearly":
		add("FREQ", "YEARLY")
	default:
		return ""
	}
	if interval > 1 {
		add("INTERVAL", strconv.Itoa(interval))
	}
	switch str(pat["type"]) {
	case "weekly":
		if len(days) > 0 {
			add("BYDAY", strings.Join(days, ","))
		}
		if w, ok := dowToICS[strings.ToLower(str(pat["firstDayOfWeek"]))]; ok {
			add("WKST", w)
		}
	case "absoluteMonthly":
		add("BYMONTHDAY", strconv.Itoa(intOf(pat["dayOfMonth"])))
	case "absoluteYearly":
		add("BYMONTH", strconv.Itoa(intOf(pat["month"])))
		add("BYMONTHDAY", strconv.Itoa(intOf(pat["dayOfMonth"])))
	case "relativeMonthly", "relativeYearly":
		if str(pat["type"]) == "relativeYearly" {
			add("BYMONTH", strconv.Itoa(intOf(pat["month"])))
		}
		if len(days) == 1 {
			add("BYDAY", strconv.Itoa(idx)+days[0])
		} else if len(days) > 1 {
			add("BYDAY", strings.Join(days, ","))
			add("BYSETPOS", strconv.Itoa(idx))
		}
	}
	switch str(rng["type"]) {
	case "numbered":
		add("COUNT", strconv.Itoa(intOf(rng["numberOfOccurrences"])))
	case "endDate":
		d, err := time.Parse("2006-01-02", str(rng["endDate"]))
		if err != nil {
			break
		}
		if allDay {
			add("UNTIL", d.Format("20060102"))
		} else {
			end := time.Date(d.Year(), d.Month(), d.Day(), 23, 59, 59, 0, loc)
			add("UNTIL", end.UTC().Format("20060102T150405Z"))
		}
	}
	return strings.Join(parts, ";")
}

// recurrenceOf turns an RRULE into Graph's recurrence for an event starting at start (in its own zone). ok is false for a
// rule Graph has no pattern for.
func recurrenceOf(rule string, start time.Time, tz string) (rec obj, ok bool) {
	kv := map[string]string{}
	for _, p := range strings.Split(rule, ";") {
		if k, v, found := strings.Cut(p, "="); found {
			kv[strings.ToUpper(k)] = v
		}
	}
	interval := 1
	if v := kv["INTERVAL"]; v != "" {
		n, err := strconv.Atoi(v)
		if err != nil || n < 1 {
			return nil, false
		}
		interval = n
	}
	for k := range kv {
		switch k {
		case "FREQ", "INTERVAL", "BYDAY", "BYMONTHDAY", "BYMONTH", "BYSETPOS", "WKST", "COUNT", "UNTIL":
		default:
			return nil, false
		}
	}
	pat := obj{"interval": interval}
	byday := []string{}
	if v := kv["BYDAY"]; v != "" {
		byday = strings.Split(v, ",")
	}
	// A day with a number in front ("2TU", "-1FR") is a relative day.
	rel, relIdx := []string{}, 0
	for _, d := range byday {
		n := 0
		name := d
		if len(d) > 2 {
			v, err := strconv.Atoi(d[:len(d)-2])
			if err != nil {
				return nil, false
			}
			n, name = v, d[len(d)-2:]
		}
		g, known := dowFromICS[name]
		if !known {
			return nil, false
		}
		if n != 0 {
			relIdx = n
		}
		rel = append(rel, g)
	}
	if v := kv["BYSETPOS"]; v != "" {
		n, err := strconv.Atoi(v)
		if err != nil {
			return nil, false
		}
		relIdx = n
	}
	month := int(start.Month())
	if v := kv["BYMONTH"]; v != "" {
		n, err := strconv.Atoi(v)
		if err != nil || strings.Contains(v, ",") {
			return nil, false
		}
		month = n
	}
	monthDay := start.Day()
	if v := kv["BYMONTHDAY"]; v != "" {
		n, err := strconv.Atoi(v)
		if err != nil || n < 1 {
			return nil, false
		}
		monthDay = n
	}
	switch kv["FREQ"] {
	case "DAILY":
		pat["type"] = "daily"
	case "WEEKLY":
		pat["type"] = "weekly"
		if len(rel) == 0 {
			rel = []string{strings.ToLower(start.Weekday().String())}
		}
		pat["daysOfWeek"] = anyList(rel)
		pat["firstDayOfWeek"] = "monday"
		if w, known := dowFromICS[kv["WKST"]]; known {
			pat["firstDayOfWeek"] = w
		}
	case "MONTHLY", "YEARLY":
		yearly := kv["FREQ"] == "YEARLY"
		if relIdx != 0 && len(rel) > 0 {
			name, known := indexNames[relIdx]
			if !known {
				return nil, false
			}
			pat["type"], pat["daysOfWeek"], pat["index"] = "relativeMonthly", anyList(rel), name
			if yearly {
				pat["type"], pat["month"] = "relativeYearly", month
			}
		} else if len(rel) > 0 {
			return nil, false
		} else {
			pat["type"], pat["dayOfMonth"] = "absoluteMonthly", monthDay
			if yearly {
				pat["type"], pat["month"] = "absoluteYearly", month
			}
		}
	default:
		return nil, false
	}
	rng := obj{"startDate": start.Format("2006-01-02"), "recurrenceTimeZone": tz, "type": "noEnd"}
	switch {
	case kv["COUNT"] != "":
		n, err := strconv.Atoi(kv["COUNT"])
		if err != nil || n < 1 {
			return nil, false
		}
		rng["type"], rng["numberOfOccurrences"] = "numbered", n
	case kv["UNTIL"] != "":
		u := kv["UNTIL"]
		var d time.Time
		var err error
		switch {
		case len(u) == 8:
			d, err = time.Parse("20060102", u)
		default:
			d, err = time.Parse("20060102T150405Z", strings.TrimSuffix(u, "Z")+"Z")
			if err == nil {
				d = d.In(start.Location())
			}
		}
		if err != nil {
			return nil, false
		}
		rng["type"], rng["endDate"] = "endDate", d.Format("2006-01-02")
	}
	return obj{"pattern": pat, "range": rng}, true
}
