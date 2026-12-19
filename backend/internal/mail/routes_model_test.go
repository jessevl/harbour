// @file routes_model_test.go
// @description HTTP tests of the mail model against the in-memory provider: the shape of a box and a thread answer, the Inbox over a person's account and the Home mailbox together, Archive and its Undo with a 502 and nothing changed when the provider refuses, the chip, star and read state of a thread, and a folder made, renamed and deleted at the provider with a thread moved there leaving the Inbox.
package mail_test

import (
	"encoding/json"
	"errors"
	"net/http"
	"strings"
	"testing"
)

func TestBoxAndThreadAnswersHaveTheContractsShape(t *testing.T) {
	m := newMX(t)
	code, out := m.do("GET", "/api/mail/boxes/inbox?limit=2", "jelle", "")
	if code != 200 {
		t.Fatalf("%d %s", code, out)
	}
	box := decode(t, out)
	threads := box["threads"].([]any)
	if box["box"] != "inbox" || box["chip"] != "all" || len(threads) != 2 || box["next"] == "" {
		t.Fatalf("box answer: %.400s", out)
	}
	row := threads[0].(map[string]any)
	for _, k := range []string{"id", "account", "subject", "who", "participants", "count", "unread", "lastDate", "snippet", "chip", "chipManual", "inbox", "folders", "hasAttachments", "findings", "muted", "draft", "flagged", "home"} {
		if _, ok := row[k]; !ok {
			t.Errorf("thread row lacks %q", k)
		}
	}
	for _, k := range []string{"tray", "forPeople", "owner"} {
		if _, ok := row[k]; ok {
			t.Errorf("thread row still has %q", k)
		}
	}
	if !strings.Contains(row["lastDate"].(string), "+0") { // the household's zone, not UTC
		t.Errorf("lastDate = %v", row["lastDate"])
	}
	next := box["next"].(string)
	code, out = m.do("GET", "/api/mail/boxes/inbox?limit=2&before="+strings.ReplaceAll(next, " ", "%20"), "jelle", "")
	if code != 200 || len(decode(t, out)["threads"].([]any)) != 1 {
		t.Errorf("second page: %d %.300s", code, out)
	}
	// An older client's Family chip lists the Inbox without Updates.
	if code, out := m.do("GET", "/api/mail/boxes/inbox?chip=family", "jelle", ""); code != 200 || decode(t, out)["chip"] != "inbox" {
		t.Errorf("the Family chip: %d %.200s", code, out)
	}
	for _, bad := range []string{"/api/mail/boxes/inbox?chip=nope", "/api/mail/boxes/inbox?limit=0", "/api/mail/boxes/inbox?before=garbage"} {
		if code, _ := m.do("GET", bad, "jelle", ""); code != 400 {
			t.Errorf("%s = %d, want 400", bad, code)
		}
	}
	for _, gone := range []string{"/api/mail/boxes/needs-you", "/api/mail/trays/needs-you"} {
		if code, _ := m.do("GET", gone, "jelle", ""); code != 404 {
			t.Errorf("%s = %d, want 404", gone, code)
		}
	}
	code, out = m.do("GET", "/api/mail/threads/"+m.thrPersonal, "jelle", "")
	d := decode(t, out)
	if code != 200 || d["thread"] == nil || len(d["messages"].([]any)) != 1 || d["findings"] == nil {
		t.Errorf("thread answer: %d %.400s", code, out)
	}
}

