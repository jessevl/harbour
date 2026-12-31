// @file event_update_test.go
// @description End to end through the API: a mail that changes an event already in the calendar (another place, title or description at the same time) is offered and written, for an invitation and for a calendar file; the same mail again is not; an update or a cancellation of one occurrence of a series leaves the rest of the series alone.
// Used by: go test. The fake household, calendars and mailboxes are the seed's.
package mail_test

import (
	"strings"
	"testing"

	"harbour/internal/mailsrc"
)

const updateUID = "update-1@example.org"

// updates is a thread of mails about one event: the first is delivered by newUpdates, the next by send.
type updates struct {
	*composeE2E
	thread string
	method string
	sent   int
}

func newUpdates(t *testing.T, method, body string) *updates {
	u := &updates{composeE2E: newComposeE2E(t), method: method}
	u.boxes[0].Deliver("INBOX", imipMail("ilse@example.org", method, updateUID, body), mailsrc.Flags{})
	u.thread = u.threadOf("Invitation: Coffee with Ilse")
	u.sent = 1
	return u
}

// send delivers the next mail of the thread and waits until it is read; it answers the thread's one line.
func (u *updates) send(id, method, body string) jm {
	u.t.Helper()
	first := "<" + u.method + "-" + updateUID + "@example.org>"
	raw := string(imipMail("ilse@example.org", method, updateUID, body))
	raw = strings.Replace(raw, "Message-ID: <"+method+"-"+updateUID+"@example.org>", "Message-ID: <"+id+"@example.org>\r\nIn-Reply-To: "+first, 1)
	u.boxes[0].Deliver("INBOX", []byte(strings.Replace(raw, "08:00:00 +0100", "09:00:00 +0100", 1)), mailsrc.Flags{})
	u.sent++
	u.until("the findings of the mails", func() bool {
		rows, err := u.srv.App.FindRecordsByFilter("mail_findings", "thread = {:t}", "", 0, 0, map[string]any{"t": u.thread})
		return err == nil && len(rows) == u.sent
	})
	return u.line()
}

func (u *updates) line() jm {
	u.t.Helper()
	fs := u.findings(u.thread, 1)
	if len(fs) != 1 {
		u.t.Fatalf("the thread has %d lines, want 1: %v", len(fs), fs)
	}
	return fs[0]
}

// accept accepts a finding and answers the id of the event it wrote.
func (u *updates) accept(f jm, body string) string {
	u.t.Helper()
	objs := objectsOf(u.must("POST", "/api/mail/findings/"+f["id"].(string)+"/accept", body))
	if len(objs) != 1 {
		u.t.Fatalf("accept wrote %v, want one event", objs)
	}
	return objs[0]["id"].(string)
}

func (u *updates) master(id string) jm {
	u.t.Helper()
	code, obj := u.object(id)
	if code != 200 {
		u.t.Fatalf("event %s = %d", id, code)
	}
	return obj["master"].(jm)
}

func TestAnInvitationChangedAtTheSameTimeUpdatesTheEvent(t *testing.T) {
	u := newUpdates(t, "REQUEST", requestBody)
	id := u.accept(u.line(), `{"response":"accepted"}`)

	changed := strings.Replace(requestBody, "SUMMARY:Coffee with Ilse", "SUMMARY:Lunch with Ilse", 1) + "LOCATION:Station\\, hall 2\r\nDESCRIPTION:Bring the keys.\\nSee you there.\r\n"
	f := u.send("changed-1", "REQUEST", changed)
	if f["state"] != "offered" {
		t.Fatalf("a changed invitation is %v, want offered", f["state"])
	}
	if got := u.accept(f, `{"response":"accepted"}`); got != id {
		t.Errorf("the update wrote %s, want the stored event %s", got, id)
	}
	m := u.master(id)
	if m["summary"] != "Lunch with Ilse" || m["location"] != "Station, hall 2" || m["description"] != "Bring the keys.\nSee you there." {
		t.Errorf("stored event = %v", m)
	}
	// Undo brings back what the event said, and the update is offered again.
	u.must("POST", "/api/mail/findings/"+f["id"].(string)+"/undo", "")
	if m := u.master(id); m["summary"] != "Coffee with Ilse" || m["location"] != nil || m["description"] != nil {
		t.Errorf("after undo = %v", m)
	}
	u.accept(u.line(), `{"response":"accepted"}`)
	// The same again has nothing to add.
	if f := u.send("changed-2", "REQUEST", changed); f["state"] != "accepted" {
		t.Errorf("the same update again is %v, want the accepted line", f["state"])
	}
}

