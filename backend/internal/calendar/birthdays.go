// @file birthdays.go
// @description Birthdays: the cards of the Family book and the caller's Only mine with a BDAY that fall in a window (calendar row, Coming up), and the computed Birthdays calendar phones see.
// Used by: range.go, routes.go (GET /api/calendar/birthdays), internal/contacts (Coming up), calstore (computed collections).
//
// A birthday on 29 February falls on 28 February in other years. The year is unknown for `--12-02` cards, so `turns` is null for them.
package calendar

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"sort"
	"strings"
	"time"

	"harbour/internal/calstore"
	"harbour/internal/calstore/ical"
	"harbour/internal/calstore/vcard"
	"harbour/internal/contentline"
	"harbour/internal/recur"
	"harbour/internal/visibility"
)

// BirthdayJSON is one birthday in a window.
type BirthdayJSON struct {
	Card      string `json:"card"`
	Book      string `json:"book"`
	Name      string `json:"name"`
	ShortName string `json:"shortName"`
	Date      string `json:"date"`
	Turns     *int   `json:"turns"`
	User      string `json:"user"`
}

// books are the address books the viewer reads (the Family book and their own).
func (s *Service) books(ctx context.Context, v visibility.Viewer) (map[string]bool, []view, error) {
	vs, err := s.vis.Collections(ctx, v, "addressbook")
	if err != nil {
		return nil, nil, err
	}
	set := map[string]bool{}
	out := make([]view, 0, len(vs))
	for _, x := range vs {
		set[x.Collection.ID] = true
		out = append(out, view{C: x.Collection, Level: x.Level, ReadOnly: x.ReadOnly})
	}
	return set, out, nil
}

// birthdaysVersion changes whenever a card of a readable book does.
func (s *Service) birthdaysVersion(ctx context.Context, v visibility.Viewer) (string, error) {
	_, books, err := s.books(ctx, v)
	if err != nil {
		return "", err
	}
	h := sha256.New()
	for _, b := range books {
		fmt.Fprintf(h, "%s:%d:%d;", b.C.ID, b.C.Modseq, b.C.RuleEpoch)
	}
	return hex.EncodeToString(h.Sum(nil))[:16], nil
}

func lastDay(y int, m time.Month) int { return time.Date(y, m+1, 0, 0, 0, 0, 0, time.UTC).Day() }

func isLeap(y int) bool { return lastDay(y, time.February) == 29 }

// Birthdays lists the birthdays from from (inclusive) to to (exclusive), soonest first.
func (s *Service) Birthdays(ctx context.Context, v visibility.Viewer, from, to recur.Date) ([]BirthdayJSON, error) {
	set, _, err := s.books(ctx, v)
	if err != nil {
		return nil, err
	}
	out := []BirthdayJSON{}
	if len(set) == 0 {
		return out, nil
	}
	fromT := time.Date(from.Year, from.Month, from.Day, 0, 0, 0, 0, time.UTC)
	toT := time.Date(to.Year, to.Month, to.Day, 0, 0, 0, 0, time.UTC)
	last := toT.AddDate(0, 0, -1)
	for y := from.Year; y <= last.Year(); y++ {
		segFrom, segTo := fromT, last
		if jan := time.Date(y, 1, 1, 0, 0, 0, 0, time.UTC); segFrom.Before(jan) {
			segFrom = jan
		}
		if dec := time.Date(y, 12, 31, 0, 0, 0, 0, time.UTC); segTo.After(dec) {
			segTo = dec
		}
		fromMD, toMD := segFrom.Format("01-02"), segTo.Format("01-02")
		if !isLeap(y) && fromMD <= "02-28" && toMD >= "02-28" && toMD < "02-29" {
			toMD = "02-29" // a 29 February card falls on the 28th this year
		}
		objs, err := s.store.Birthdays(ctx, fromMD, toMD)
		if err != nil {
			return nil, err
		}
		for _, o := range objs {
			if !set[o.Collection] {
				continue
			}
			md := o.Index.BDayMD
			month, day := atoi(md[:2]), atoi(md[3:])
			if month == 2 && day == 29 && !isLeap(y) {
				day = 28
			}
			date := time.Date(y, time.Month(month), day, 0, 0, 0, 0, time.UTC)
			if date.Before(fromT) || !date.Before(toT) {
				continue
			}
			root, err := contentline.Parse(o.Data)
			if err != nil {
				continue
			}
			card, err := vcard.Read(root)
			if err != nil {
				continue
			}
			b := BirthdayJSON{Card: o.UID, Book: o.Collection, Name: cardName(card), ShortName: shortName(card), Date: date.Format("2006-01-02"), User: card.User}
			if len(card.Birthday) == 10 {
				if by := atoi(card.Birthday[:4]); by > 0 {
					n := y - by
					b.Turns = &n
				}
			}
			out = append(out, b)
		}
	}
	sort.SliceStable(out, func(i, j int) bool {
		if out[i].Date != out[j].Date {
			return out[i].Date < out[j].Date
		}
		return out[i].Name < out[j].Name
	})
	return out, nil
}