// On the server: Jelle's Inbox lists threads from his account and the Home mailbox
// together, and each account's folders are its own.
func TestInboxCombinesTheAccountsAndTheHomeMailbox(t *testing.T) {
	m := newMX(t)
	code, out := m.do("GET", "/api/mail/boxes/inbox", "jelle", "")
	if code != 200 {
		t.Fatalf("%d %s", code, out)
	}
	accounts := map[string]bool{}
	for _, r := range decode(t, out)["threads"].([]any) {
		accounts[r.(map[string]any)["account"].(string)] = true
	}
	if !accounts[m.accPersonal] || !accounts[m.accHome] || !strings.Contains(out, "S-home plans") || !strings.Contains(out, "S-personal plans") {
		t.Errorf("Jelle's Inbox: %.500s", out)
	}
	if code, out = m.do("GET", "/api/mail/boxes/inbox", "mila", ""); code != 200 || !strings.Contains(out, "S-home plans") || strings.Contains(out, "S-personal plans") {
		t.Errorf("Mila's Inbox = %d %.300s", code, out)
	}
	if code, out = m.do("GET", "/api/mail/boxes/inbox?account="+m.accHome, "jelle", ""); code != 200 || strings.Contains(out, "S-personal") {
		t.Errorf("one account = %d %.300s", code, out)
	}
	var home []map[string]any
	_, out = m.do("GET", "/api/mail/folders?account="+m.accHome, "jelle", "")
	_ = json.Unmarshal([]byte(out), &home)
	if len(home) == 0 || home[0]["account"] != m.accHome {
		t.Errorf("the Home mailbox's folders: %.300s", out)
	}
	if code, _ = m.do("GET", "/api/mail/boxes/inbox", "nina", ""); code != 403 {
		t.Errorf("a kid listed the Inbox: %d", code)
	}
}

func TestArchiveChipAndFlagsOverHTTP(t *testing.T) {
	m := newMX(t)
	m.personal.SetFailing(errors.New("mailbox is read-only"))
	code, out := m.do("POST", "/api/mail/threads/"+m.thrPersonal+"/archive", "jelle", "")
	m.personal.SetFailing(nil)
	if code != http.StatusBadGateway || !strings.Contains(out, "mailbox is read-only") {
		t.Fatalf("refused Archive = %d %s", code, out)
	}
	if m.personal.Count("INBOX") != 2 {
		t.Error("the provider changed")
	}
	_, out = m.do("GET", "/api/mail/threads/"+m.thrPersonal, "jelle", "")
	if inbox := decode(t, out)["thread"].(map[string]any)["inbox"]; inbox != true {
		t.Errorf("inbox = %v after a refused Archive", inbox)
	}
	code, out = m.do("POST", "/api/mail/threads/"+m.thrPersonal+"/archive", "jelle", "")
	if code != 200 || decode(t, out)["inbox"] != false || m.personal.Count("Archive") != 1 {
		t.Fatalf("Archive = %d %s", code, out)
	}
	code, out = m.do("GET", "/api/mail/boxes/archive", "jelle", "")
	if code != 200 || !strings.Contains(out, "S-personal") {
		t.Errorf("archive box = %d %.200s", code, out)
	}
	if code, _ = m.do("POST", "/api/mail/threads/"+m.thrPersonal+"/unarchive", "jelle", ""); code != 200 || m.personal.Count("INBOX") != 2 {
		t.Errorf("Unarchive = %d inbox %d", code, m.personal.Count("INBOX"))
	}
	for _, gone := range []string{"done", "undone", "tray"} {
		if code, _ = m.do("POST", "/api/mail/threads/"+m.thrPersonal+"/"+gone, "jelle", `{}`); code != 404 && code != 405 {
			t.Errorf("%s still answers %d", gone, code)
		}
	}
	code, out = m.do("POST", "/api/mail/threads/"+m.thrPersonal+"/chip", "jelle", `{"chip":"updates","always":true}`)
	if code != 200 || decode(t, out)["chip"] != "updates" || decode(t, out)["chipManual"] != true {
		t.Errorf("chip move = %d %s", code, out)
	}
	if code, _ = m.do("POST", "/api/mail/threads/"+m.thrPersonal+"/chip", "jelle", `{"chip":"needs-you"}`); code != 400 {
		t.Errorf("a tray as chip = %d", code)
	}
	code, out = m.do("POST", "/api/mail/threads/"+m.thrPersonal+"/flags", "jelle", `{"flagged":true,"seen":false}`)
	if code != 200 || decode(t, out)["flagged"] != true || decode(t, out)["unread"] != true {
		t.Errorf("star and unread = %d %s", code, out)
	}
	if code, _ = m.do("POST", "/api/mail/threads/"+m.thrPersonal+"/flags", "mila", `{"flagged":true}`); code != 404 {
		t.Errorf("Mila starred Jelle's thread: %d", code)
	}
}