func TestACalendarFileChangedAtTheSameTimeUpdatesTheEvent(t *testing.T) {
	u := newUpdates(t, "PUBLISH", requestBody)
	picks := `{"picks":["` + updateUID + `"]}`
	id := u.accept(u.line(), picks)

	changed := requestBody + "LOCATION:Station\r\n"
	f := u.send("changed-1", "PUBLISH", changed)
	if f["state"] != "offered" || f["ics"].(jm)["events"].([]any)[0].(jm)["known"] != false {
		t.Fatalf("a changed calendar file = %v, want offered and its event not known", f)
	}
	if got := u.accept(f, picks); got != id {
		t.Errorf("the update wrote %s, want the stored event %s", got, id)
	}
	if m := u.master(id); m["location"] != "Station" {
		t.Errorf("stored event = %v", m)
	}
	if f := u.send("changed-2", "PUBLISH", changed); f["state"] != "accepted" {
		t.Errorf("the same file again is %v, want the accepted line", f["state"])
	}
}

const (
	seriesBody = requestBody + "RRULE:FREQ=WEEKLY;COUNT=4\r\n"
	oneMoved   = "RECURRENCE-ID;TZID=Europe/Amsterdam:20261127T150000\r\nDTSTART;TZID=Europe/Amsterdam:20261127T170000\r\nDTEND;TZID=Europe/Amsterdam:20261127T180000\r\nSUMMARY:Coffee with Ilse\r\nSEQUENCE:1\r\nORGANIZER;CN=Ilse:mailto:ilse@example.org\r\nATTENDEE;PARTSTAT=NEEDS-ACTION;RSVP=TRUE;CN=Jelle:mailto:jelle@harbour.test\r\n"
)

func TestAnUpdateOfOneOccurrenceLeavesTheSeries(t *testing.T) {
	u := newUpdates(t, "REQUEST", seriesBody)
	id := u.accept(u.line(), `{"response":"accepted"}`)

	f := u.send("moved-1", "REQUEST", oneMoved)
	if f["state"] != "offered" {
		t.Fatalf("a moved occurrence is %v, want offered", f["state"])
	}
	u.accept(f, `{"response":"accepted"}`)
	_, obj := u.object(id)
	m := obj["master"].(jm)
	if m["start"].(jm)["dateTime"] != "2026-11-20T15:00:00" || m["rrule"] != "FREQ=WEEKLY;COUNT=4" {
		t.Errorf("the series became %v %v", m["start"], m["rrule"])
	}
	ovs, _ := obj["overrides"].([]any)
	if len(ovs) != 1 || ovs[0].(jm)["start"].(jm)["dateTime"] != "2026-11-27T17:00:00" {
		t.Errorf("overrides = %v, want the one moved", ovs)
	}
	if f := u.send("moved-2", "REQUEST", oneMoved); f["state"] != "accepted" {
		t.Errorf("the same move again is %v, want the accepted line", f["state"])
	}
}

func TestACancelledOccurrenceLeavesTheSeries(t *testing.T) {
	u := newUpdates(t, "REQUEST", seriesBody)
	id := u.accept(u.line(), `{"response":"accepted"}`)

	f := u.send("cancel-1", "CANCEL", oneMoved+"STATUS:CANCELLED\r\n")
	u.must("POST", "/api/mail/findings/"+f["id"].(string)+"/accept", `{}`)
	m := u.master(id)
	if ex, _ := m["exdates"].([]any); len(ex) != 1 || ex[0].(jm)["dateTime"] != "2026-11-27T15:00:00" {
		t.Errorf("exdates = %v, want the cancelled occurrence", m["exdates"])
	}
}
