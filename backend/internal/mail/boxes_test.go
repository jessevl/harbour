// @file boxes_test.go
// @description Tests the listings: the Inbox's order and cursor paging, the Inbox without Updates and its Updates row, Updates alone, the other boxes, a folder's threads, the thread row's who line and findings line, a thread's detail, and unknown senders.
package mail

import (
	"fmt"
	"testing"
	"time"
)

func TestWhoLineAndFindingsLine(t *testing.T) {
	koos := PersonRef{Name: "Koos Bakker", Address: "koos@x.test"}
	you := PersonRef{Name: "Jelle", Address: "jelle@x.test", Me: true}
	mila := PersonRef{Name: "Mila", Address: "mila@x.test"}
	if got := whoLine([]PersonRef{koos, you, mila}); got != "Koos, you, Mila" {
		t.Errorf("who = %q", got)
	}
	if got := whoLine([]PersonRef{koos, you, mila, {Name: "A B", Address: "a@x"}, {Name: "C", Address: "c@x"}}); got != "Koos, you, Mila +2" {
		t.Errorf("who = %q", got)
	}
	if got := whoLine([]PersonRef{{Name: "", Address: "info@school.test"}}); got != "info" {
		t.Errorf("who = %q", got)
	}
	if got := whoLine([]PersonRef{{Name: "De Rozenhoek school", Address: "info@rozenhoek.example"}}); got != "De Rozenhoek school" {
		t.Errorf("a sender on their own keeps the whole name: %q", got)
	}
	if got := whoLine([]PersonRef{{Name: "De Rozenhoek school", Address: "info@r.test"}, you}); got != "De, you" {
		t.Errorf("who = %q", got)
	}
	for _, c := range []struct {
		offered, accepted int
		kinds             []string
		want              string
	}{
		{3, 0, []string{"event"}, "3 found: an event"},
		{1, 1, []string{"event"}, "Added to the calendar · 1 left to decide"},
		{0, 2, nil, "Added to the calendar"},
		{0, 0, nil, ""},
	} {
		if got := findingsLine(c.offered, c.accepted, c.kinds); got != c.want {
			t.Errorf("line(%d,%d) = %q, want %q", c.offered, c.accepted, got, c.want)
		}
	}
}

func TestInboxListingOrderPagingAndChips(t *testing.T) {
	h := newHarness(t, Config{Poll: time.Hour})
	base := time.Now().Add(-10 * time.Hour)
	for i := 0; i < 7; i++ {
		h.deliver(mailSpec{from: fmt.Sprintf("p%d@x.test", i), subject: fmt.Sprintf("Mail %d", i), id: fmt.Sprintf("p%d@x.test", i), date: base.Add(time.Duration(i) * time.Hour)})
	}
	h.deliver(mailSpec{from: "news@x.test", subject: "Nieuwsbrief", id: "n@x.test", headers: map[string]string{"List-Id": "<nieuws.x>"}})
	h.start()
	h.waitIndexed(8)
	h.eventually(3*time.Second, "the Inbox", func() bool {
		n := 0
		_ = h.app.DB().NewQuery("SELECT COUNT(*) FROM mail_threads WHERE inbox = TRUE").Row(&n)
		return n == 8
	})
	p := h.adminP()
	all := listOpts{chip: ChipAll, limit: 3}
	l, err := h.svc.ListBox(p, "inbox", all)
	if err != nil || len(l.Threads) != 3 || l.Threads[0].Subject != "Nieuwsbrief" || l.Threads[2].Subject != "Mail 5" || l.Next == "" || l.Box != "inbox" || l.Chip != ChipAll {
		t.Fatalf("first page: %v next %q (%v)", subjects(l), l.Next, err)
	}
	all.before = l.Next
	l2, _ := h.svc.ListBox(p, "inbox", all)
	if subjectsOf(l2) != "Mail 4,Mail 3,Mail 2" || l2.Next == "" {
		t.Errorf("second page: %v next %q", subjects(l2), l2.Next)
	}
	all.before = l2.Next
	l3, _ := h.svc.ListBox(p, "inbox", all)
	if subjectsOf(l3) != "Mail 1,Mail 0" || l3.Next != "" {
		t.Errorf("last page: %v next %q", subjects(l3), l3.Next)
	}
	if up, _ := h.svc.ListBox(p, "inbox", listOpts{chip: ChipUpdates, limit: 50}); subjectsOf(up) != "Nieuwsbrief" {
		t.Errorf("updates: %v", subjects(up))
	}
	// The Inbox without Updates carries, on its first page, what its one Updates row says.
	in, _ := h.svc.ListBox(p, "inbox", listOpts{chip: ChipInbox, limit: 50})
	if subjectsOf(in) != "Mail 6,Mail 5,Mail 4,Mail 3,Mail 2,Mail 1,Mail 0" || in.Chip != ChipInbox {
		t.Errorf("inbox: %v", subjects(in))
	}
	if u := in.Updates; u == nil || u.Count != 1 || u.Unread != 1 || len(u.Threads) != 1 || u.Threads[0].Subject != "Nieuwsbrief" {
		t.Errorf("the Updates row: %+v", in.Updates)
	}
	if more, _ := h.svc.ListBox(p, "inbox", listOpts{chip: ChipInbox, limit: 3, before: "2099-01-01T00:00:00.000Z~zzz"}); more.Updates != nil {
		t.Error("a later page says what is under Updates")
	}
	if up, _ := h.svc.ListBox(p, "inbox", listOpts{chip: ChipUpdates, limit: 50}); up.Updates != nil {
		t.Error("the Updates listing has an Updates row")
	}
	if _, err := h.svc.ListBox(p, "needs-you", listOpts{chip: ChipAll, limit: 5}); err == nil {
		t.Error("an unknown box was listed")
	}
	for _, box := range []string{"sent", "archive", "spam", "trash"} {
		if l, err := h.svc.ListBox(p, box, listOpts{chip: ChipAll, limit: 5}); err != nil || len(l.Threads) != 0 || l.Chip != "" {
			t.Errorf("%s: %v %+v", box, err, l)
		}
	}
	// A folder's threads.
	inbox, _ := h.svc.inboxFolder(h.acc.Id)
	fl, err := h.svc.ListFolder(p, inbox.Id, listOpts{limit: 100})
	if err != nil || len(fl.Threads) != 8 {
		t.Errorf("folder list: %d (%v)", len(fl.Threads), err)
	}
	if _, err := h.svc.ListFolder(h.person(h.mila), inbox.Id, listOpts{limit: 5}); err == nil {
		t.Error("Mila listed Jelle's folder")
	}
}

