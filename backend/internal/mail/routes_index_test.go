// @file routes_index_test.go
// @description HTTP tests of the index routes against the in-memory provider: folders (create at the provider, list, un-index and re-index), the cache size and Empty (admins only; bodies refetch), rules over REST, and bad parameters. The boxes, thread actions and folder management are in routes_model_test.go.
package mail_test

import (
	"encoding/json"
	"strings"
	"testing"
	"time"
)

func decode(t *testing.T, body string) map[string]any {
	t.Helper()
	var v map[string]any
	if err := json.Unmarshal([]byte(body), &v); err != nil {
		t.Fatalf("not JSON: %v: %.200s", err, body)
	}
	return v
}

func TestFoldersOverHTTP(t *testing.T) {
	m := newMX(t)
	code, out := m.do("GET", "/api/mail/folders?account="+m.accPersonal, "jelle", "")
	var folders []map[string]any
	_ = json.Unmarshal([]byte(out), &folders)
	if code != 200 || len(folders) < 6 {
		t.Fatalf("folders = %d %.300s", code, out)
	}
	byRole := map[string]map[string]any{}
	for _, f := range folders {
		byRole[f["role"].(string)] = f
	}
	if byRole["inbox"]["indexed"] != true || byRole["inbox"]["count"].(float64) != 2 || byRole["junk"]["indexed"] != true || byRole["drafts"]["indexed"] != false {
		t.Errorf("inbox %v junk %v", byRole["inbox"], byRole["junk"])
	}
	code, out = m.do("POST", "/api/mail/folders", "jelle", `{"account":"`+m.accPersonal+`","name":"School"}`)
	if code != 201 || decode(t, out)["path"] != "School" {
		t.Fatalf("create folder = %d %s", code, out)
	}
	school := decode(t, out)
	id := school["id"].(string)
	if school["indexed"] != true || !m.personal.HasFolder("School") {
		t.Errorf("a folder made in Harbour = %v, at the provider %v", school, m.personal.HasFolder("School"))
	}
	if code, _ = m.do("PATCH", "/api/mail/folders/"+id, "jelle", `{"indexed":false}`); code != 200 {
		t.Fatal(code)
	}
	if code, _ = m.do("PATCH", "/api/mail/folders/"+id, "mila", `{"indexed":true}`); code != 404 {
		t.Errorf("Mila patched Jelle's folder: %d", code)
	}
	m.personal.Deliver("School", raw("juf@x.test", "S-school note", "sn@x.test", "hello"), memsrcFlags())
	if code, out = m.do("PATCH", "/api/mail/folders/"+id, "jelle", `{"indexed":true}`); code != 200 {
		t.Fatalf("index folder = %d %s", code, out)
	}
	// Indexing runs in the background; a loaded CI runner needs far longer than a laptop, so the deadline is generous and the loop polls.
	deadline := time.Now().Add(30 * time.Second)
	for {
		code, out = m.do("GET", "/api/mail/folders/"+id+"/threads", "jelle", "")
		if strings.Contains(out, "S-school note") {
			break
		}
		if time.Now().After(deadline) {
			t.Fatalf("the folder was not indexed: %d %.200s", code, out)
		}
		time.Sleep(20 * time.Millisecond)
	}
	if code, _ = m.do("PATCH", "/api/mail/folders/"+id, "jelle", `{"indexed":false}`); code != 200 {
		t.Fatal(code)
	}
	if _, out = m.do("GET", "/api/mail/folders/"+id+"/threads", "jelle", ""); strings.Contains(out, "S-school note") {
		t.Error("un-indexing left the folder's threads")
	}
	if code, _ = m.do("POST", "/api/mail/folders", "jelle", `{"account":"`+m.accPersonal+`","name":""}`); code != 400 {
		t.Errorf("empty name = %d", code)
	}
}

func TestCacheOverHTTP(t *testing.T) {
	m := newMX(t)
	code, out := m.do("GET", "/api/mail/cache", "jelle", "")
	st := decode(t, out)
	if code != 200 || st["messages"].(float64) != 3 || st["bytes"].(float64) <= 0 || st["cap"].(float64) != 2*(1<<30) {
		t.Fatalf("cache = %d %s", code, out)
	}
	if code, _ = m.do("DELETE", "/api/mail/cache", "mila", ""); code != 403 {
		t.Errorf("Mila emptied the cache: %d", code)
	}
	if code, _ = m.do("DELETE", "/api/mail/cache", "jelle", ""); code != 202 {
		t.Fatalf("empty = %d", code)
	}
	if _, out = m.do("GET", "/api/mail/cache", "jelle", ""); decode(t, out)["messages"].(float64) != 0 {
		t.Errorf("cache after Empty: %s", out)
	}
	// Everything still answers: the Inbox, threads, search.
	for _, p := range []string{"/api/mail/boxes/inbox", "/api/mail/threads/" + m.thrPersonal, "/api/mail/search?q=plans&provider=0"} {
		if code, out := m.do("GET", p, "jelle", ""); code != 200 || !strings.Contains(out, "S-") {
			t.Errorf("%s after Empty = %d %.150s", p, code, out)
		}
	}
	// Provider search finds the bodies again, since the index is empty of them.
	if _, out = m.do("GET", "/api/mail/search?q=filler", "jelle", ""); !strings.Contains(out, "S-personal") {
		t.Errorf("provider search after Empty: %.300s", out)
	}
}

