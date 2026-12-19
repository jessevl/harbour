// @file ai_backup_test.go
// @description Tests that what Compass wrote about mail (`mail_ai`) is in PocketBase's backups and survives a
// restore: the archive holds the sealed rows and the key that opens them; a Harbour restored
// from it shows the gist, quick replies, recipe and Updates line without asking Compass again; a restored row of an old
// version is made again as it would be without a restore (an Updates line at once, a gist when its body is back).
// Used by: go test.
package mail

import (
	"archive/zip"
	"bytes"
	"context"
	"encoding/json"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
	"ganigeorgiev.com/pocketbase/pocketbase/tests"

	"harbour/internal/compass/compasstest"
	"harbour/internal/mailsrc/memsrc"
)

func TestBackupKeepsWhatCompassWroteAndARestoreDoesNotAskAgain(t *testing.T) {
	a := newHarness(t, Config{})
	now := time.Now()
	a.deliver(mailSpec{from: "koos@example.com", fromName: "Koos", subject: "Car pool", id: "c1@x", date: now.Add(-4 * time.Hour), body: "Who drives on Wednesday?"})
	a.deliver(mailSpec{from: "mila@example.com", fromName: "Mila", subject: "Re: Car pool", id: "c2@x", inReplyTo: "c1@x", refs: "c1@x", date: now.Add(-3 * time.Hour), body: "Not me."})
	a.deliver(mailSpec{from: "anna@example.com", fromName: "Anna", subject: "Re: Car pool", id: "c3@x", inReplyTo: "c2@x", refs: "c1@x c2@x", date: now.Add(-2 * time.Hour), body: "Nor me."})
	a.deliver(mailSpec{from: "koos@example.com", fromName: "Koos", subject: "Re: Car pool", id: "c4@x", inReplyTo: "c3@x", refs: "c1@x c2@x c3@x", date: now.Add(-1 * time.Hour), body: "Jelle, could you drive on Wednesday? Let me know."})
	a.deliver(mailSpec{from: "oma@example.com", fromName: "Oma", subject: "The soup", date: now.Add(-30 * time.Minute), body: "Here it is.\n\nIngredients\n1 pumpkin\n1 onion\n2 tbsp oil\n\nMethod\nCook and blend."})
	a.deliver(mailSpec{from: "news@shop.example", fromName: "Shop", subject: "December news", date: now.Add(-20 * time.Minute), headers: map[string]string{"List-Id": "<news.shop.example>"}, body: "We open longer in December, and there is a sale."})
	a.start()
	a.waitIndexed(6)
	carPool, soup, news := a.threadBySubject("Car pool").Id, a.threadBySubject("The soup").Id, a.threadBySubject("December news").Id
	carPoolIDs, _ := a.svc.aiMessageIDs(carPool)
	a.eventually(10*time.Second, "the newest bodies in the cache", func() bool {
		return a.svc.cache.Has(carPoolIDs[len(carPoolIDs)-1]) && a.svc.cache.Has(a.message("The soup").Id)
	})
	withCompass(t, a) // the worker is not running: the test turns it by hand
	a.svc.aiw.sweepRecent()
	a.svc.aiw.drain(context.Background())
	for _, kind := range []string{"gist", "replies", "recipe", "line"} {
		if !hasAIRow(a.app, kind, aiOK) {
			t.Fatalf("before the backup there is no %s", kind)
		}
	}

	if err := a.app.CreateBackup(context.Background(), "ai.zip"); err != nil {
		t.Fatal(err)
	}
	b := restoredHarness(t, a, filepath.Join(a.app.DataDir(), "backups", "ai.zip"))

	// Every row came back as it was, still sealed.
	if got, want := aiDump(t, b.app), aiDump(t, a.app); got != want || want == "" {
		t.Fatalf("mail_ai after the restore:\n%s\nwant:\n%s", got, want)
	}
	for _, r := range b.aiRows("gist") {
		if bytes.Contains(r.Output, []byte("Koos asks")) {
			t.Error("the restored gist is in the clear")
		}
	}

	// An old version among them: the Updates line was written for an earlier newest mail, the gist in an earlier form.
	ids, _ := b.svc.aiMessageIDs(carPool)
	mustExec(t, b.app, "UPDATE mail_ai SET version = '2000-01-01 00:00:00.000Z' WHERE kind = 'line'")
	mustExec(t, b.app, "UPDATE mail_ai SET version = {:v} WHERE key = {:k}", dbx.Params{"v": shortHash(append([]string{"gist-v1"}, ids...)...), "k": "gist:" + carPool})

	// What the first start after a restore does: the ledger of the cache left out of the backup is cleared, then the
	// worker sweeps recent threads with nothing settled.
	if err := b.svc.cache.Sweep(); err != nil {
		t.Fatal(err)
	}
	if b.count("mail_cache") != 0 {
		t.Fatal("the restored cache ledger was not cleared")
	}
	f := withCompass(t, b)
	f.Answer("mail_line", func(json.RawMessage) compasstest.Answer {
		return compasstest.Answer{Output: map[string]any{"line": "Longer hours and a sale"}}
	})
	b.svc.aiw.sweepRecent()
	b.svc.aiw.drain(context.Background())
	if got := f.Order(); len(got) != 1 || got[0] != "mail_line" {
		t.Errorf("after the restore Compass was asked %v; only the line of an old version is made again", got)
	}

	jelle := b.person(a.jelle)
	d, err := b.svc.GetThread(jelle, carPool)
	if err != nil {
		t.Fatal(err)
	}
	if d.AI == nil || d.AI.Replies == nil || d.AI.Replies.Replies[0] != "Yes, I can drive" || d.AI.Replies.Model != "Fake-4B" {
		t.Errorf("the restored quick replies: %+v", d.AI)
	} else if d.AI.Gist != nil {
		t.Errorf("a gist of an old version shows: %+v", d.AI.Gist)
	}
	if sd, err := b.svc.GetThread(jelle, soup); err != nil || sd.AI == nil || sd.AI.Recipe == nil || sd.AI.Recipe.Title != "Pumpkin soup" {
		t.Errorf("the restored recipe: %+v (%v)", sd.AI, err)
	}
	l, err := b.svc.ListBox(jelle, "inbox", listOpts{chip: ChipUpdates, limit: 20})
	if err != nil || len(l.Threads) != 1 || l.Threads[0].ID != news || l.Threads[0].AILine == nil || l.Threads[0].AILine.Text != "Longer hours and a sale" {
		t.Errorf("the Updates line after the restore: %+v (%v)", l.Threads, err)
	}

	// The gist of an old version is made again once its newest body is back (here: the thread opened and read), as
	// without a restore; the replies to the same mail are not asked again.
	newest := d.Messages[len(d.Messages)-1].ID
	if _, err := b.svc.MessageRaw(context.Background(), mustRecord(t, b.app, newest)); err != nil {
		t.Fatal(err)
	}
	if _, err := b.svc.GetThread(jelle, carPool); err != nil {
		t.Fatal(err)
	}
	b.svc.aiw.drain(context.Background())
	if f.Calls("thread_gist") != 1 || f.Calls("quick_replies") != 0 || f.Calls("recipe") != 0 {
		t.Errorf("after reading the thread: %v; want one new gist and nothing else", f.Order())
	}
	if d, err := b.svc.GetThread(jelle, carPool); err != nil || d.AI == nil || d.AI.Gist == nil || !strings.HasSuffix(d.AI.Gist.Text, "++++") {
		t.Errorf("the new gist: %+v (%v)", d.AI, err)
	}
}

