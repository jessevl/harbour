// @file findings_ctx.go
// @description Turns the household into extract's input: the people (with school groups and addresses), the Family book's places and senders (organisations, homes, the children a card is known through) and the events the reader's calendars hold around a thread, and an indexed message into extract.Message.
// Used by: findings.go, rollup.go.
//
// The Family book has no place kinds, so a place's kind is guessed from the card (an organisation whose name
// says school is a school and serves every child with a school group, a group card is a home); extract uses only the
// names, the children and the home of a sender. Mail is not per-viewer: the reader of an account's findings is its
// owner, and the Home mailbox has no reader (no `me`), so no sentence is "for" anyone because of who writes it.
package mail

import (
	"context"
	"encoding/json"
	"fmt"
	"regexp"
	"sort"
	"strings"
	"time"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"

	"harbour/internal/calendar"
	"harbour/internal/calstore/ical"
	"harbour/internal/extract"
	"harbour/internal/household"
	"harbour/internal/visibility"
)

var (
	groupPrefixRe = regexp.MustCompile(`(?i)^\s*(?:group|groep)\s+`)
	fnRe          = regexp.MustCompile(`(?im)^FN[^:\r\n]*:(.*)$`)
	orgRe         = regexp.MustCompile(`(?im)^ORG[^:\r\n]*:([^;\r\n]*)`)
	nonAlnumRe    = regexp.MustCompile(`[^a-z0-9]+`)
)

// calendarWindowDays is how far after a thread's first message the reader's events are looked at for matching.
const calendarWindowDays = 60

// extractCx builds the context of an account's extraction. first is the date of the thread's first message.
func (s *Service) extractCx(ctx context.Context, account *core.Record, first time.Time) (extract.Context, error) {
	cx := extract.Context{TZ: s.householdZone().String(), Me: account.GetString("owner")}
	users, err := s.app.FindRecordsByFilter("users", "1=1", "created", 0, 0)
	if err != nil {
		return cx, fmt.Errorf("list household: %w", err)
	}
	var accs []struct {
		Owner   string `db:"owner"`
		Address string `db:"address"`
	}
	_ = s.app.DB().NewQuery("SELECT owner, lower(address) AS address FROM mail_accounts").All(&accs)
	for _, u := range users {
		p := extract.Person{ID: u.Id, Name: u.GetString("name"), Role: u.GetString("role"), Addresses: []string{}}
		if g := strings.TrimSpace(groupPrefixRe.ReplaceAllString(u.GetString("schoolGroup"), "")); g != "" {
			p.Group = &g
		}
		if e := strings.ToLower(u.GetString("email")); e != "" {
			p.Addresses = append(p.Addresses, e)
		}
		for _, a := range accs {
			if a.Owner == u.Id {
				p.Addresses = append(p.Addresses, a.Address)
			}
		}
		cx.People = append(cx.People, p)
	}
	cx.Places, cx.Senders = s.familyBook(cx.People)
	cx.Events = s.existingEvents(ctx, account, first)
	return cx, nil
}