func TestRulesOverHTTP(t *testing.T) {
	m := newMX(t)
	code, out := m.do("POST", "/api/mail/rules", "jelle", `{"name":"Bank","match":{"from":["@x.test"]},"action":{"chip":"updates"}}`)
	if code != 201 {
		t.Fatalf("create = %d %s", code, out)
	}
	rule := decode(t, out)
	id := rule["id"].(string)
	if rule["enabled"] != true || rule["builtin"] != "" || rule["order"].(float64) != -1 {
		t.Errorf("rule = %v", rule)
	}
	if code, _ = m.do("PATCH", "/api/mail/rules/"+id, "jelle", `{"enabled":false}`); code != 200 {
		t.Errorf("patch = %d", code)
	}
	if code, _ = m.do("PATCH", "/api/mail/rules/"+id, "mila", `{"enabled":true}`); code != 404 {
		t.Errorf("Mila patched = %d", code)
	}
	if code, _ = m.do("POST", "/api/mail/rules", "jelle", `{"match":{},"action":{"chip":"updates"}}`); code != 400 {
		t.Errorf("empty match = %d", code)
	}
	if code, _ = m.do("POST", "/api/mail/rules/"+id+"/apply", "jelle", ""); code != 202 && code != 503 {
		t.Errorf("apply = %d", code)
	}
	if code, _ = m.do("DELETE", "/api/mail/rules/"+id, "jelle", ""); code != 204 {
		t.Errorf("delete = %d", code)
	}
	var rules []map[string]any
	code, out = m.do("GET", "/api/mail/rules", "jelle", "")
	_ = json.Unmarshal([]byte(out), &rules)
	if code != 200 || len(rules) != 2 || rules[0]["builtin"] != "updates" || rules[1]["account"] != m.accHome {
		t.Fatalf("rules after delete = %d %s", code, out)
	}
	if code, _ = m.do("DELETE", "/api/mail/rules/"+rules[0]["id"].(string), "jelle", ""); code != 400 {
		t.Errorf("deleting a built-in rule = %d", code)
	}
	// "inbox" keeps mail in the Inbox; an older client's "all" says the same.
	code, out = m.do("POST", "/api/mail/rules", "jelle", `{"name":"Club","match":{"from":["@club.test"]},"action":{"chip":"all"}}`)
	if code != 201 || decode(t, out)["action"].(map[string]any)["chip"] != "inbox" {
		t.Fatalf("an Inbox rule = %d %s", code, out)
	}
	code, out = m.do("POST", "/api/mail/rules/order", "jelle", `{"ids":["`+rules[0]["id"].(string)+`"]}`)
	_ = json.Unmarshal([]byte(out), &rules)
	if code != 200 || rules[0]["builtin"] != "updates" || rules[1]["name"] != "Club" {
		t.Errorf("order = %d %s", code, out)
	}
}

func TestSearchParameters(t *testing.T) {
	m := newMX(t)
	if code, _ := m.do("GET", "/api/mail/search?q=a&limit=999", "jelle", ""); code != 400 {
		t.Errorf("limit = %d", code)
	}
	if code, _ := m.do("GET", "/api/mail/search?q=plans&account=nope", "jelle", ""); code != 404 {
		t.Errorf("unknown account = %d", code)
	}
	if code, out := m.do("GET", "/api/mail/search?q=", "jelle", ""); code != 200 || !strings.Contains(out, `"hits":[]`) {
		t.Errorf("empty query = %d %s", code, out)
	}
	code, out := m.do("GET", "/api/mail/search?q=plans", "jelle", "")
	if code != 200 || decode(t, out)["provider"] != "done" {
		t.Errorf("with the provider: %d %.200s", code, out)
	}
}

func TestSearchFilterParameters(t *testing.T) {
	m := newMX(t)
	if code, _ := m.do("GET", "/api/mail/search?has=everything&q=plans", "jelle", ""); code != 400 {
		t.Errorf("a bad has = %d", code)
	}
	for _, path := range []string{"/api/mail/search?from=koos@x.test&provider=0", "/api/mail/search?has=attachment&provider=0", "/api/mail/search?q=plans&from=koos&has=attachment&provider=0"} {
		if code, out := m.do("GET", path, "jelle", ""); code != 200 || !strings.Contains(out, `"hits":[`) {
			t.Errorf("%s = %d %.200s", path, code, out)
		}
	}
}
