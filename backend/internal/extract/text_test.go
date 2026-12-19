// text_test.go: table tests of text cleaning and sentence splitting (rules 1 and 2), the helpers around a message (language, questions, automated mail), and the parts of dates and invitations the vectors do not reach.

package extract

import (
	"reflect"
	"strings"
	"testing"
	"time"
)

func TestCleanText(t *testing.T) {
	for _, c := range []struct{ name, in, want string }{
		{"quoted lines", "Great!\n> Saturday works\n> Bye\nThanks", "Great!\nThanks"},
		{"english reply header", "See you.\n\nOn Mon 9 Nov 2026 at 07:21, Jelle wrote:\n> hi", "See you.\n"},
		{"wrapped reply header", "See you.\nOn Mon 9 Nov 2026 at 07:21, Jelle <jelle@example.org>\nwrote:\nhi", "See you."},
		{"dutch reply header", "Top.\nOp ma 9 nov. 2026 om 07:21 schreef Jelle <j@example.org>:\n> hoi", "Top."},
		{"dutch geschreven", "Top.\nOp 9 november 2026 heeft Jelle het volgende geschreven:\n> hoi", "Top."},
		{"original message", "Yes\n-----Original Message-----\nFrom: x", "Yes"},
		{"outlook block", "Yes\nFrom: Jelle\nSent: Monday\nTo: me\nbody", "Yes"},
		{"signature", "Hello\n-- \nJelle\nPhone", "Hello"},
		{"forwarded block keeps the body", "Can you?\n---------- Forwarded message ---------\nFrom: A\nDate: Mon\nSubject: S\nTo: B\n\nDear parents", "Can you?\n\nDear parents"},
		{"dutch forwarded", "Kijk\n---------- Doorgestuurd bericht ---------\nVan: A\nDatum: ma\nOnderwerp: S\nAan: B\n\nBeste ouders", "Kijk\n\nBeste ouders"},
		{"a sentence that starts with Op is not a header", "Op vrijdag 13 november is het feest", "Op vrijdag 13 november is het feest"},
		{"typographic", "Nina’s lunch", "Nina's lunch"},
	} {
		if got := cleanText(c.in); got != c.want {
			t.Errorf("%s: got %q, want %q", c.name, got, c.want)
		}
	}
}

func TestSplitSentences(t *testing.T) {
	text := "Dear parents,\n\nOn Friday we meet Dr. Visser. It starts at 9.00 uur! Bring a coat.\nAnd gloves? yes\n\n- one thing\n- another thing\n\nOp 5 i.v.m. de zaak Regel 3 is 1.5 uur. Klaar"
	var got []string
	for _, s := range splitSentences(text) {
		got = append(got, s.text)
	}
	want := []string{"Dear parents,", "On Friday we meet Dr. Visser.", "It starts at 9.00 uur!", "Bring a coat.", "And gloves? yes",
		"one thing", "another thing", "Op 5 i.v.m. de zaak Regel 3 is 1.5 uur.", "Klaar"}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("got  %q\nwant %q", got, want)
	}
	if ss := splitSentences("One.\n\nTwo."); ss[0].para == ss[1].para {
		t.Error("paragraphs are not told apart")
	}
}

func TestLanguageQuestionsAndQuickReplies(t *testing.T) {
	if language("Beste ouders, wij hebben een studiedag voor de kinderen.") != "nl" || language("Dear parents, we have a study day.") != "en" {
		t.Error("language")
	}
	for text, want := range map[string]bool{
		"Could you get milk?": true, "Kun je even bellen?": true, "Wilt u zelf opvang regelen?": true,
		"We are out of milk?": false, "Can you come.": false, "> Can you come?": false,
	} {
		if got := AsksReader(Message{Text: text}); got != want {
			t.Errorf("AsksReader(%q) = %v, want %v", text, got, want)
		}
	}
}

func TestAutomated(t *testing.T) {
	cal := func(s string) *string { return &s }
	hdr := func(k, v string) map[string]string { return map[string]string{k: v} }
	other := Address{Address: "a@x.example"}
	for _, c := range []struct {
		name string
		m    Message
		want bool
	}{
		{"school info is not automated", Message{From: Address{Address: "info@school.example"}}, false},
		{"noreply", Message{From: Address{Address: "NoReply@x.example"}}, true},
		{"list id", Message{From: other, Headers: hdr("List-Id", "<x>")}, true},
		{"precedence bulk", Message{From: other, Headers: hdr("Precedence", "bulk")}, true},
		{"precedence normal", Message{From: other, Headers: hdr("Precedence", "first-class")}, false},
		{"auto-submitted no", Message{From: other, Headers: hdr("Auto-Submitted", "no")}, false},
		{"auto-replied", Message{From: other, Headers: hdr("Auto-Submitted", "auto-replied")}, true},
		{"imip reply", Message{From: other, Calendar: cal("BEGIN:VCALENDAR\r\nMETHOD:REPLY\r\nEND:VCALENDAR")}, true},
		{"imip request", Message{From: other, Calendar: cal("BEGIN:VCALENDAR\r\nMETHOD:REQUEST\r\nEND:VCALENDAR")}, false},
	} {
		if got := Automated(c.m); got != c.want {
			t.Errorf("%s: %v, want %v", c.name, got, c.want)
		}
	}
}

