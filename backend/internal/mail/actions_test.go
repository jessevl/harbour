// @file actions_test.go
// @description Tests the thread and message actions against the in-memory provider: Archive and its Undo, mute, the chip by hand with "Always for this sender", a thread moved to a folder, Spam and back, the star and read state, flags, move and trash. Each is applied at the provider first (asserted on the box) and a refusing provider answers a ProviderError with nothing changed in the index.
package mail

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"ganigeorgiev.com/pocketbase/pocketbase/core"

	"harbour/internal/household"
	"harbour/internal/mailsrc"
)

func (h *harness) startWith(subjects ...string) {
	h.t.Helper()
	for _, s := range subjects {
		h.deliver(mailSpec{from: strings.ToLower(strings.ReplaceAll(s, " ", "")) + "@x.test", subject: s, id: strings.ReplaceAll(s, " ", "") + "@x.test"})
	}
	h.start()
	h.waitState("ok")
	h.waitIndexed(len(subjects))
	h.eventually(5*time.Second, "every thread to be in the Inbox", func() bool {
		n := 0
		_ = h.app.DB().NewQuery("SELECT COUNT(*) FROM mail_threads WHERE inbox = TRUE").Row(&n)
		return n == len(subjects)
	})
}

func (h *harness) adminP() *household.Person { return h.person(h.jelle) }

func isProviderErr(err error) bool {
	var pe *ProviderError
	return errors.As(err, &pe)
}

func TestArchiveAndUnarchive(t *testing.T) {
	h := newHarness(t, Config{Poll: time.Hour})
	h.startWith("Plans", "Other")
	th := h.threadBySubject("Plans")
	if !th.GetBool("inbox") {
		t.Fatal("the thread is not in the Inbox")
	}
	v, err := h.svc.SetArchived(context.Background(), h.adminP(), th.Id, true)
	if err != nil {
		t.Fatal(err)
	}
	if v.Inbox || h.box.Count("INBOX") != 1 || h.box.Count("Archive") != 1 {
		t.Errorf("inbox %v, provider inbox %d, archive %d", v.Inbox, h.box.Count("INBOX"), h.box.Count("Archive"))
	}
	if m := h.message("Plans"); m.GetString("folder") == "" {
		t.Error("the message row lost its folder")
	} else if fr, _ := h.app.FindRecordById("mail_folders", m.GetString("folder")); fr.GetString("role") != "archive" {
		t.Errorf("the row is in %s", fr.GetString("role"))
	}
	list, err := h.svc.ListBox(h.adminP(), "archive", listOpts{chip: ChipAll, limit: 50})
	if err != nil || len(list.Threads) != 1 || list.Threads[0].ID != th.Id {
		t.Fatalf("archive box = %+v %v", list.Threads, err)
	}
	if inbox, _ := h.svc.ListBox(h.adminP(), "inbox", listOpts{chip: ChipAll, limit: 50}); len(inbox.Threads) != 1 {
		t.Errorf("the Inbox lists %d threads, want the one left", len(inbox.Threads))
	}
	if v, err = h.svc.SetArchived(context.Background(), h.adminP(), th.Id, false); err != nil {
		t.Fatal(err)
	}
	if !v.Inbox || h.box.Count("INBOX") != 2 || h.box.Count("Archive") != 0 {
		t.Errorf("after undo: inbox %v, provider inbox %d, archive %d", v.Inbox, h.box.Count("INBOX"), h.box.Count("Archive"))
	}
}

func TestArchiveRefusedByTheProviderChangesNothing(t *testing.T) {
	h := newHarness(t, Config{Poll: time.Hour})
	h.startWith("Plans")
	th := h.threadBySubject("Plans")
	h.box.SetFailing(errors.New("quota exceeded"))
	_, err := h.svc.SetArchived(context.Background(), h.adminP(), th.Id, true)
	h.box.SetFailing(nil)
	var pe *ProviderError
	if !errors.As(err, &pe) || !strings.Contains(pe.Detail, "quota exceeded") {
		t.Fatalf("err = %v, want a ProviderError with the provider's words", err)
	}
	if !h.threadBySubject("Plans").GetBool("inbox") {
		t.Error("the thread left the Inbox after a refused Archive")
	}
	if h.box.Count("INBOX") != 1 {
		t.Error("the message left the Inbox")
	}
}