// A folder made in Harbour exists at the fake provider, a thread moved there leaves the
// Inbox; the folder can be renamed and deleted at the provider too.
func TestFolderMadeRenamedAndDeletedAtTheProvider(t *testing.T) {
	m := newMX(t)
	code, out := m.do("POST", "/api/mail/folders", "jelle", `{"account":"`+m.accPersonal+`","name":"Kept"}`)
	if code != 201 {
		t.Fatalf("create = %d %s", code, out)
	}
	id := decode(t, out)["id"].(string)
	if !m.personal.HasFolder("Kept") {
		t.Fatal("the folder is not at the provider")
	}
	code, out = m.do("POST", "/api/mail/threads/"+m.thrPersonal+"/move", "jelle", `{"folder":"`+id+`"}`)
	if code != 200 || decode(t, out)["inbox"] != false || m.personal.Count("Kept") != 1 || m.personal.Count("INBOX") != 1 {
		t.Fatalf("move = %d %s (kept %d, inbox %d)", code, out, m.personal.Count("Kept"), m.personal.Count("INBOX"))
	}
	if _, out = m.do("GET", "/api/mail/boxes/inbox", "jelle", ""); strings.Contains(out, "S-personal plans") {
		t.Error("the moved thread is still in the Inbox")
	}
	if _, out = m.do("GET", "/api/mail/folders/"+id+"/threads", "jelle", ""); !strings.Contains(out, "S-personal plans") {
		t.Errorf("the folder does not list the thread: %.300s", out)
	}
	if code, _ = m.do("POST", "/api/mail/threads/"+m.thrPersonal+"/move", "jelle", `{"folder":"nope"}`); code != 404 {
		t.Errorf("a move to a folder that does not exist = %d", code)
	}
	code, out = m.do("PATCH", "/api/mail/folders/"+id, "jelle", `{"name":"Saved"}`)
	if code != 200 || decode(t, out)["id"] != id || decode(t, out)["name"] != "Saved" || decode(t, out)["path"] != "Saved" {
		t.Fatalf("rename = %d %s", code, out)
	}
	if m.personal.HasFolder("Kept") || !m.personal.HasFolder("Saved") || m.personal.Count("Saved") != 1 {
		t.Error("the provider did not rename the folder")
	}
	if _, out = m.do("GET", "/api/mail/folders/"+id+"/threads", "jelle", ""); !strings.Contains(out, "S-personal plans") {
		t.Errorf("the renamed folder lost its index: %.300s", out)
	}
	var inboxID string
	var folders []map[string]any
	_, out = m.do("GET", "/api/mail/folders?account="+m.accPersonal, "jelle", "")
	_ = json.Unmarshal([]byte(out), &folders)
	for _, f := range folders {
		if f["role"] == "inbox" {
			inboxID = f["id"].(string)
		}
	}
	if code, _ = m.do("PATCH", "/api/mail/folders/"+inboxID, "jelle", `{"name":"Post"}`); code != 400 {
		t.Errorf("renaming the Inbox = %d", code)
	}
	if code, _ = m.do("DELETE", "/api/mail/folders/"+inboxID, "jelle", ""); code != 400 {
		t.Errorf("deleting the Inbox = %d", code)
	}
	if code, _ = m.do("DELETE", "/api/mail/folders/"+id, "mila", ""); code != 404 {
		t.Errorf("Mila deleted Jelle's folder: %d", code)
	}
	if code, _ = m.do("DELETE", "/api/mail/folders/"+id, "jelle", ""); code != 204 {
		t.Fatalf("delete = %d", code)
	}
	if m.personal.HasFolder("Saved") {
		t.Error("the folder is still at the provider")
	}
	if code, _ = m.do("GET", "/api/mail/folders/"+id+"/threads", "jelle", ""); code != 404 {
		t.Errorf("the deleted folder still lists: %d", code)
	}
}
