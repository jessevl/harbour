// @file cachetest_test.go
// @description The mail cache test: after a session that indexes, opens, searches, accepts and sends, with body markers placed after the 200-character snippet, no marker appears in the database, its write-ahead log or any file outside mailcache/, and none inside the sealed files; after DELETE /api/mail/cache the message is fetched again on opening, search (index and provider), findings and threads still answer, and nothing a person did is lost.
// Used by: go test.
package mail_test

import (
	"fmt"
	"io/fs"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"harbour/internal/mailsrc"
)

const (
	cacheBodyMarker  = "ZQXRECV-body-marker-5521"
	cacheSentMarker  = "ZQXSENT-body-marker-8830"
	cacheSearchWord  = "pannenkoeken"
	cacheFillerSpace = "Dear Jelle, this letter has a long beginning so that the snippet of two hundred characters stops long before the marker. " +
		"It talks about nothing in particular, only about the weather and the school yard and the coming week and some more filler words. "
)

// scan returns every file under the data directory that holds the marker, relative to the directory.
func scan(t *testing.T, dir string, markers ...string) map[string][]string {
	t.Helper()
	found := map[string][]string{}
	err := filepath.WalkDir(dir, func(path string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return nil
		}
		b, rerr := os.ReadFile(path)
		if rerr != nil {
			return nil
		}
		rel, _ := filepath.Rel(dir, path)
		for _, m := range markers {
			if strings.Contains(string(b), m) {
				found[rel] = append(found[rel], m)
			}
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	return found
}

func TestMailAtRestIsFoundOnlyInTheSealedCacheAndEmptyingItLosesNothing(t *testing.T) {
	c := newComposeE2E(t)
	body := cacheFillerSpace + cacheFillerSpace + "Pancake day: " + cacheSearchWord + " for everyone. Secret: " + cacheBodyMarker + ".\r\n"
	if len(body) < 400 {
		t.Fatal("the filler is too short to push the marker past the snippet")
	}
	c.boxes[0].Deliver("INBOX", []byte("From: Wil de Vries <wil@example.org>\r\nTo: jelle@harbour.test\r\nSubject: Pancake letter\r\nDate: Mon, 02 Nov 2026 09:00:00 +0100\r\nMessage-ID: <cache-1@example.org>\r\nMIME-Version: 1.0\r\nContent-Type: text/plain; charset=utf-8\r\n\r\n"+body), mailsrc.Flags{})
	msg := c.messageIDOf("Pancake letter")
	thread := c.threadOf("Pancake letter")

	// The session: open the message, search it, accept a finding, send a reply whose text holds another marker.
	opened := c.must("GET", "/api/mail/messages/"+msg+"/body?peek=1", "")
	if !strings.Contains(opened["text"].(string), cacheBodyMarker) {
		t.Fatalf("the body does not hold the marker: %v", opened["text"])
	}
	if hits := c.searchHits(cacheSearchWord); hits == 0 {
		t.Fatal("search found nothing before the cache was emptied")
	}
	sports := c.threadOf("Idris turns 8!")
	if event := kindOf(c.findings(sports, 1), "event"); event != nil {
		c.must("POST", "/api/mail/findings/"+event["id"].(string)+"/accept", "{}")
	}
	d := c.must("POST", "/api/mail/drafts", `{"kind":"reply","replyTo":"`+msg+`"}`)
	reply := cacheFillerSpace + cacheFillerSpace + cacheSentMarker
	d = c.must("PUT", "/api/mail/drafts/"+d["id"].(string), fmt.Sprintf(`{"to":[{"name":"Wil","address":"wil@example.org"}],"subject":"Re: Pancake letter","body":{"text":%q},"found":[],"version":%v}`, reply, d["version"]))
	c.mustStatus(http.StatusAccepted, "POST", "/api/mail/drafts/"+d["id"].(string)+"/send", fmt.Sprintf(`{"version":%v}`, d["version"]))
	// While the message waits in the outbox, and the draft sits sealed: no marker in the clear.
	c.pass(2 * time.Second)
	time.Sleep(200 * time.Millisecond)
	c.checkAtRest("with the message waiting in the outbox")
	c.pass(11 * time.Second)
	c.waitOutgoing(1)
	c.until("the outbox to empty", func() bool { n, _ := c.srv.App.CountRecords("outbox"); return n == 0 })
	c.until("the sent message to be indexed", func() bool {
		r, err := c.srv.App.FindFirstRecordByFilter("mail_messages", "subject = 'Re: Pancake letter' && own = TRUE")
		return err == nil && r != nil
	})
	time.Sleep(600 * time.Millisecond) // the worker caches the sent message too
	c.checkAtRest("after the session")

	// Emptying the cache loses nothing.
	files := cacheFiles(c)
	if files == 0 {
		t.Fatal("the cache holds no files, so the test proves nothing")
	}
	if code, _ := c.call("DELETE", "/api/mail/cache", ""); code != http.StatusAccepted {
		t.Fatalf("empty cache = %d", code)
	}
	// The job removes the files first and the ledger after them, so it is done when both are gone.
	c.until("the cache and its ledger to be empty", func() bool {
		n, err := c.srv.App.CountRecords("mail_cache")
		return err == nil && n == 0 && cacheFiles(c) == 0
	})
	again := c.must("GET", "/api/mail/messages/"+msg+"/body?peek=1", "")
	if !strings.Contains(again["text"].(string), cacheBodyMarker) || again["cached"] != false {
		t.Errorf("the message was not fetched again: cached=%v", again["cached"])
	}
	if hits := c.searchHits(cacheSearchWord); hits == 0 {
		t.Error("search lost the message with the cache")
	}
	if hits := c.searchHits("Pancake"); hits == 0 {
		t.Error("search by subject lost the message with the cache")
	}
	if fs := c.findings(sports, 1); kindOf(fs, "event")["state"] != "accepted" {
		t.Errorf("the accepted finding was lost: %v", kindOf(fs, "event")["state"])
	}
	if code, d := c.call("GET", "/api/mail/threads/"+thread, ""); code != http.StatusOK || d["thread"].(jm)["subject"] != "Pancake letter" {
		t.Errorf("thread = %d %v", code, d["thread"])
	}
	if code, _ := c.call("GET", "/api/mail/boxes/inbox", ""); code != http.StatusOK {
		t.Errorf("inbox = %d", code)
	}
	if n := len(c.outgoing()); n != 1 {
		t.Errorf("%d messages were sent", n)
	}
	c.checkAtRest("after the cache was emptied and read again")
}

// searchHits runs a search and counts its hits.
func (c *composeE2E) searchHits(q string) int {
	c.t.Helper()
	out := c.must("GET", "/api/mail/search?q="+q, "")
	hits, _ := out["hits"].([]any)
	return len(hits)
}

// cacheFiles counts the sealed message files under mailcache/ (not the drafts' attachments).
func cacheFiles(c *composeE2E) int {
	n := 0
	root := filepath.Join(c.srv.App.DataDir(), "mailcache")
	_ = filepath.WalkDir(root, func(p string, d fs.DirEntry, err error) error {
		if err == nil && d.IsDir() && d.Name() == "drafts" && filepath.Dir(p) == root {
			return filepath.SkipDir
		}
		if err == nil && !d.IsDir() && strings.HasSuffix(p, ".bin") {
			n++
		}
		return nil
	})
	return n
}

// checkAtRest scans the whole data directory for the two markers. They may be nowhere: the sealed cache and the sealed
// outbox hold them encrypted, and everything else holds only hashes, 200-character snippets and short labels.
func (c *composeE2E) checkAtRest(when string) {
	c.t.Helper()
	// Move the write-ahead log into the database file's view of the world is not needed: the scan reads the -wal too.
	if found := scan(c.t, c.srv.App.DataDir(), cacheBodyMarker, cacheSentMarker); len(found) > 0 {
		c.t.Errorf("%s: markers in plain text in %v", when, found)
	}
}