// familyBook reads the Family address book into places and senders.
func (s *Service) familyBook(people []extract.Person) ([]extract.KnownPlace, []extract.Sender) {
	var rows []cardRow
	err := s.app.DB().NewQuery(`SELECT o.uid, o.data, o.kind, COALESCE(o.members, '[]') AS members, COALESCE(f.name, '') AS folder
		FROM dav_objects o JOIN dav_collections col ON col.id = o.collection LEFT JOIN contact_folders f ON f.id = o.folder
		WHERE col.kind = 'addressbook' AND col.owner = '' AND o.component = 'VCARD' AND o.deletedAt = '' ORDER BY o.uid`).All(&rows)
	if err != nil {
		return nil, nil
	}
	var schoolKids []string
	for _, p := range people {
		if p.Role == "kid" && p.Group != nil {
			schoolKids = append(schoolKids, p.ID)
		}
	}
	nameOf := func(data string) string {
		if m := fnRe.FindStringSubmatch(data); m != nil {
			return strings.TrimSpace(m[1])
		}
		return ""
	}
	homeOf := map[string]string{} // member uid -> home uid
	var places []extract.KnownPlace
	placeByOrg := map[string]string{} // lower-case organisation name -> place ref
	for _, r := range rows {
		name := nameOf(r.Data)
		switch r.Kind {
		case "group":
			for _, m := range jsonStrings(r.Members) {
				homeOf[m] = r.UID
			}
			places = append(places, extract.KnownPlace{Ref: r.UID, Name: name, Aliases: []string{"the " + strings.TrimPrefix(name, "The ")}, Kind: "home", Children: []string{}})
		case "org":
			kind, children := "club", knowsPeople(r.Data)
			if strings.Contains(strings.ToLower(name), "school") {
				kind, children = "school", append(children, schoolKids...)
			}
			if children == nil {
				children = []string{}
			}
			places = append(places, extract.KnownPlace{Ref: r.UID, Name: name, Aliases: []string{}, Kind: kind, Children: children})
			placeByOrg[strings.ToLower(name)] = r.UID
		}
	}
	var senders []extract.Sender
	for _, r := range rows {
		if r.Kind == "group" {
			continue
		}
		emails := emailLineRe.FindAllStringSubmatch(r.Data, -1)
		if len(emails) == 0 {
			continue
		}
		name := nameOf(r.Data)
		via := knowsVia(r.Data)
		var home *string
		if h, ok := homeOf[r.UID]; ok {
			home = &h
			for _, hr := range rows {
				if hr.UID == h {
					via = appendUnique(via, knowsVia(hr.Data)...)
				}
			}
		}
		var place *string
		if r.Kind == "org" {
			p := r.UID
			place = &p
		} else if m := orgRe.FindStringSubmatch(r.Data); m != nil {
			if ref, ok := placeByOrg[strings.ToLower(strings.TrimSpace(m[1]))]; ok {
				place = &ref
			}
		}
		kind := "person"
		if r.Kind == "org" {
			kind = "org"
		}
		sort.Strings(via)
		for _, m := range emails {
			senders = append(senders, extract.Sender{
				Address: strings.ToLower(m[1]), Name: name, Kind: kind, Folder: strings.Trim(nonAlnumRe.ReplaceAllString(strings.ToLower(r.Folder), "-"), "-"),
				Place: place, Home: home, KnowsVia: append([]string{}, via...),
			})
		}
	}
	return places, senders
}

func knowsPeople(data string) []string { return knowsVia(data) }

func jsonStrings(raw string) []string {
	var out []string
	_ = json.Unmarshal([]byte(raw), &out)
	return out
}

// existingEvents lists the events the account's reader sees in the window after first, for matching. The Home
// mailbox is read through the first admin.
func (s *Service) existingEvents(ctx context.Context, account *core.Record, first time.Time) []extract.ExistingEvent {
	if s.cal == nil {
		return nil
	}
	v, ok := s.viewerOfAccount(account)
	if !ok {
		return nil
	}
	loc := s.householdZone()
	from := first.In(loc)
	local := s.localCalendars(ctx, v)
	res, err := s.cal.Range(ctx, v, calendar.RangeQuery{
		From: from.Format("2006-01-02"), To: from.AddDate(0, 0, calendarWindowDays).Format("2006-01-02"), TZ: loc.String(),
	})
	if err != nil {
		return nil
	}
	var out []extract.ExistingEvent
	for _, o := range res.Objects {
		m := o.Master
		// A cancelled event does not show in the calendar, so a finding is not "in the calendar" because of it.
		if m.Summary == "" || m.Start == nil || m.Status == "cancelled" {
			continue
		}
		e := extract.ExistingEvent{ID: o.ID, UID: o.UID, Summary: m.Summary, Start: wall(m.Start, loc), For: m.For, Car: m.Car}
		if m.End != nil {
			e.End = wall(m.End, loc)
		}
		if m.RRule != "" {
			rr := m.RRule
			e.RRule = &rr
		}
		if local[o.Collection] && !o.ReadOnly {
			said := ical.Details(m)
			e.Details = &said
			for _, ov := range o.Overrides {
				e.Occurrences = append(e.Occurrences, ical.Occurrence(ov.RecurrenceID, ov.Event, loc))
			}
			sort.Strings(e.Occurrences)
		}
		out = append(out, e)
	}
	return out
}

