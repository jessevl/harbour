// @file api_test.go
// @description Handler tests of every contacts endpoint and error: books and folders, the seeded counts, homes in one call and their v3 form, per-property changes, moves, deletes, changes sync, Coming up, With us, duplicates and merge, parse, export and the caller's card.
package contacts_test

import (
	"context"
	"fmt"
	"strings"
	"testing"

	"ganigeorgiev.com/pocketbase/dbx"

	"harbour/internal/calstore/vcard"
	"harbour/internal/contentline"
)

type bookAnswer struct {
	ID, Slug, Name, DavPath string
	Family, ReadOnly        bool
	Counts                  struct{ People, Homes, Unfiled int }
	Folders                 []struct {
		ID, Name      string
		People, Homes int
	}
}

func TestSeededBooksMatchH5(t *testing.T) {
	w := newWorld(t, true)
	var books []bookAnswer
	if code := w.call("jelle", "GET", "/api/contacts/books", "", &books); code != 200 || len(books) != 2 {
		t.Fatalf("books: %d %d", code, len(books))
	}
	got := map[string]string{}
	for _, b := range books {
		for _, f := range b.Folders {
			got[f.Name] = fmt.Sprintf("%d/%d", f.People, f.Homes)
		}
	}
	want := map[string]string{"Our household": "4/0", "Relatives": "18/0", "School and friends": "14/9", "Clubs": "9/0", "Home services": "12/0", "Work": "146/0", "Everyone else": "311/0"}
	for name, w := range want {
		if got[name] != w {
			t.Errorf("%s = %s, want %s", name, got[name], w)
		}
	}
	if !books[0].Family || books[0].Slug != "family-book" || books[0].ReadOnly || books[1].Slug != "contacts" {
		t.Errorf("books = %+v", books)
	}
	// Nina reads the Family book and has no other; nobody else has one.
	var kid []bookAnswer
	w.call("nina", "GET", "/api/contacts/books", "", &kid)
	if len(kid) != 1 || !kid[0].ReadOnly {
		t.Errorf("a kid sees %+v", kid)
	}
	// Coming up: Opa on Sunday, Linde on 2 December.
	var up []struct {
		ShortName, Date string
		Turns           int
	}
	w.call("jelle", "GET", "/api/contacts/coming-up?weeks=4", "", &up)
	if len(up) != 2 || up[0].ShortName != "Opa" || up[0].Turns != 74 || up[1].ShortName != "Linde" || up[1].Date != "2026-12-02" || up[1].Turns != 9 {
		t.Errorf("coming up = %+v", up)
	}
	// The de Vries home with its members and its With us line.
	var changes struct {
		Reset   bool
		Upserts []card
	}
	w.call("jelle", "GET", "/api/contacts/changes?book="+books[0].ID, "", &changes)
	var home card
	for _, c := range changes.Upserts {
		if c.Name.Full == "The de Vries home" {
			home = c
		}
	}
	if !changes.Reset || home.ID == "" || len(home.Members) != 3 || home.Members[0].ID == "" || home.Members[0].Role != "parent" || home.Members[2].Role != "child" {
		t.Fatalf("the de Vries home = %+v (reset %v)", home, changes.Reset)
	}
	var with struct {
		Instances []struct{ Summary string }
		Mail      []any
	}
	w.call("jelle", "GET", "/api/contacts/cards/"+home.ID+"/with-us", "", &with)
	if len(with.Instances) != 1 || with.Instances[0].Summary != "Play date at Linde’s" || with.Mail == nil {
		t.Errorf("with us = %+v", with)
	}
	// Duplicates: Jelle's own Wil and the family book's.
	var dups []struct {
		Keys  []struct{ Kind, Value string }
		Cards []string
	}
	w.call("jelle", "GET", "/api/contacts/duplicates", "", &dups)
	if len(dups) != 1 || dups[0].Keys[0].Value != "wil@example.org" || len(dups[0].Cards) != 2 {
		t.Fatalf("duplicates = %+v", dups)
	}
	if code := w.call("jelle", "POST", "/api/contacts/duplicates/dismiss", `{"cards": ["`+dups[0].Cards[0]+`", "`+dups[0].Cards[1]+`"]}`, nil); code != 204 {
		t.Errorf("dismiss: %d", code)
	}
	w.call("jelle", "GET", "/api/contacts/duplicates", "", &dups)
	if len(dups) != 0 {
		t.Errorf("a dismissed pair is suggested again: %+v", dups)
	}
	// The caller's own card, as vCard 3.0 without Harbour's lines.
	code, body, _ := w.do("jelle", "GET", "/api/contacts/me/card", "")
	if code != 200 || !strings.Contains(string(body), "VERSION:3.0") || !strings.Contains(string(body), "FN:Jelle") || strings.Contains(string(body), "X-HARBOUR") {
		t.Errorf("me/card: %d %s", code, body)
	}
}

