// same_test.go: one finding for one plan: repeats within a message, mentions of an invitation in its thread, and an invitation sent again.

package extract

import (
	"strings"
	"testing"
)

func invitation(id, date, start string) Message {
	m := msg(id, "koos@bakker.example", date, "Invitation: Dinner", "Come")
	s := strings.Join([]string{"BEGIN:VCALENDAR", "METHOD:REQUEST", "BEGIN:VEVENT", "UID:u1", "SUMMARY:Dinner", "DTSTART:" + start, "ORGANIZER:mailto:koos@bakker.example", "END:VEVENT", "END:VCALENDAR", ""}, "\r\n")
	m.Calendar = &s
	return m
}

func titles(fs []Finding) string {
	var out []string
	for _, f := range fs {
		switch f.Kind {
		case KindEvent:
			out = append(out, f.Event.Title+" "+f.Event.Start)
		case KindInvite:
			out = append(out, "invite "+f.Invite.Start)
		}
	}
	return strings.Join(out, ", ")
}

func TestOneEventForOnePlanInAMessage(t *testing.T) {
	cx := testContext(t)
	for _, c := range []struct{ name, subject, text, want string }{
		{"a second mention of the time", "Saturday", "The party is on Saturday 21 November at 14:00.\n\nWe will see you on Saturday 21 November at 14:00.", "Party 2026-11-21T14:00:00"},
		{"the second mention gives the time", "Saturday", "The party is on Saturday 21 November.\n\nWe will see you on Saturday 21 November at 14:00.", "Party 2026-11-21T14:00:00"},
		{"two named events at one time stay", "Saturday", "The party is on Saturday 21 November at 14:00.\n\nThe open day is on Saturday 21 November at 14:00.", "Party 2026-11-21T14:00:00, Open day 2026-11-21T14:00:00"},
		{"another time is another event", "Saturday", "The party is on Saturday 21 November at 14:00.\n\nThe party is on Sunday 22 November at 14:00.", "Party 2026-11-21T14:00:00, Party 2026-11-22T14:00:00"},
	} {
		if got := titles(Find(msg("m1", "x@y.example", "2026-11-09T08:12:00+01:00", c.subject, c.text), cx)); got != c.want {
			t.Errorf("%s: %s, want %s", c.name, got, c.want)
		}
	}
}

func TestAMentionOfAnInvitationIsNoFinding(t *testing.T) {
	cx := testContext(t)
	inv := invitation("m2", "2026-11-10T09:00:00+01:00", "20261121T190000")
	before := msg("m1", "koos@bakker.example", "2026-11-09T09:00:00+01:00", "Dinner", "Shall we have dinner on Saturday 21 November at 19:00?")
	after := msg("m3", "koos@bakker.example", "2026-11-11T09:00:00+01:00", "Re: Dinner", "See you on Saturday 21 November at 19:00!")
	other := msg("m4", "koos@bakker.example", "2026-11-12T09:00:00+01:00", "Re: Dinner", "The party is on Saturday 21 November at 14:00.")
	if got := titles(Find(before, cx)); got == "" {
		t.Fatal("the mail before the invitation has no finding of its own, so the test shows nothing")
	}
	rollup, all := Thread([]Message{before, inv, after, other}, cx)
	if got, want := titles(rollup), "invite 2026-11-21T19:00:00, Party 2026-11-21T14:00:00"; got != want || len(all) != 2 {
		t.Errorf("rollup %s (%d in all), want %s", got, len(all), want)
	}
}

func TestAnInvitationSentAgainReplacesTheEarlier(t *testing.T) {
	rollup, all := Thread([]Message{
		invitation("m1", "2026-11-09T09:00:00+01:00", "20261121T190000"),
		invitation("m2", "2026-11-10T09:00:00+01:00", "20261128T190000"),
	}, testContext(t))
	if got := titles(rollup); got != "invite 2026-11-28T19:00:00" || len(all) != 2 || all[0].SupersededBy != "m2" {
		t.Errorf("rollup %s, all %+v", got, all)
	}
}