func TestArchiveCreatesAnArchiveFolderWhenThereIsNone(t *testing.T) {
	h := newHarness(t, Config{Poll: time.Hour})
	h.startWith("Plans")
	arch, _ := h.svc.roleFolder(h.acc.Id, "archive")
	if err := h.app.Delete(arch); err != nil {
		t.Fatal(err)
	}
	h.box.Expunge("Archive") // the folder stays at the provider; only its row is gone
	if _, err := h.svc.SetArchived(context.Background(), h.adminP(), h.threadBySubject("Plans").Id, true); err != nil {
		t.Fatal(err)
	}
	if h.box.Count("Archive") != 1 {
		t.Errorf("archive holds %d", h.box.Count("Archive"))
	}
}

func TestMute(t *testing.T) {
	h := newHarness(t, Config{Poll: time.Hour})
	h.startWith("Plans")
	ctx, p := context.Background(), h.adminP()
	th := h.threadBySubject("Plans")
	v, err := h.svc.Mute(ctx, p, th.Id, true)
	if err != nil || v.Chip != ChipUpdates || !v.Muted {
		t.Fatalf("mute: %+v %v", v, err)
	}
	if v, _ = h.svc.Mute(ctx, p, th.Id, false); v.Chip != "" {
		t.Errorf("unmute: chip %s", v.Chip)
	}
	// Another adult reads and acts on nothing of Jelle's own account (only the Home mailbox is open to every adult).
	mila := h.person(h.mila)
	if _, err := h.svc.GetThread(mila, th.Id); err == nil {
		t.Error("Mila reads Jelle's thread")
	}
	if _, err := h.svc.Mute(ctx, mila, th.Id, true); err == nil {
		t.Error("Mila muted Jelle's thread")
	}
}

func TestChipByHandHoldsUntilANewerMessageAndAlwaysMakesARule(t *testing.T) {
	h := newHarness(t, Config{Poll: time.Hour})
	h.startWith("Club news")
	ctx, p := context.Background(), h.adminP()
	th := h.threadBySubject("Club news")
	v, err := h.svc.MoveChip(ctx, p, th.Id, ChipUpdates, true)
	if err != nil || v.Chip != ChipUpdates || !v.ChipManual {
		t.Fatalf("move: %+v %v", v, err)
	}
	rules, _ := h.svc.ListRules(p)
	if len(rules) != 2 || rules[0].Builtin != "" || rules[0].Action.Chip != ChipUpdates || len(rules[0].Match.From) != 1 || rules[0].Match.From[0] != "clubnews@x.test" {
		t.Fatalf("always made %+v, want an ordinary rule first, before the built-in one", rules)
	}
	if rules[1].Builtin != BuiltinUpdates {
		t.Errorf("built-in rules = %+v", rules[1:])
	}
	// A newer message from someone else ends the move by hand; the rule still says Updates for clubnews only.
	h.deliver(mailSpec{from: "wil@example.org", subject: "Re: Club news", body: "Can you come?", id: "r1@x.test", inReplyTo: "Clubnews@x.test", refs: "Clubnews@x.test"})
	h.eventually(3*time.Second, "the reply", func() bool { return h.count("mail_messages") == 2 })
	h.eventually(3*time.Second, "the thread to leave Updates", func() bool {
		t := h.threadBySubject("Club news")
		return !t.GetBool("manualChip") && t.GetString("chip") == ""
	})
	if _, err := h.svc.MoveChip(ctx, p, th.Id, "bogus", false); err == nil {
		t.Error("a bogus chip was accepted")
	}
	// "all" (the Inbox) by hand keeps the thread in the Inbox, even where a rule would say otherwise.
	h.deliver(mailSpec{from: "clubnews@x.test", subject: "Club news 2", id: "cn2@x.test"})
	h.eventually(3*time.Second, "the second club mail", func() bool { return h.count("mail_messages") == 3 })
	h.eventually(3*time.Second, "the rule to sort it", func() bool { return h.threadBySubject("Club news 2").GetString("chip") == ChipUpdates })
	if v, err = h.svc.MoveChip(ctx, p, h.threadBySubject("Club news 2").Id, ChipAll, false); err != nil || v.Chip != "" {
		t.Errorf("move to all: %+v %v", v, err)
	}
}