func atoi(s string) int {
	n := 0
	for _, r := range s {
		if r < '0' || r > '9' {
			return 0
		}
		n = n*10 + int(r-'0')
	}
	return n
}

func cardName(c vcard.Card) string {
	if c.Name.Full != "" {
		return c.Name.Full
	}
	return strings.TrimSpace(c.Name.Given + " " + c.Name.Family)
}

// shortName is NICKNAME, else the first given name, else FN.
func shortName(c vcard.Card) string {
	if c.Nickname != "" {
		return c.Nickname
	}
	if g := strings.Fields(c.Name.Given); len(g) > 0 {
		return g[0]
	}
	return cardName(c)
}

// ---- the computed Birthdays calendar ----------------------------------------------------------------------------------

type birthdaysProvider struct{ s *Service }

func (p *birthdaysProvider) viewerOf(viewer string) (visibility.Viewer, error) {
	rec, err := p.s.app.FindRecordById("users", viewer)
	if err != nil {
		return visibility.Viewer{}, fmt.Errorf("find viewer %s: %w", viewer, err)
	}
	return visibility.ViewerOf(rec), nil
}

// Version is a hash of the readable books' versions.
func (p *birthdaysProvider) Version(ctx context.Context, viewer string, c *calstore.Collection) (string, error) {
	v, err := p.viewerOf(viewer)
	if err != nil {
		return "", err
	}
	return p.s.birthdaysVersion(ctx, v)
}

// List returns one yearly all-day event per card with a birthday.
func (p *birthdaysProvider) List(ctx context.Context, viewer string, c *calstore.Collection) ([]calstore.ComputedObject, error) {
	v, err := p.viewerOf(viewer)
	if err != nil {
		return nil, err
	}
	set, _, err := p.s.books(ctx, v)
	if err != nil {
		return nil, err
	}
	f, err := p.s.basics()
	if err != nil {
		return nil, err
	}
	var out []calstore.ComputedObject
	for id := range set {
		objs, err := p.s.store.List(ctx, id, true)
		if err != nil {
			return nil, err
		}
		for _, o := range objs {
			if o.Index.BDayMD == "" {
				continue
			}
			root, err := contentline.Parse(o.Data)
			if err != nil {
				continue
			}
			card, err := vcard.Read(root)
			if err != nil {
				continue
			}
			ev, err := birthdayEvent(o.UID, card)
			if err != nil {
				continue
			}
			ix, err := ical.ReadIndex(ev, f.TZ)
			if err != nil {
				continue
			}
			data := ev.Bytes()
			out = append(out, calstore.ComputedObject{Href: "bday-" + sanitizeHref(o.UID) + ".ics", UID: "bday-" + o.UID, ETag: calstore.ETagOf(data), Data: data, Index: ix})
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Href < out[j].Href })
	return out, nil
}

func sanitizeHref(uid string) string {
	return strings.Map(func(r rune) rune {
		if r == ':' || r == '/' || r == ' ' {
			return '-'
		}
		return r
	}, uid)
}

// birthdayEvent is the all-day yearly event of a card. Without a year it starts in 2000.
func birthdayEvent(uid string, card vcard.Card) (*contentline.Component, error) {
	var year, month, day int
	switch {
	case len(card.Birthday) == 10:
		year, month, day = atoi(card.Birthday[:4]), atoi(card.Birthday[5:7]), atoi(card.Birthday[8:])
	case len(card.Birthday) == 7 && strings.HasPrefix(card.Birthday, "--"):
		year, month, day = 2000, atoi(card.Birthday[2:4]), atoi(card.Birthday[5:])
	default:
		return nil, fmt.Errorf("no birthday")
	}
	if year == 0 || month == 0 || day == 0 {
		return nil, fmt.Errorf("bad birthday %q", card.Birthday)
	}
	start := time.Date(year, time.Month(month), day, 0, 0, 0, 0, time.UTC)
	root := contentline.NewComponent("VCALENDAR")
	root.Add(contentline.NewLine("VERSION", "2.0"))
	root.Add(contentline.NewLine("PRODID", ProdID))
	ev := contentline.NewComponent("VEVENT")
	root.AddChild(ev)
	ev.Add(contentline.NewTextLine("UID", "bday-"+uid))
	ev.Add(contentline.NewLine("DTSTAMP", "20260101T000000Z"))
	ds := contentline.NewLine("DTSTART", start.Format("20060102"))
	ds.SetParam("VALUE", "DATE")
	de := contentline.NewLine("DTEND", start.AddDate(0, 0, 1).Format("20060102"))
	de.SetParam("VALUE", "DATE")
	ev.Add(ds)
	ev.Add(de)
	rule := "FREQ=YEARLY"
	if month == 2 && day == 29 {
		rule = "FREQ=YEARLY;BYMONTH=2;BYMONTHDAY=-1"
	}
	ev.Add(contentline.NewLine("RRULE", rule))
	ev.Add(contentline.NewTextLine("SUMMARY", shortName(card)+"'s birthday"))
	ev.Add(contentline.NewLine("TRANSP", "TRANSPARENT"))
	if err := root.Check(); err != nil {
		return nil, err
	}
	return root, nil
}