// localCalendars are the calendars Harbour itself keeps. An event of a connected calendar is brought up to date by its
// provider, which may word it differently from the mail, so a mail does not offer to change its details.
func (s *Service) localCalendars(ctx context.Context, v visibility.Viewer) map[string]bool {
	cols, err := s.cal.Collections(ctx, v)
	if err != nil {
		return nil // only times are compared then
	}
	out := map[string]bool{}
	for _, c := range cols {
		if c.Source == "local" {
			out[c.ID] = true
		}
	}
	return out
}

// wall writes a start or end as extract reads it: a date, or a wall-clock time in the household's zone.
func wall(d *ical.DateTime, loc *time.Location) string {
	switch {
	case d.Date != "":
		return d.Date
	case strings.HasSuffix(d.DateTime, "Z"):
		if t, err := time.Parse("2006-01-02T15:04:05Z", d.DateTime); err == nil {
			return t.In(loc).Format("2006-01-02T15:04:05")
		}
	}
	return d.DateTime
}

// viewerOfAccount is the calendar viewer that stands for an account's reader.
func (s *Service) viewerOfAccount(account *core.Record) (visibility.Viewer, bool) {
	if owner := account.GetString("owner"); owner != "" {
		if u, err := s.app.FindRecordById("users", owner); err == nil {
			return visibility.ViewerOf(u), true
		}
		return visibility.Viewer{}, false
	}
	admins, err := s.app.FindRecordsByFilter("users", "role = 'adult' && admin = true", "created", 1, 0)
	if err != nil || len(admins) == 0 {
		return visibility.Viewer{}, false
	}
	return visibility.ViewerOf(admins[0]), true
}

// viewerOfPerson is the calendar viewer of a signed-in person.
func viewerOfPerson(p *household.Person) visibility.Viewer {
	return visibility.Viewer{Kind: "user", User: p.ID, Role: p.Role, Admin: p.Admin}
}

// messageRow is what extraction reads of an indexed message.
type messageRow struct {
	ID        string `db:"id"`
	MessageID string `db:"messageId"`
	FromName  string `db:"fromName"`
	FromAddr  string `db:"fromAddr"`
	To        string `db:"to"`
	Date      string `db:"date"`
	Subject   string `db:"subject"`
	Automated bool   `db:"automated"`
	ListID    string `db:"listId"`
	IMIP      string `db:"imip"`
	Own       bool   `db:"own"`
	Asks      bool   `db:"asks"`
}

// threadMessages lists a thread's messages, oldest first.
func (s *Service) threadMessages(threadID string) ([]messageRow, error) {
	var rows []messageRow
	err := s.app.DB().NewQuery(`SELECT id, messageId, fromName, fromAddr, COALESCE("to", '[]') AS "to", date, subject, automated, listId, imip, own, asks
		FROM mail_messages WHERE thread = {:t} AND draft = FALSE ORDER BY date ASC, created ASC`).Bind(dbx.Params{"t": threadID}).All(&rows)
	if err != nil {
		return nil, fmt.Errorf("list messages of thread %s: %w", threadID, err)
	}
	return rows, nil
}

// extractMessage makes extract's message of a row with its readable text.
func (r messageRow) extractMessage(text string) extract.Message {
	m := extract.Message{
		ID: r.ID, From: extract.Address{Name: r.FromName, Address: r.FromAddr}, Subject: r.Subject, Text: text,
		Headers: map[string]string{}, Attachments: []string{}, To: []string{},
	}
	if t, err := time.Parse("2006-01-02 15:04:05.000Z", r.Date); err == nil {
		m.Date = t
	}
	for _, a := range jsonList2(r.To) {
		m.To = append(m.To, a["address"])
	}
	if r.ListID != "" {
		m.Headers["List-Id"] = r.ListID
	}
	if r.Automated {
		m.Headers["Precedence"] = "bulk"
	}
	if r.IMIP != "" {
		cal := "BEGIN:VCALENDAR\r\nMETHOD:" + r.IMIP + "\r\nEND:VCALENDAR\r\n"
		m.Calendar = &cal
	}
	return m
}

func jsonList2(raw string) []map[string]string {
	var out []map[string]string
	_ = json.Unmarshal([]byte(raw), &out)
	return out
}