func subjects(l ThreadList) []string {
	var out []string
	for _, t := range l.Threads {
		out = append(out, t.Subject)
	}
	return out
}

func subjectsOf(l ThreadList) string {
	s := ""
	for i, x := range subjects(l) {
		if i > 0 {
			s += ","
		}
		s += x
	}
	return s
}

func TestThreadDetailWhoAndMessages(t *testing.T) {
	h := newHarness(t, Config{Poll: time.Hour})
	now := time.Now()
	h.deliver(mailSpec{from: "koos@bakker.test", fromName: "Koos Bakker", subject: "Car pool", id: "c1@x.test", date: now.Add(-3 * time.Hour), body: "Can you drive on the 11th?"})
	h.start()
	h.waitIndexed(1)
	th := h.threadBySubject("Car pool")
	// Jelle's own reply sits in Sent and in the thread.
	h.box.Deliver("Sent", rawMail(mailSpec{from: "jelle@mail.test", fromName: "Jelle", to: "koos@bakker.test", subject: "Re: Car pool", id: "c2@x.test", inReplyTo: "c1@x.test", refs: "c1@x.test", date: now.Add(-2 * time.Hour)}), mailsrcFlagsSeen())
	h.svc.SyncNow(h.acc.Id)
	h.eventually(3*time.Second, "the reply", func() bool { return h.count("mail_messages") == 2 })
	d, err := h.svc.GetThread(h.adminP(), th.Id)
	if err != nil {
		t.Fatal(err)
	}
	if d.Thread.Who != "Koos, you" || d.Thread.Count != 2 || len(d.Messages) != 2 || d.Messages[0].From.Address != "koos@bakker.test" || !d.Messages[1].From.Me {
		t.Errorf("who %q count %d messages %+v", d.Thread.Who, d.Thread.Count, d.Messages)
	}
	if d.Messages[0].Date >= d.Messages[1].Date {
		t.Error("messages are not oldest first")
	}
	if d.Messages[1].Folder != "sent" || d.Messages[0].Folder != "inbox" {
		t.Errorf("folders = %s, %s", d.Messages[0].Folder, d.Messages[1].Folder)
	}
	if d.Thread.Chip != "" || !d.Thread.Inbox {
		t.Errorf("chip %q inbox %v: the person's own reply never changes the chip", d.Thread.Chip, d.Thread.Inbox)
	}
	if _, err := h.svc.GetThread(h.person(h.mila), th.Id); err == nil {
		t.Error("Mila read Jelle's thread")
	}
	if _, err := h.svc.GetThread(h.person(h.nina), th.Id); err == nil {
		t.Error("a kid read a thread")
	}
}

func TestUnknownSenders(t *testing.T) {
	h := newHarness(t, Config{Poll: time.Hour})
	for i := 0; i < 3; i++ {
		h.deliver(mailSpec{from: "newbie@x.test", fromName: "New Person", subject: fmt.Sprintf("Hi %d", i), id: fmt.Sprintf("a%d@x.test", i)})
	}
	h.deliver(mailSpec{from: "known@x.test", subject: "Known", id: "k@x.test"})
	h.deliver(mailSpec{from: "noreply@x.test", subject: "Robot", id: "r@x.test"})
	h.cards["known@x.test"] = &SenderCard{UID: "urn:uuid:k"}
	h.start()
	h.waitIndexed(5)
	list, err := h.svc.UnknownSenders(h.adminP(), 10)
	if err != nil || len(list) != 1 || list[0].Address != "newbie@x.test" || list[0].Messages != 3 || list[0].Name != "New Person" {
		t.Errorf("unknown senders = %+v (%v)", list, err)
	}
	if list, _ := h.svc.UnknownSenders(h.person(h.mila), 10); len(list) != 0 {
		t.Errorf("Mila has no mail account yet sees %+v", list)
	}
}