// restoredHarness is what restoring a backup gives: the archive unzipped into an empty data directory and Harbour
// started on it, over the same provider. Its worker is not running; the test turns it by hand.
func restoredHarness(t *testing.T, a *harness, archive string) *harness {
	t.Helper()
	dir := t.TempDir()
	unzip(t, archive, dir)
	for _, want := range []string{"data.db", "secret.key"} {
		if _, err := os.Stat(filepath.Join(dir, want)); err != nil {
			t.Fatalf("the backup lacks %s", want)
		}
	}
	app, err := tests.NewTestAppWithConfig(core.BaseAppConfig{DataDir: dir, EncryptionEnv: "pb_test_env"})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(app.Cleanup)
	b := &harness{t: t, app: app, box: a.box, cards: MapCards{}, jelle: a.jelle, mila: a.mila, nina: a.nina}
	b.svc = New(app, Deps{Dial: memsrc.Dialers(a.box), Cards: b.cards})
	t.Cleanup(b.svc.pub.stop)
	b.svc.SetEmitter(func(string, any, func(*core.Record) bool) {})
	if b.acc, err = app.FindRecordById("mail_accounts", a.acc.Id); err != nil {
		t.Fatalf("the restored account: %v", err)
	}
	return b
}

// unzip extracts a backup archive into dir.
func unzip(t *testing.T, archive, dir string) {
	t.Helper()
	zr, err := zip.OpenReader(archive)
	if err != nil {
		t.Fatal(err)
	}
	defer zr.Close()
	for _, f := range zr.File {
		dst := filepath.Join(dir, filepath.FromSlash(f.Name))
		if !strings.HasPrefix(dst, filepath.Clean(dir)+string(os.PathSeparator)) {
			t.Fatalf("archive entry outside the directory: %s", f.Name)
		}
		if f.FileInfo().IsDir() {
			_ = os.MkdirAll(dst, 0o700)
			continue
		}
		if err := os.MkdirAll(filepath.Dir(dst), 0o700); err != nil {
			t.Fatal(err)
		}
		rc, err := f.Open()
		if err != nil {
			t.Fatal(err)
		}
		data, err := io.ReadAll(rc)
		rc.Close()
		if err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(dst, data, 0o600); err != nil {
			t.Fatal(err)
		}
	}
}

func hasAIRow(app core.App, kind, state string) bool {
	var n int
	_ = app.DB().NewQuery("SELECT COUNT(*) FROM mail_ai WHERE kind = {:k} AND state = {:s}").Bind(dbx.Params{"k": kind, "s": state}).Row(&n)
	return n > 0
}

// aiDump is every mail_ai row as text, in key order (the sealed output as its length and a prefix).
func aiDump(t *testing.T, app core.App) string {
	t.Helper()
	var rows []aiRow
	if err := app.DB().NewQuery("SELECT " + aiCols + " FROM mail_ai ORDER BY key").All(&rows); err != nil {
		t.Fatal(err)
	}
	var b strings.Builder
	for _, r := range rows {
		b.WriteString(strings.Join([]string{r.Key, r.Kind, r.Thread, r.Message, r.Version, r.State, r.Model, string(r.Output)}, "|"))
		b.WriteByte('\n')
	}
	return b.String()
}

func mustExec(t *testing.T, app core.App, sql string, params ...dbx.Params) {
	t.Helper()
	q := app.DB().NewQuery(sql)
	if len(params) > 0 {
		q = q.Bind(params[0])
	}
	if _, err := q.Execute(); err != nil {
		t.Fatal(err)
	}
}

func mustRecord(t *testing.T, app core.App, id string) *core.Record {
	t.Helper()
	r, err := app.FindRecordById("mail_messages", id)
	if err != nil {
		t.Fatal(err)
	}
	return r
}