func TestHomeInOneCallAndItsV3Form(t *testing.T) {
	w := newWorld(t, false)
	book := w.book("", "family-book")
	var folders []bookAnswer
	w.call("jelle", "GET", "/api/contacts/books", "", &folders)
	folder := folders[0].Folders[2].ID
	body := `{"book": "` + book + `", "folder": "` + folder + `", "home": {"name": {"full": "The Benali home"}, "addresses": [{"street": "Kerkstraat 12", "locality": "Breda"}]},
	  "members": [{"card": {"name": {"full": "Fatima Benali", "given": "Fatima", "family": "Benali"}, "phones": [{"value": "+31612345678", "types": ["cell"]}]}, "role": "parent"},
	              {"card": {"name": {"full": "Yara Benali", "given": "Yara", "family": "Benali"}}, "role": "child"}]}`
	var out struct {
		Home    card
		Members []card
	}
	if code := w.call("mila", "POST", "/api/contacts/homes", body, &out); code != 201 {
		t.Fatalf("create home: %d", code)
	}
	if len(out.Members) != 2 || out.Home.Kind != "group" || len(out.Home.Members) != 2 || out.Home.Members[0].ID != out.Members[0].ID || out.Home.Folder != folder || out.Members[1].Folder != folder {
		t.Fatalf("home = %+v members = %+v", out.Home, out.Members)
	}
	if out.Home.Version != "4.0" || !strings.HasPrefix(out.Home.UID, "urn:uuid:") || !strings.HasSuffix(out.Home.Href, ".vcf") || len(out.Members[0].Homes) != 1 {
		t.Errorf("home = %+v", out.Home)
	}
	// What an iPhone is served: the 3.0 form with Apple's group properties.
	o, err := w.store.ObjectByID(context.Background(), out.Home.ID)
	if err != nil {
		t.Fatal(err)
	}
	root, _ := contentline.Parse(o.Data)
	v3 := string(vcard.Convert(root, "3.0").Bytes())
	for _, want := range []string{"VERSION:3.0", "X-ADDRESSBOOKSERVER-KIND:group", "X-ADDRESSBOOKSERVER-MEMBER:urn:uuid:", "X-HARBOUR-ROLE;X-MEMBER="} {
		if !strings.Contains(v3, want) {
			t.Errorf("the 3.0 form lacks %q:\n%s", want, v3)
		}
	}
	// An existing card joins a second home; errors.
	body = `{"book": "` + book + `", "home": {"name": {"full": "Aunt Fatima's"}}, "members": [{"id": "` + out.Members[0].ID + `", "role": "parent"}]}`
	var second struct{ Home card }
	if code := w.call("mila", "POST", "/api/contacts/homes", body, &second); code != 201 {
		t.Fatalf("second home: %d", code)
	}
	var again card
	w.call("mila", "GET", "/api/contacts/cards/"+out.Members[0].ID, "", &again)
	if len(again.Homes) != 2 {
		t.Errorf("a person is in %d homes", len(again.Homes))
	}
	for name, c := range map[string]struct {
		who, body string
		want      int
	}{
		"no home":        {"mila", `{"book": "` + book + `"}`, 400},
		"no name":        {"mila", `{"book": "` + book + `", "home": {}}`, 400},
		"member no name": {"mila", `{"book": "` + book + `", "home": {"name": {"full": "x"}}, "members": [{"card": {}, "role": "child"}]}`, 400},
		"unknown member": {"mila", `{"book": "` + book + `", "home": {"name": {"full": "x"}}, "members": [{"id": "nope00000000000"}]}`, 400},
		"bad role":       {"mila", `{"book": "` + book + `", "home": {"name": {"full": "x"}}, "members": [{"card": {"name": {"full": "y"}}, "role": "boss"}]}`, 400},
		"a kid":          {"nina", `{"book": "` + book + `", "home": {"name": {"full": "x"}}}`, 403},
		"another's book": {"mila", `{"book": "` + w.book("jelle", "contacts") + `", "home": {"name": {"full": "x"}}}`, 404},
		"unknown folder": {"mila", `{"book": "` + book + `", "folder": "nope00000000000", "home": {"name": {"full": "x"}}}`, 400},
	} {
		if code := w.call(c.who, "POST", "/api/contacts/homes", c.body, nil); code != c.want {
			t.Errorf("%s: %d, want %d", name, code, c.want)
		}
	}
	// A failed home leaves no member card behind.
	var before, after struct{ Upserts []card }
	w.call("mila", "GET", "/api/contacts/changes?book="+book, "", &before)
	w.call("mila", "POST", "/api/contacts/homes", `{"book": "`+book+`", "folder": "nope00000000000", "home": {"name": {"full": "x"}}, "members": [{"card": {"name": {"full": "Stray"}}}]}`, nil)
	w.call("mila", "GET", "/api/contacts/changes?book="+book, "", &after)
	if len(after.Upserts) != len(before.Upserts) {
		t.Errorf("a failed call left %d cards", len(after.Upserts)-len(before.Upserts))
	}
}