func TestMoveThreadToAFolderLeavesTheInbox(t *testing.T) {
	h := newHarness(t, Config{Poll: time.Hour})
	h.startWith("Plans", "Other")
	ctx, p := context.Background(), h.adminP()
	kept := h.makeFolder("Kept")
	th := h.threadBySubject("Plans")
	v, err := h.svc.MoveThread(ctx, p, th.Id, kept.Id, "")
	if err != nil || v.Inbox {
		t.Fatalf("move = %+v %v", v, err)
	}
	if h.box.Count("Kept") != 1 || h.box.Count("INBOX") != 1 {
		t.Errorf("provider: kept %d, inbox %d", h.box.Count("Kept"), h.box.Count("INBOX"))
	}
	inbox, _ := h.svc.ListBox(p, "inbox", listOpts{chip: ChipAll, limit: 50})
	for _, r := range inbox.Threads {
		if r.ID == th.Id {
			t.Error("the moved thread is still in the Inbox")
		}
	}
	if l, _ := h.svc.ListFolder(p, kept.Id, listOpts{limit: 50}); len(l.Threads) != 1 || l.Threads[0].ID != th.Id {
		t.Errorf("the folder lists %+v", l.Threads)
	}
	// Spam, and back to the Inbox.
	if v, err = h.svc.MoveThread(ctx, p, h.threadBySubject("Other").Id, "", "spam"); err != nil || v.Inbox || h.box.Count("Junk") != 1 {
		t.Errorf("spam: %+v %v junk %d", v, err, h.box.Count("Junk"))
	}
	if v, err = h.svc.MoveThread(ctx, p, th.Id, "", "inbox"); err != nil || !v.Inbox || h.box.Count("Kept") != 0 {
		t.Errorf("back to the Inbox: %+v %v", v, err)
	}
	if _, err := h.svc.MoveThread(ctx, p, th.Id, "", "nowhere"); err == nil {
		t.Error("a move to nowhere was accepted")
	}
	if _, err := h.svc.MoveThread(ctx, h.person(h.mila), th.Id, kept.Id, ""); err == nil {
		t.Error("Mila moved Jelle's thread")
	}
}

func TestThreadStarAndReadState(t *testing.T) {
	h := newHarness(t, Config{Poll: time.Hour})
	h.startWith("Plans")
	ctx, p := context.Background(), h.adminP()
	th := h.threadBySubject("Plans")
	yes, no := true, false
	v, err := h.svc.SetThreadFlags(ctx, p, th.Id, nil, &yes)
	if err != nil || !v.Flagged {
		t.Fatalf("star: %+v %v", v, err)
	}
	m := h.message("Plans")
	if f, _ := h.box.Flags("INBOX", m.GetString("providerId")); !f.Flagged {
		t.Error("the star is not at the provider")
	}
	if v, err = h.svc.SetThreadFlags(ctx, p, th.Id, &yes, &no); err != nil || v.Flagged || v.Unread {
		t.Fatalf("read and unstar: %+v %v", v, err)
	}
	if f, _ := h.box.Flags("INBOX", m.GetString("providerId")); f.Flagged || !f.Seen {
		t.Errorf("provider flags = %+v", f)
	}
	if v, err = h.svc.SetThreadFlags(ctx, p, th.Id, &no, nil); err != nil || !v.Unread {
		t.Fatalf("unread: %+v %v", v, err)
	}
	if f, _ := h.box.Flags("INBOX", m.GetString("providerId")); f.Seen {
		t.Error("unread did not reach the provider")
	}
	h.box.SetFailing(errors.New("read only"))
	_, err = h.svc.SetThreadFlags(ctx, p, th.Id, &yes, nil)
	h.box.SetFailing(nil)
	if !isProviderErr(err) || h.message("Plans").GetBool("seen") {
		t.Errorf("a refused flag: %v, seen %v", err, h.message("Plans").GetBool("seen"))
	}
	if _, err := h.svc.SetThreadFlags(ctx, p, th.Id, nil, nil); err == nil {
		t.Error("an empty request was accepted")
	}
}

