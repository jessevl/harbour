// @file microsoft_data.go
// @description The fake Microsoft's store: Mila's Outlook.com account with 412 events (singles, a weekly series with one moved and one cancelled occurrence, an all-day event, a Teams meeting) and 312 contacts, the version counter behind the delta tokens, and the rendering of an event as Graph writes it.
// Used by: microsoft.go, microsoft_events.go, microsoft_contacts.go.
//
// Everything is deterministic and dated around 9 November 2026 (the seed week), so a test or the e2e suite sees
// the same account every run.
package fakes

import (
	"fmt"
	"sort"
	"strings"
	"time"
)

type msEvent struct {
	ID, ICalUID, Calendar string
	Subject, Location     string
	BodyType, Body        string
	Start, End            time.Time // UTC
	AllDay                bool
	TZ                    string // the zone name as the event was written ("W. Europe Standard Time", "Europe/Amsterdam", "UTC")
	ShowAs, Sensitivity   string
	Reminder              bool
	Mins                  int
	Categories            []string
	Attendees             []any
	Recurrence            map[string]any
	Type                  string // singleInstance, seriesMaster or exception
	Series                string // the master of an exception
	OrigStart             time.Time
	CancelledDates        []string // yyyy-mm-dd, on a master
	Extra                 map[string]any
	Etag                  string
	Ver                   int
}

type msContact struct {
	ID     string
	Fields map[string]any
	Etag   string
	Ver    int
}

type msTomb struct {
	ID, Kind, Calendar string
	Ver                int
}

type msData struct {
	ver, floor, counter int
	events              map[string]*msEvent
	contacts            map[string]*msContact
	tombs               []msTomb
}

// anchor is the Monday of the seed's week.
var anchor = time.Date(2026, 11, 9, 0, 0, 0, 0, time.UTC)

// MSAnchor is the Monday of the seed's week, the day the fake's events are laid out from. A test that pulls them sets
// its connection's clock near it, so the pull window (a year back) keeps holding them whatever the date.
func MSAnchor() time.Time { return anchor }

var windowsToIANA = map[string]string{"W. Europe Standard Time": "Europe/Berlin", "Romance Standard Time": "Europe/Paris", "GMT Standard Time": "Europe/London",
	"Eastern Standard Time": "America/New_York", "Pacific Standard Time": "America/Los_Angeles", "UTC": "UTC"}

// msLocation resolves the zone name of a Graph dateTimeTimeZone.
func msLocation(name string) *time.Location {
	if name == "" || name == "UTC" {
		return time.UTC
	}
	if iana, ok := windowsToIANA[name]; ok {
		name = iana
	}
	if l, err := time.LoadLocation(name); err == nil {
		return l
	}
	return time.UTC
}

// parseGraphTime reads "2026-11-17T09:00:00.0000000" in the zone.
func parseGraphTime(s, tz string) (time.Time, bool) {
	s = strings.TrimSuffix(s, "Z")
	if i := strings.IndexByte(s, '.'); i >= 0 {
		s = s[:i]
	}
	t, err := time.ParseInLocation("2006-01-02T15:04:05", s, msLocation(tz))
	if err != nil {
		return time.Time{}, false
	}
	return t.UTC(), true
}

func graphTime(t time.Time) map[string]any {
	return map[string]any{"dateTime": t.UTC().Format("2006-01-02T15:04:05") + ".0000000", "timeZone": "UTC"}
}

func newMSData() *msData {
	d := &msData{events: map[string]*msEvent{}, contacts: map[string]*msContact{}}
	d.fixtures()
	return d
}

func (d *msData) tick() int { d.ver++; return d.ver }

func (d *msData) newEtag() string {
	d.counter++
	return fmt.Sprintf(`W/"fakeetag%06d"`, d.counter)
}

// put stores an event, giving it a new version and etag.
func (d *msData) put(e *msEvent) {
	e.Ver, e.Etag = d.tick(), d.newEtag()
	d.events[e.ID] = e
}