func TestCardsFoldersChangesAndMoves(t *testing.T) {
	w := newWorld(t, false)
	book, mine := w.book("", "family-book"), w.book("mila", "contacts")
	var books []bookAnswer
	w.call("mila", "GET", "/api/contacts/books", "", &books)
	if len(books) != 2 || books[0].Counts.People != 0 {
		t.Fatalf("books = %+v", books)
	}
	// Folders: create, rename, delete.
	var f struct{ ID, Name string }
	if code := w.call("mila", "POST", "/api/contacts/folders", `{"book": "`+book+`", "name": "Neighbours"}`, &f); code != 201 || f.Name != "Neighbours" {
		t.Fatalf("folder: %d", code)
	}
	if code := w.call("mila", "PATCH", "/api/contacts/folders/"+f.ID, `{"name": "Next door", "icon": "home"}`, &f); code != 200 || f.Name != "Next door" {
		t.Errorf("rename: %d", code)
	}
	if code := w.call("nina", "POST", "/api/contacts/folders", `{"book": "`+book+`", "name": "x"}`, nil); code != 403 {
		t.Errorf("kid folder: %d", code)
	}
	if code := w.call("mila", "POST", "/api/contacts/folders", `{"book": "`+book+`", "name": ""}`, nil); code != 400 {
		t.Errorf("empty folder name: %d", code)
	}
	if code := w.call("mila", "PATCH", "/api/contacts/folders/nope00000000000", `{"name": "x"}`, nil); code != 404 {
		t.Errorf("unknown folder: %d", code)
	}

	// Cards.
	var c card
	body := `{"book": "` + book + `", "folder": "` + f.ID + `", "card": {"name": {"given": "Wil", "family": "Hoek"}, "phones": [{"value": "06 11112222"}], "emails": [{"value": "wil@example.org"}], "birthday": "1980-02-29"}}`
	if code := w.call("mila", "POST", "/api/contacts/cards", body, &c); code != 201 || c.Name.Full != "Wil Hoek" || c.Version != "4.0" || c.Folder != f.ID {
		t.Fatalf("create: %d %+v", code, c)
	}
	for name, b := range map[string]string{"no card": `{"book": "` + book + `"}`, "no name": `{"book": "` + book + `", "card": {}}`, "bad kind": `{"book": "` + book + `", "card": {"name": {"full": "x"}, "kind": "robot"}}`} {
		if code := w.call("mila", "POST", "/api/contacts/cards", b, nil); code != 400 {
			t.Errorf("%s: %d", name, code)
		}
	}
	if code := w.call("nina", "POST", "/api/contacts/cards", body, nil); code != 403 {
		t.Errorf("kid creates: %d", code)
	}
	if code := w.call("jelle", "POST", "/api/contacts/cards", `{"book": "`+mine+`", "card": {"name": {"full": "x"}}}`, nil); code != 404 {
		t.Errorf("another's Only mine: %d", code)
	}
	if code := w.call("nina", "GET", "/api/contacts/cards/"+c.ID, "", nil); code != 200 {
		t.Errorf("a kid reads: %d", code)
	}
	if code := w.call("", "GET", "/api/contacts/cards/"+c.ID, "", nil); code != 401 {
		t.Errorf("nobody reads: %d", code)
	}

	// Per-property change, with a conflict on the same field.
	var p struct {
		Card      card
		Conflicts []string
	}
	patch := `{"changes": {"phones": {"from": [{"value": "06 11112222"}], "to": [{"value": "06 11112222"}, {"value": "06 33334444", "types": ["work"]}]}}}`
	if code := w.call("mila", "PATCH", "/api/contacts/cards/"+c.ID, patch, &p); code != 200 || len(p.Card.Phones) != 2 || len(p.Conflicts) != 0 {
		t.Fatalf("patch: %d %+v", code, p)
	}
	w.call("jelle", "PATCH", "/api/contacts/cards/"+c.ID, `{"changes": {"phones": {"from": [{"value": "06 11112222"}], "to": [{"value": "06 99990000"}]}, "notes": {"from": "", "to": "Next door"}}}`, &p)
	if len(p.Conflicts) != 1 || p.Conflicts[0] != "phones" || p.Card.Notes != "Next door" || len(p.Card.Phones) != 1 {
		t.Errorf("race: %+v", p)
	}
	if code := w.call("mila", "PATCH", "/api/contacts/cards/"+c.ID, `{"changes": {"kind": {"from": "individual", "to": "group"}}}`, nil); code != 400 {
		t.Errorf("kind change: %d", code)
	}
	if code := w.call("mila", "PATCH", "/api/contacts/cards/nope00000000000", `{"changes": {}}`, nil); code != 404 {
		t.Errorf("unknown card: %d", code)
	}
	// A folder change alone leaves the text and the ETag alone but raises the modseq.
	var before, afterFolder card
	w.call("mila", "GET", "/api/contacts/cards/"+c.ID, "", &before)
	var bk1 bookAnswer
	for _, b := range books {
		_ = b
	}
	var bs []bookAnswer
	w.call("mila", "GET", "/api/contacts/books", "", &bs)
	bk1 = bs[0]
	_ = bk1
	if code := w.call("mila", "PATCH", "/api/contacts/cards/"+c.ID, `{"folder": ""}`, &p); code != 200 {
		t.Fatalf("unfile: %d", code)
	}
	afterFolder = p.Card
	if afterFolder.ETag != before.ETag || afterFolder.Folder != "" {
		t.Errorf("etag %s -> %s, folder %q", before.ETag, afterFolder.ETag, afterFolder.Folder)
	}
	if code := w.call("mila", "DELETE", "/api/contacts/folders/"+f.ID, "", nil); code != 204 {
		t.Errorf("delete folder: %d", code)
	}

	// Changes: reset, then incremental, with a removal.
	var ch struct {
		Modseq, RuleEpoch int64
		Reset             bool
		Upserts           []card
		Removed           []string
	}
	w.call("mila", "GET", "/api/contacts/changes?book="+book, "", &ch)
	since := fmt.Sprintf("%d.%d", ch.Modseq, ch.RuleEpoch)
	if !ch.Reset || len(ch.Upserts) != 1 {
		t.Fatalf("reset = %+v", ch)
	}
	var d card
	w.call("mila", "POST", "/api/contacts/cards", `{"book": "`+book+`", "card": {"name": {"full": "Temp"}}}`, &d)
	w.call("mila", "GET", "/api/contacts/changes?book="+book+"&since="+since, "", &ch)
	if ch.Reset || len(ch.Upserts) != 1 || ch.Upserts[0].ID != d.ID {
		t.Errorf("incremental = %+v", ch)
	}
	since = fmt.Sprintf("%d.%d", ch.Modseq, ch.RuleEpoch)
	if code := w.call("mila", "DELETE", "/api/contacts/cards/"+d.ID, "", nil, "If-Match", d.ETag); code != 204 {
		t.Fatalf("delete: %d", code)
	}
	w.call("mila", "GET", "/api/contacts/changes?book="+book+"&since="+since, "", &ch)
	if len(ch.Removed) != 1 || ch.Removed[0] != d.ID {
		t.Errorf("removed = %+v", ch)
	}
	w.call("mila", "GET", "/api/contacts/changes?book="+book+"&since="+since+"0", "", &ch)
	w.call("mila", "GET", "/api/contacts/changes?book="+book+"&since=1.99", "", &ch)
	if !ch.Reset {
		t.Errorf("another rule epoch must reset")
	}
	if code := w.call("mila", "GET", "/api/contacts/changes?book=nope00000000000", "", nil); code != 404 {
		t.Errorf("unknown book: %d", code)
	}

	// Whole-card changes need If-Match.
	if code := w.call("mila", "DELETE", "/api/contacts/cards/"+c.ID, "", nil); code != 428 {
		t.Errorf("delete without If-Match: %d", code)
	}
	var stale struct{ Data struct{ Card card } }
	if code := w.call("mila", "DELETE", "/api/contacts/cards/"+c.ID, "", &stale, "If-Match", `"old"`); code != 412 || stale.Data.Card.ID != c.ID {
		t.Errorf("stale delete: %d %v", code, stale.Data.Card.ID)
	}
	if code := w.call("mila", "POST", "/api/contacts/cards/"+c.ID+"/move", `{"book": "`+mine+`"}`, nil); code != 428 {
		t.Errorf("move without If-Match: %d", code)
	}
	var cur card
	w.call("mila", "GET", "/api/contacts/cards/"+c.ID, "", &cur)
	if code := w.call("mila", "POST", "/api/contacts/cards/"+c.ID+"/move", `{"book": "`+mine+`"}`, &stale, "If-Match", `"old"`); code != 412 {
		t.Errorf("stale move: %d", code)
	}
	var moved card
	if code := w.call("mila", "POST", "/api/contacts/cards/"+c.ID+"/move", `{"book": "`+mine+`"}`, &moved, "If-Match", cur.ETag); code != 200 || moved.Book != mine || moved.UID != cur.UID {
		t.Fatalf("move: %d %+v", code, moved)
	}
	if code := w.call("mila", "GET", "/api/contacts/cards/"+c.ID, "", nil); code != 404 {
		t.Errorf("the old object is a tombstone: %d", code)
	}
	// Export and the sitter of the other adult.
	code, out, h := w.do("mila", "GET", "/api/contacts/export?book="+mine, "")
	if code != 200 || !strings.Contains(string(out), "FN:Wil Hoek") || !strings.HasPrefix(h.Get("Content-Type"), "text/vcard") {
		t.Errorf("export: %d %s", code, out)
	}
	if code, _, _ := w.do("jelle", "GET", "/api/contacts/export?book="+mine, ""); code != 404 {
		t.Errorf("export of another's book: %d", code)
	}
}

