// vectors_test.go: runs every case of shared/when-vectors.json, the file the TypeScript twin runs too, plus the timing
// budget (a 120-character line parses in under 1 ms).

package when

import (
	"encoding/json"
	"fmt"
	"os"
	"reflect"
	"testing"
	"time"
	_ "time/tzdata" // CGO_ENABLED=0 images and Windows have no zoneinfo
)

type vecPerson struct {
	ID    string  `json:"id"`
	Name  string  `json:"name"`
	Role  string  `json:"role"`
	Group *string `json:"group"`
}

type vecPlace struct {
	Ref     string   `json:"ref"`
	Name    string   `json:"name"`
	Aliases []string `json:"aliases"`
}

type vecExpect struct {
	Title  string   `json:"title"`
	For    []string `json:"for"`
	Start  *string  `json:"start"`
	End    *string  `json:"end"`
	AllDay bool     `json:"allDay"`
	TZID   string   `json:"tzid"`
	Repeat *struct {
		RRule    string  `json:"rrule"`
		Until    *string `json:"until"`
		TermOnly bool    `json:"termOnly"`
	} `json:"repeat"`
	Place *struct {
		Ref  *string `json:"ref"`
		Text string  `json:"text"`
	} `json:"place"`
	Calendar string  `json:"calendar"`
	TimeHint *string `json:"timeHint"`
	Spans    []struct {
		Kind  string `json:"kind"`
		Start int    `json:"start"`
		End   int    `json:"end"`
		Text  string `json:"text"`
	} `json:"spans"`
	Warnings []string `json:"warnings"`
	Guests   []struct {
		Email string `json:"email"`
		Name  string `json:"name"`
	} `json:"guests"`
}

type vecCase struct {
	Name   string    `json:"name"`
	Lang   string    `json:"lang"`
	Input  string    `json:"input"`
	Now    string    `json:"now"`
	Author string    `json:"author"`
	View   string    `json:"view"`
	Expect vecExpect `json:"expect"`
}

type vecFile struct {
	Context struct {
		TZ       string      `json:"tz"`
		Now      string      `json:"now"`
		Author   string      `json:"author"`
		People   []vecPerson `json:"people"`
		Places   []vecPlace  `json:"places"`
		Contacts []struct {
			Name  string `json:"name"`
			Email string `json:"email"`
		} `json:"contacts"`
	} `json:"context"`
	Cases []vecCase `json:"cases"`
}

func loadVectors(t testing.TB) (vecFile, Context) {
	t.Helper()
	raw, err := os.ReadFile("../../../../shared/when-vectors.json")
	noError(t, err)
	var f vecFile
	noError(t, json.Unmarshal(raw, &f))
	loc, err := time.LoadLocation(f.Context.TZ)
	noError(t, err)
	now, err := time.Parse(time.RFC3339, f.Context.Now)
	noError(t, err)
	ctx := Context{TZ: loc, Now: now, Author: f.Context.Author}
	for _, p := range f.Context.People {
		group := ""
		if p.Group != nil {
			group = *p.Group
		}
		ctx.People = append(ctx.People, Person{ID: p.ID, Name: p.Name, Role: p.Role, Group: group})
	}
	for _, p := range f.Context.Places {
		ctx.Places = append(ctx.Places, Place{Ref: p.Ref, Name: p.Name, Aliases: p.Aliases})
	}
	for _, c := range f.Context.Contacts {
		ctx.Contacts = append(ctx.Contacts, Contact{Name: c.Name, Email: c.Email})
	}
	return f, ctx
}

func noError(t testing.TB, err error) {
	t.Helper()
	if err != nil {
		t.Fatal(err)
	}
}

func eq(t testing.TB, want, got any, label string) {
	t.Helper()
	if !reflect.DeepEqual(want, got) {
		t.Errorf("%s: want %#v, got %#v", label, want, got)
	}
}

func str(p *string) string {
	if p == nil {
		return ""
	}
	return *p
}

func TestVectors(t *testing.T) {
	f, base := loadVectors(t)
	if len(f.Cases) != 153 {
		t.Fatalf("want 153 cases, got %d", len(f.Cases))
	}
	for _, c := range f.Cases {
		t.Run(c.Lang+": "+c.Name, func(t *testing.T) {
			ctx := base
			if c.Now != "" {
				now, err := time.Parse(time.RFC3339, c.Now)
				noError(t, err)
				ctx.Now = now
			}
			ctx.ViewStart = c.View
			if c.Author != "" {
				ctx.Author = c.Author
			}
			got := Parse(c.Input, ctx)
			want := c.Expect
			eq(t, want.Title, got.Title, "title")
			eq(t, append([]string{}, want.For...), got.For, "for")
			wantGuests := []Guest{}
			for _, g := range want.Guests {
				wantGuests = append(wantGuests, Guest{Email: g.Email, Name: g.Name})
			}
			gotGuests := got.Guests
			if gotGuests == nil {
				gotGuests = []Guest{}
			}
			eq(t, wantGuests, gotGuests, "guests")
			eq(t, str(want.Start), got.Start, "start")
			eq(t, str(want.End), got.End, "end")
			eq(t, want.AllDay, got.AllDay, "allDay")
			eq(t, want.TZID, got.TZID, "tzid")
			if want.Repeat == nil {
				if got.Repeat != nil {
					t.Fatalf("repeat: want none, got %+v", got.Repeat)
				}
			} else {
				if got.Repeat == nil {
					t.Fatalf("repeat: want one, got none")
				}
				eq(t, want.Repeat.RRule, got.Repeat.RRule, "rrule")
				eq(t, str(want.Repeat.Until), got.Repeat.Until, "until")
				eq(t, want.Repeat.TermOnly, got.Repeat.TermOnly, "termOnly")
			}
			if want.Place == nil {
				if got.Place != nil {
					t.Fatalf("place: want none, got %+v", got.Place)
				}
			} else {
				if got.Place == nil {
					t.Fatalf("place: want one, got none")
				}
				eq(t, want.Place.Text, got.Place.Text, "place text")
				eq(t, want.Place.Ref, got.Place.Ref, "place ref")
			}
			eq(t, want.Calendar, got.Calendar, "calendar")
			eq(t, str(want.TimeHint), got.TimeHint, "timeHint")
			eq(t, append([]string{}, want.Warnings...), got.Warnings, "warnings")
			eq(t, len(want.Spans), len(got.Spans), "span count")
			for i, s := range want.Spans {
				eq(t, Span{Kind: s.Kind, Start: s.Start, End: s.End, Text: s.Text}, got.Spans[i], fmt.Sprintf("span %d", i))
			}
		})
	}
}

func TestParseSpeed(t *testing.T) {
	_, ctx := loadVectors(t)
	line := "Football Tim every wed 16:45 to 18:15 at VV Parkland term time with Mila and Nina in my calendar until 18 December"
	if len(line) > 120 {
		t.Fatalf("line has %d characters", len(line))
	}
	for i := 0; i < 200; i++ {
		Parse(line, ctx)
	}
	const runs = 2000
	start := time.Now()
	for i := 0; i < runs; i++ {
		Parse(line, ctx)
	}
	per := time.Since(start) / runs
	t.Logf("Parse: %v per %d-character line", per, len(line))
	if per >= time.Millisecond {
		t.Fatalf("%v per line is over the 1 ms budget", per)
	}
}