func (d *msData) fixtures() {
	local := func(y int, mo time.Month, day, h, mi int) time.Time {
		return time.Date(y, mo, day, h, mi, 0, 0, msLocation("W. Europe Standard Time")).UTC()
	}
	mk := func(id, subject string, start time.Time, mins int) *msEvent {
		return &msEvent{ID: id, ICalUID: "fakems-" + id + "@outlook.com", Calendar: "cal-default", Subject: subject,
			BodyType: "text", Start: start, End: start.Add(time.Duration(mins) * time.Minute), TZ: "W. Europe Standard Time", ShowAs: "busy", Sensitivity: "normal",
			Reminder: true, Mins: 15, Type: "singleInstance", Extra: map[string]any{}}
	}
	// The weekly series: Tuesdays at 09:00, Mila's stand-up; the 17th moved to 10:30, the 24th cancelled.
	series := mk("ev-series", "Team stand-up", local(2026, 11, 10, 9, 0), 15)
	series.Type = "seriesMaster"
	series.Recurrence = map[string]any{
		"pattern": map[string]any{"type": "weekly", "interval": 1, "daysOfWeek": []any{"tuesday"}, "firstDayOfWeek": "monday"},
		"range":   map[string]any{"type": "noEnd", "startDate": "2026-11-10", "recurrenceTimeZone": "W. Europe Standard Time"},
	}
	series.CancelledDates = []string{"2026-11-24"}
	d.put(series)
	moved := mk("ev-series.exc.2026-11-17", "Team stand-up (moved)", local(2026, 11, 17, 10, 30), 15)
	moved.ICalUID, moved.Type, moved.Series, moved.OrigStart = series.ICalUID, "exception", series.ID, local(2026, 11, 17, 9, 0)
	d.put(moved)

	allDay := mk("ev-allday", "Study day", time.Date(2026, 11, 12, 0, 0, 0, 0, time.UTC), 0)
	allDay.AllDay, allDay.TZ, allDay.End, allDay.ShowAs = true, "UTC", time.Date(2026, 11, 13, 0, 0, 0, 0, time.UTC), "free"
	d.put(allDay)

	teams := mk("ev-teams", "Planning with Joris", local(2026, 11, 11, 14, 0), 45)
	teams.Location = "Microsoft Teams Meeting"
	teams.Extra["onlineMeeting"] = map[string]any{"joinUrl": "https://teams.microsoft.com/l/meetup-join/fake"}
	teams.Extra["importance"] = "high"
	teams.BodyType, teams.Body = "html", `<html><body><p>Agenda:</p><p>Budget &amp; hiring</p></body></html>`
	d.put(teams)

	for i, name := range []string{"Dentist Nina", "Parents evening", "Swimming Tim", "Lunch with Anna"} {
		d.put(mk(fmt.Sprintf("ev-week-%d", i+1), name, local(2026, 11, 9+i, 15+i%2, 0), 60))
	}
	// The rest: generated singles from 100 days before to about 100 days after the anchor, two a day, so the window and the paging have something to do.
	for i := 0; len(d.events) < 412; i++ {
		day := anchor.AddDate(0, 0, -100+i/2)
		d.put(mk(fmt.Sprintf("ev-gen-%04d", i), fmt.Sprintf("Appointment %d", i+1), time.Date(day.Year(), day.Month(), day.Day(), 8+(i%2)*6, 30, 0, 0, time.UTC), 30))
	}
	for i := 0; i < 312; i++ {
		d.putContact(genContact(i))
	}
}

var givenNames = []string{"Anna", "Pieter", "Sophie", "Daan", "Emma", "Lucas", "Julia", "Tim", "Fleur", "Bram", "Linde", "Joris"}
var surnames = []string{"Bakker", "de Vries", "Jansen", "van Dijk", "Visser", "Smit", "Meijer", "de Boer", "Mulder", "de Groot", "Bos", "Vos"}

func genContact(i int) *msContact {
	given, sur := givenNames[i%len(givenNames)], surnames[(i/len(givenNames)+i)%len(surnames)]
	// The first four are Nina's classmates' parents.
	switch i {
	case 0:
		given, sur = "Anna", "Bakker"
	case 1:
		given, sur = "Pieter", "Bakker"
	case 2:
		given, sur = "Sophie", "de Vries"
	case 3:
		given, sur = "Daan", "de Vries"
	}
	f := map[string]any{
		"displayName": given + " " + sur, "givenName": given, "surname": sur,
		"emailAddresses": []any{map[string]any{"name": given + " " + sur, "address": strings.ToLower(strings.ReplaceAll(given+"."+sur, " ", "")) + fmt.Sprintf("%d@example.com", i)}},
		"mobilePhone":    fmt.Sprintf("+316%08d", 10000000+i),
		"businessPhones": []any{}, "homePhones": []any{},
	}
	if i%5 == 0 {
		f["homeAddress"] = map[string]any{"street": fmt.Sprintf("Kerkstraat %d", i+1), "city": "Utrecht", "postalCode": "3511 AB", "countryOrRegion": "Netherlands"}
		f["birthday"] = fmt.Sprintf("19%02d-%02d-%02dT00:00:00Z", 70+i%30, 1+i%12, 1+i%28)
	}
	if i%7 == 0 {
		f["companyName"], f["jobTitle"], f["nickName"] = "Acme", "Engineer", given[:1]
	}
	return &msContact{ID: fmt.Sprintf("ct-%04d", i), Fields: f}
}

func (d *msData) putContact(c *msContact) {
	c.Ver, c.Etag = d.tick(), d.newEtag()
	d.contacts[c.ID] = c
}