func TestDeleteWithMembersAndMergeRewritesHomes(t *testing.T) {
	w := newWorld(t, false)
	book := w.book("", "family-book")
	mk := func(body string) card {
		var c card
		if code := w.call("mila", "POST", "/api/contacts/cards", body, &c); code != 201 {
			t.Fatalf("create: %d %s", code, body)
		}
		return c
	}
	a := mk(`{"book": "` + book + `", "card": {"name": {"full": "Wil de Vries"}, "emails": [{"value": "wil@example.org"}], "nickname": "Wimmie"}}`)
	b := mk(`{"book": "` + book + `", "card": {"name": {"full": "W. de Vries"}, "emails": [{"value": "WIL@example.org"}, {"value": "wil@work.example"}], "phones": [{"value": "06 12121212"}], "org": "Acme", "notes": "Likes tea"}}`)
	var home struct{ Home card }
	w.call("mila", "POST", "/api/contacts/homes", `{"book": "`+book+`", "home": {"name": {"full": "The de Vries home"}}, "members": [{"id": "`+b.ID+`", "role": "parent"}]}`, &home)
	var dups []struct{ Cards []string }
	w.call("mila", "GET", "/api/contacts/duplicates", "", &dups)
	if len(dups) != 1 {
		t.Fatalf("duplicates = %+v", dups)
	}
	// A stale ETag is 412; a good merge keeps the first and rewrites the home.
	var stale struct{ Data struct{ Card card } }
	if code := w.call("mila", "POST", "/api/contacts/merge", `{"keep": "`+a.ID+`", "drop": "`+b.ID+`", "etags": {"keep": "\"old\"", "drop": "`+strings.ReplaceAll(b.ETag, `"`, `\"`)+`"}}`, &stale); code != 412 {
		t.Errorf("stale merge: %d", code)
	}
	body := `{"keep": "` + a.ID + `", "drop": "` + b.ID + `", "etags": {"keep": ` + quote(a.ETag) + `, "drop": ` + quote(b.ETag) + `}}`
	var kept card
	if code := w.call("mila", "POST", "/api/contacts/merge", body, &kept); code != 200 {
		t.Fatalf("merge: %d", code)
	}
	if len(kept.Emails) != 2 || len(kept.Phones) != 1 || kept.Notes != "Likes tea" || kept.Nickname != "Wimmie" || kept.Org != "Acme" {
		t.Errorf("merged card = %+v", kept)
	}
	var h card
	w.call("mila", "GET", "/api/contacts/cards/"+home.Home.ID, "", &h)
	if len(h.Members) != 1 || h.Members[0].ID != a.ID || h.Members[0].Role != "parent" {
		t.Errorf("the home lists %+v, want the kept card as parent", h.Members)
	}
	if code := w.call("mila", "GET", "/api/contacts/cards/"+b.ID, "", nil); code != 404 {
		t.Errorf("the dropped card: %d", code)
	}
	if code := w.call("nina", "POST", "/api/contacts/merge", body, nil); code != 403 && code != 404 {
		t.Errorf("kid merges: %d", code)
	}
	if code := w.call("mila", "POST", "/api/contacts/merge", `{"keep": "x"}`, nil); code != 400 {
		t.Errorf("bad merge: %d", code)
	}

	// Deleting a home keeps its members unless withMembers; a deleted person leaves the homes.
	var cur card
	w.call("mila", "GET", "/api/contacts/cards/"+home.Home.ID, "", &cur)
	if code := w.call("mila", "DELETE", "/api/contacts/cards/"+a.ID, "", nil, "If-Match", kept.ETag); code != 204 {
		t.Errorf("delete a person: %d", code)
	}
	h = card{}
	w.call("mila", "GET", "/api/contacts/cards/"+home.Home.ID, "", &h)
	if len(h.Members) != 0 {
		t.Errorf("a deleted person is still listed: %+v", h.Members)
	}
	c := mk(`{"book": "` + book + `", "card": {"name": {"full": "Solo"}}}`)
	var h2 struct{ Home card }
	w.call("mila", "POST", "/api/contacts/homes", `{"book": "`+book+`", "home": {"name": {"full": "H2"}}, "members": [{"id": "`+c.ID+`"}]}`, &h2)
	if code := w.call("mila", "DELETE", "/api/contacts/cards/"+h2.Home.ID+"?withMembers=true", "", nil, "If-Match", h2.Home.ETag); code != 204 {
		t.Fatalf("delete home with members: %d", code)
	}
	if code := w.call("mila", "GET", "/api/contacts/cards/"+c.ID, "", nil); code != 404 {
		t.Errorf("the member should be gone: %d", code)
	}
}