// makeFolder makes a folder at the provider and lists it in the index, indexed.
func (h *harness) makeFolder(name string) *core.Record {
	h.t.Helper()
	ctx := context.Background()
	err := h.svc.withSource(ctx, h.acc, func(src mailsrc.Source) error {
		if _, err := src.CreateFolder(ctx, name, ""); err != nil {
			return err
		}
		fs, err := src.Folders(ctx)
		if err != nil {
			return err
		}
		return upsertFolders(h.app, h.acc.Id, fs)
	})
	if err != nil {
		h.t.Fatal(err)
	}
	f, err := h.svc.folderNamed(h.acc.Id, name)
	if err != nil {
		h.t.Fatal(err)
	}
	f.Set("indexed", true)
	if err := h.app.Save(f); err != nil {
		h.t.Fatal(err)
	}
	return f
}

func TestFlagsAreSetAtTheProviderFirst(t *testing.T) {
	h := newHarness(t, Config{Poll: time.Hour})
	h.startWith("Plans")
	ctx, p := context.Background(), h.adminP()
	m := h.message("Plans")
	yes := true
	if err := h.svc.SetFlags(ctx, p, []string{m.Id}, &yes, &yes); err != nil {
		t.Fatal(err)
	}
	if f, _ := h.box.Flags("INBOX", m.GetString("providerId")); !f.Seen || !f.Flagged {
		t.Errorf("provider flags = %+v", f)
	}
	if m = h.message("Plans"); !m.GetBool("seen") || !m.GetBool("flagged") {
		t.Error("the index does not show the flags")
	}
	no := false
	h.box.SetFailing(errors.New("read only"))
	err := h.svc.SetFlags(ctx, p, []string{m.Id}, &no, nil)
	h.box.SetFailing(nil)
	if !isProviderErr(err) {
		t.Fatalf("err = %v", err)
	}
	if !h.message("Plans").GetBool("seen") {
		t.Error("the index changed although the provider refused")
	}
	if err := h.svc.SetFlags(ctx, p, []string{m.Id}, nil, nil); err == nil {
		t.Error("an empty request was accepted")
	}
	if err := h.svc.SetFlags(ctx, h.person(h.mila), []string{m.Id}, &no, nil); err == nil {
		t.Error("Mila changed flags on Jelle's mail")
	}
}

func TestMoveAndTrash(t *testing.T) {
	h := newHarness(t, Config{Poll: time.Hour})
	h.startWith("Plans", "Other")
	ctx, p := context.Background(), h.adminP()
	m := h.message("Plans")
	junk, _ := h.svc.roleFolder(h.acc.Id, "junk")
	if err := h.svc.MoveMessages(ctx, p, []string{m.Id}, junk.Id); err != nil {
		t.Fatal(err)
	}
	if h.box.Count("Junk") != 1 || h.box.Count("INBOX") != 1 {
		t.Errorf("junk %d inbox %d", h.box.Count("Junk"), h.box.Count("INBOX"))
	}
	if err := h.svc.MoveMessages(ctx, p, []string{m.Id}, "nofolder"); err == nil {
		t.Error("moved to a folder that does not exist")
	}
	// Trash moves; trash again deletes for good.
	o := h.message("Other")
	if err := h.svc.Trash(ctx, p, []string{o.Id}); err != nil {
		t.Fatal(err)
	}
	if h.box.Count("Trash") != 1 {
		t.Fatalf("trash holds %d", h.box.Count("Trash"))
	}
	o = h.message("Other")
	if err := h.svc.Trash(ctx, p, []string{o.Id}); err != nil {
		t.Fatal(err)
	}
	if h.box.Count("Trash") != 0 {
		t.Errorf("trash holds %d after a second trash", h.box.Count("Trash"))
	}
	if _, err := h.app.FindFirstRecordByFilter("mail_messages", "subject = 'Other'"); err == nil {
		t.Error("the deleted message is still indexed")
	}
	h.box.SetFailing(errors.New("down"))
	err := h.svc.MoveMessages(ctx, p, []string{h.message("Plans").Id}, mustInbox(t, h).Id)
	h.box.SetFailing(nil)
	if !isProviderErr(err) {
		t.Errorf("err = %v", err)
	}
	if fr, _ := h.app.FindRecordById("mail_folders", h.message("Plans").GetString("folder")); fr.GetString("role") != "junk" {
		t.Error("the row moved although the provider refused")
	}
}

func mustInbox(t *testing.T, h *harness) *core.Record {
	t.Helper()
	f, err := h.svc.inboxFolder(h.acc.Id)
	if err != nil {
		t.Fatal(err)
	}
	return f
}