// testContext is the vectors' household, for tests that write their own messages.
func testContext(t testing.TB) Context {
	t.Helper()
	return loadVectors(t).Context
}

func msg(id, from, date, subject, text string) Message {
	d, err := time.Parse(time.RFC3339, date)
	if err != nil {
		panic(err)
	}
	return Message{ID: id, From: Address{Name: from, Address: from}, To: []string{"jelle@example.org"}, Date: d, Subject: subject, Text: text}
}

func TestDatesBeforeTheMessageAreDropped(t *testing.T) {
	cx := testContext(t)
	m := msg("m1", "info@rozenhoek.example", "2026-11-16T09:00:00+01:00", "Sports day",
		"The sports day was on Friday 13 November. The next sports day is on Friday 4 December at 09:00.")
	fs := Find(m, cx)
	if len(fs) != 1 || fs[0].Event.Start != "2026-12-04T09:00:00" {
		t.Fatalf("got %+v", fs)
	}
	// a day far back in this year is next year's
	m = msg("m2", "info@rozenhoek.example", "2026-11-16T09:00:00+01:00", "Open day", "The open day is on 3 January at 10:00.")
	if fs := Find(m, cx); len(fs) != 1 || fs[0].Event.Start != "2027-01-03T10:00:00" {
		t.Fatalf("got %+v", fs)
	}
}

func TestInvitationIsOfferedOnceAndNotForThePast(t *testing.T) {
	cx := testContext(t)
	ics := func(method, start string) *string {
		s := strings.Join([]string{"BEGIN:VCALENDAR", "METHOD:" + method, "BEGIN:VEVENT", "UID:u1", "SUMMARY:Party\\, big", "DTSTART:" + start, "DTEND;VALUE=DATE:20261122", "ORGANIZER:mailto:Koos@Bakker.example", "END:VEVENT", "END:VCALENDAR", ""}, "\r\n")
		return &s
	}
	m := msg("m1", "koos@bakker.example", "2026-11-10T20:00:00+01:00", "Invitation", "Come")
	m.Calendar = ics("REQUEST", "20261121T160000Z")
	fs := Find(m, cx)
	if len(fs) != 1 || fs[0].Invite.Start != "2026-11-21T17:00:00" || fs[0].Invite.Title != "Party, big" || fs[0].Invite.Organizer != "koos@bakker.example" || fs[0].Invite.End == nil || *fs[0].Invite.End != "2026-11-22" {
		t.Fatalf("got %+v", fs)
	}
	m.Calendar = ics("REQUEST", "20261101T160000Z")
	if fs := Find(m, cx); len(fs) != 0 {
		t.Errorf("an invitation for the past: %+v", fs)
	}
	m.Calendar = ics("CANCEL", "20261121T160000Z")
	if fs := Find(m, cx); len(fs) != 0 {
		t.Errorf("a cancellation of an unknown event: %+v", fs)
	}
}

// TestFindBeyondTheVectors holds a few messages the vectors do not have: a pick-up by a household member, a drive that is theirs, and an event with no one it is for.
func TestFindBeyondTheVectors(t *testing.T) {
	cx := testContext(t)
	find := func(from, subject, text string) []Finding {
		return Find(msg("m1", from, "2026-11-09T08:12:00+01:00", subject, text), cx)
	}
	// Mila picks up Pip herself; she is asked to drive Tim
	fs := find("mila@example.org", "Tomorrow", "I'll pick up Pip at 17:00 tomorrow. Can you drive Tim to hockey on Saturday at 9:30?")
	if len(fs) != 2 || *fs[0].Event.Role != "pickup" || fs[0].Event.For[0] != "mila" || !fs[1].Event.Car || fs[1].Event.For[0] != "jelle" {
		t.Errorf("pick-up and drive: %+v", fs)
	}
	// a drive that someone outside the household is doing, or refuses, is nobody's event
	fs = find("koos@bakker.example", "Football", "I can drive on Wednesday 18 November. We are not driving on the 25th.")
	if len(fs) != 0 {
		t.Errorf("their drive: %+v", fs)
	}
	// a stranger's open day: no children to name
	fs = find("x@y.example", "Re: Fwd: Open day", "Open day on Saturday 21 November 10:00-13:00 at Het Speelhoek. All welcome!")
	if len(fs) != 1 || fs[0].Event.Title != "Open day" || len(fs[0].Event.For) != 0 || fs[0].Event.Place.Text != "Het Speelhoek" || *fs[0].Event.End != "2026-11-21T13:00:00" {
		t.Errorf("open day: %+v", fs)
	}
}