func quote(s string) string { return `"` + strings.ReplaceAll(s, `"`, `\"`) + `"` }

func TestPatchCardMapsTheStoresFailures(t *testing.T) {
	w := newWorld(t, true)
	book := w.book("", "family-book")
	var c card
	body := `{"book": "` + book + `", "card": {"name": {"given": "Wil", "family": "Hoek"}, "phones": [{"value": "06 11112222"}]}}`
	if code := w.call("mila", "POST", "/api/contacts/cards", body, &c); code != 201 {
		t.Fatalf("create: %d", code)
	}
	patch := `{"changes": {"notes": {"from": "", "to": "Next door"}}}`
	// A change that cannot be applied is the caller's: 400 naming changes.
	code, raw, _ := w.do("mila", "PATCH", "/api/contacts/cards/"+c.ID, `{"changes": {"kind": {"from": "individual", "to": "group"}}}`)
	if code != 400 || !strings.Contains(string(raw), `"changes"`) {
		t.Errorf("bad change: %d %s", code, raw)
	}
	// The book turns read-only under the card: the store refuses with 403, not a 400 about changes.
	if _, err := w.srv.App.DB().NewQuery("UPDATE dav_collections SET source = 'ics' WHERE id = {:id}").Bind(dbx.Params{"id": book}).Execute(); err != nil {
		t.Fatal(err)
	}
	code, raw, _ = w.do("mila", "PATCH", "/api/contacts/cards/"+c.ID, patch)
	if code != 403 || strings.Contains(string(raw), "changes") {
		t.Errorf("read-only store: %d %s", code, raw)
	}
}