// A thread of the person's own mail only (its row is in the Sent box) really moves to Trash, and back; a reply in a
// conversation from the Inbox still stays in Sent when the conversation is trashed.
func TestMoveThreadOfSentMailToTrashAndBack(t *testing.T) {
	h := newHarness(t, Config{Poll: time.Hour})
	h.startWith("Plans")
	ctx, p := context.Background(), h.adminP()
	now := time.Now()
	h.box.Deliver("Sent", rawMail(mailSpec{from: "jelle@mail.test", fromName: "Jelle", to: "koos@bakker.test", subject: "Hello Koos", id: "s1@x.test", date: now.Add(-time.Hour)}), mailsrcFlagsSeen())
	h.box.Deliver("Sent", rawMail(mailSpec{from: "jelle@mail.test", fromName: "Jelle", to: "x@x.test", subject: "Re: Plans", id: "s2@x.test", inReplyTo: "plans@x.test", refs: "plans@x.test", date: now.Add(-time.Minute)}), mailsrcFlagsSeen())
	h.svc.SyncNow(h.acc.Id)
	h.eventually(3*time.Second, "both sent mails", func() bool { return h.count("mail_messages") == 3 })
	sent := h.threadBySubject("Hello Koos")

	v, err := h.svc.MoveThread(ctx, p, sent.Id, "", "trash")
	if err != nil {
		t.Fatal(err)
	}
	if h.box.Count("Trash") != 1 || h.box.Count("Sent") != 1 {
		t.Fatalf("provider: trash %d, sent %d (the sent mail did not move)", h.box.Count("Trash"), h.box.Count("Sent"))
	}
	if list, err := h.svc.ListBox(p, "sent", listOpts{chip: ChipAll, limit: 50}); err != nil || len(list.Threads) != 1 {
		t.Errorf("Sent still lists %d threads (%v), the view says %+v", len(list.Threads), err, v)
	}
	if list, err := h.svc.ListBox(p, "trash", listOpts{chip: ChipAll, limit: 50}); err != nil || len(list.Threads) != 1 || list.Threads[0].ID != sent.Id {
		t.Errorf("Trash lists %+v (%v)", list.Threads, err)
	}
	// Undo puts it back in Sent.
	sentFolder, _ := h.svc.roleFolder(h.acc.Id, mailsrc.RoleSent)
	if _, err := h.svc.MoveThread(ctx, p, sent.Id, sentFolder.Id, ""); err != nil || h.box.Count("Trash") != 0 || h.box.Count("Sent") != 2 {
		t.Errorf("undo: %v, trash %d, sent %d", err, h.box.Count("Trash"), h.box.Count("Sent"))
	}
	// The conversation from the Inbox goes to Trash without its reply in Sent.
	if _, err := h.svc.MoveThread(ctx, p, h.threadBySubject("Plans").Id, "", "trash"); err != nil || h.box.Count("Trash") != 1 || h.box.Count("Sent") != 2 {
		t.Errorf("mixed thread: %v, trash %d, sent %d", err, h.box.Count("Trash"), h.box.Count("Sent"))
	}
}

// A provider that refuses the move says so (a 502) and the thread stays where it is.
func TestMoveThreadOfSentMailRefusedByTheProvider(t *testing.T) {
	h := newHarness(t, Config{Poll: time.Hour})
	h.startWith("Plans")
	h.box.Deliver("Sent", rawMail(mailSpec{from: "jelle@mail.test", fromName: "Jelle", to: "koos@bakker.test", subject: "Hello Koos", id: "s1@x.test"}), mailsrcFlagsSeen())
	h.svc.SyncNow(h.acc.Id)
	h.eventually(3*time.Second, "the sent mail", func() bool { return h.count("mail_messages") == 2 })
	h.box.SetFailing(errors.New("refused"))
	_, err := h.svc.MoveThread(context.Background(), h.adminP(), h.threadBySubject("Hello Koos").Id, "", "trash")
	h.box.SetFailing(nil)
	if !isProviderErr(err) {
		t.Fatalf("err = %v, want a provider error", err)
	}
	if h.box.Count("Sent") != 1 || h.box.Count("Trash") != 0 {
		t.Errorf("sent %d, trash %d", h.box.Count("Sent"), h.box.Count("Trash"))
	}
}