// ExpireDeltas makes every delta token handed out so far answer 410 syncStateNotFound.
func (m *Microsoft) ExpireDeltas() {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.data.floor = m.data.tick()
}

// RenameEvent changes the subject of an event at Outlook (a remote edit); it reports whether the event exists.
func (m *Microsoft) RenameEvent(id, subject string) bool {
	m.mu.Lock()
	defer m.mu.Unlock()
	e := m.data.events[id]
	if e == nil {
		return false
	}
	e.Subject = subject
	m.data.put(e)
	return true
}

// DeleteEvent removes an event at Outlook (a remote delete).
func (m *Microsoft) DeleteEvent(id string) bool {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.data.removeEvent(id)
}

// ChangeSomething edits the first single event at Outlook: the control behind "change".
func (m *Microsoft) ChangeSomething() {
	m.mu.Lock()
	ids := m.data.sortedIDs()
	m.mu.Unlock()
	for _, id := range ids {
		m.mu.Lock()
		e := m.data.events[id]
		single := e.Type == "singleInstance"
		m.mu.Unlock()
		if single {
			m.RenameEvent(id, "Changed at Outlook")
			return
		}
	}
}

// RenameContact changes a contact's display name at Outlook.
func (m *Microsoft) RenameContact(id, name string) bool {
	m.mu.Lock()
	defer m.mu.Unlock()
	c := m.data.contacts[id]
	if c == nil {
		return false
	}
	c.Fields["displayName"] = name
	m.data.putContact(c)
	return true
}

// EventJSON returns an event as Graph shows it, or nil.
func (m *Microsoft) EventJSON(id string) map[string]any {
	m.mu.Lock()
	defer m.mu.Unlock()
	if e := m.data.events[id]; e != nil {
		return e.render(m.data)
	}
	return nil
}

// Counts returns how many events and contacts the account holds.
func (m *Microsoft) Counts() (events, contacts int) {
	m.mu.Lock()
	defer m.mu.Unlock()
	return len(m.data.events), len(m.data.contacts)
}

func (d *msData) sortedIDs() []string {
	ids := make([]string, 0, len(d.events))
	for id := range d.events {
		ids = append(ids, id)
	}
	sort.Strings(ids)
	return ids
}

// removeEvent deletes an event and leaves a tombstone. Removing an exception cancels its occurrence.
func (d *msData) removeEvent(id string) bool {
	e := d.events[id]
	if e == nil {
		return false
	}
	delete(d.events, id)
	d.tombs = append(d.tombs, msTomb{ID: id, Kind: "event", Calendar: e.Calendar, Ver: d.tick()})
	switch e.Type {
	case "exception":
		if m := d.events[e.Series]; m != nil {
			m.CancelledDates = append(m.CancelledDates, e.OrigStart.In(msLocation(m.TZ)).Format("2006-01-02"))
			d.put(m)
		}
	case "seriesMaster":
		for _, x := range d.events {
			if x.Series == id {
				delete(d.events, x.ID)
			}
		}
	}
	return true
}

// render is an event as Graph writes it (UTC times, as the provider asks with Prefer: outlook.timezone="UTC").
func (e *msEvent) render(d *msData) map[string]any {
	typ := e.Type
	out := map[string]any{
		"@odata.etag": e.Etag, "id": e.ID, "iCalUId": e.ICalUID, "subject": e.Subject, "type": typ,
		"body":  map[string]any{"contentType": e.BodyType, "content": e.Body},
		"start": graphTime(e.Start), "end": graphTime(e.End), "isAllDay": e.AllDay,
		"originalStartTimeZone": e.TZ, "originalEndTimeZone": e.TZ,
		"location": map[string]any{"displayName": e.Location}, "showAs": e.ShowAs, "sensitivity": e.Sensitivity, "isCancelled": false,
		"isReminderOn": e.Reminder, "reminderMinutesBeforeStart": e.Mins, "categories": append([]string{}, e.Categories...),
		"organizer": map[string]any{"emailAddress": map[string]any{"name": "Mila", "address": MSAddress}}, "attendees": append([]any{}, e.Attendees...),
		"seriesMasterId": nil, "lastModifiedDateTime": "2026-11-02T08:00:00Z", "importance": "normal",
	}
	for k, v := range e.Extra {
		out[k] = v
	}
	if typ == "seriesMaster" {
		out["recurrence"] = e.Recurrence
		cancelled := []string{}
		for _, c := range e.CancelledDates {
			cancelled = append(cancelled, "OID."+e.ID+"."+c)
		}
		out["cancelledOccurrences"] = cancelled
	}
	if typ == "exception" || typ == "occurrence" {
		out["seriesMasterId"] = e.Series
		out["originalStart"] = e.OrigStart.UTC().Format("2006-01-02T15:04:05Z")
	}
	return out
}