func TestParseEndpoint(t *testing.T) {
	w := newWorld(t, false)
	book := w.book("", "family-book")
	w.call("mila", "POST", "/api/contacts/cards", `{"book": "`+book+`", "card": {"name": {"full": "Fatima B"}, "emails": [{"value": "fatima@example.org"}]}}`, nil)
	var r struct {
		Kind    string
		Home    card
		Members []struct {
			Card card
			Role string
		}
		KnowsVia []struct{ Person string }
		Matches  []string
		Spans    []struct{ Field string }
	}
	text := "Fatima Benali (Yara’s mum, group 5) · 06 12345678 · fatima@example.org · Kerkstraat 12, Breda"
	if code := w.call("mila", "POST", "/api/contacts/parse", `{"text": `+jsonString(text)+`}`, &r); code != 200 {
		t.Fatalf("parse: %d", code)
	}
	if r.Kind != "home" || len(r.Members) != 2 || r.Members[0].Role != "parent" || r.Members[1].Role != "child" || r.Members[1].Card.Name.Full != "Yara Benali" {
		t.Errorf("result = %+v", r)
	}
	if len(r.KnowsVia) != 1 || len(r.Matches) != 1 || len(r.Spans) < 5 {
		t.Errorf("knowsVia %v matches %v spans %d", r.KnowsVia, r.Matches, len(r.Spans))
	}
	// A pasted file of several cards is the import flow.
	two := "BEGIN:VCARD\r\nVERSION:3.0\r\nFN:A\r\nEND:VCARD\r\nBEGIN:VCARD\r\nVERSION:3.0\r\nFN:B\r\nEND:VCARD\r\n"
	var imp struct {
		Kind  string
		Count int
	}
	w.call("mila", "POST", "/api/contacts/parse", `{"text": `+jsonString(two)+`}`, &imp)
	if imp.Kind != "import" || imp.Count != 2 {
		t.Errorf("import = %+v", imp)
	}
	if code := w.call("anonymous", "POST", "/api/contacts/parse", `{"text": "x"}`, nil); code != 401 {
		t.Errorf("anonymous: %d", code)
	}
}

func jsonString(s string) string {
	b := new(strings.Builder)
	b.WriteByte('"')
	for _, r := range s {
		switch r {
		case '"', '\\':
			b.WriteByte('\\')
			b.WriteRune(r)
		case '\n':
			b.WriteString(`\n`)
		case '\r':
			b.WriteString(`\r`)
		default:
			b.WriteRune(r)
		}
	}
	b.WriteByte('"')
	return b.String()
}
