// @file dav_edit_test.go
// @description Editing a card end to end: an iPhone card (the iOS golden person.vcf) is put over CardDAV, its phone number is edited through the API, and a sync-collection REPORT and a GET then show the new ETag and the new TEL with every unknown property of the card intact. A delete shows as a 404 in the next sync.
package contacts_test

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"regexp"
	"strings"
	"testing"

	"harbour/internal/dav"
	"harbour/internal/devices"
	"harbour/internal/household"
	"harbour/internal/visibility"
)

func TestEditedPhoneReachesAnIPhoneOverCardDAV(t *testing.T) {
	w := newWorld(t, false)
	golden, err := os.ReadFile("../calstore/testdata/clients/ios/person.vcf")
	if err != nil {
		t.Fatal(err)
	}
	app := w.srv.App
	vis := visibility.New(app, w.store)
	devs := devices.New(app, func() string { return "https://home.test" })
	rec, err := app.FindRecordById("users", w.ids["mila"])
	if err != nil {
		t.Fatal(err)
	}
	owner := &household.Person{ID: rec.Id, Role: household.Role(rec.GetString("role")), Admin: rec.GetBool("admin"), Email: rec.Email()}
	dev, err := devs.Create(context.Background(), owner, devices.CreateInput{Name: "iPhone", Platform: "ios", Books: "all"})
	if err != nil {
		t.Fatal(err)
	}
	srv, err := dav.New(app, w.store, vis, devs, dav.Config{})
	if err != nil {
		t.Fatal(err)
	}
	ts := httptest.NewServer(srv)
	t.Cleanup(ts.Close)
	do := func(method, path, body string, headers map[string]string) (int, string, http.Header) {
		t.Helper()
		req, _ := http.NewRequest(method, ts.URL+path, strings.NewReader(body))
		req.SetBasicAuth(rec.Email(), dev.Password)
		for k, v := range headers {
			req.Header.Set(k, v)
		}
		res, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		defer res.Body.Close()
		b, _ := io.ReadAll(res.Body)
		return res.StatusCode, string(b), res.Header
	}
	base := "/dav/addressbooks/" + rec.Id + "/family-book/"
	href := base + "fatima.vcf"
	if code, b, _ := do("PUT", href, string(golden), map[string]string{"Content-Type": "text/vcard; charset=utf-8"}); code != 201 {
		t.Fatalf("PUT: %d %s", code, b)
	}
	syncBody := func(token string) string {
		return `<D:sync-collection xmlns:D="DAV:"><D:sync-token>` + token + `</D:sync-token><D:sync-level>1</D:sync-level><D:prop><D:getetag/></D:prop></D:sync-collection>`
	}
	tokenRe := regexp.MustCompile(`<[^>]*sync-token>([^<]*)<`)
	etagRe := regexp.MustCompile(`<[^>]*getetag>([^<]*)<`)
	code, first, _ := do("REPORT", base, syncBody(""), map[string]string{"Content-Type": "application/xml"})
	if code != 207 || !strings.Contains(first, "fatima.vcf") {
		t.Fatalf("first sync: %d %s", code, first)
	}
	token, oldETag := tokenRe.FindStringSubmatch(first)[1], strings.ReplaceAll(etagRe.FindStringSubmatch(first)[1], "&#34;", `"`)

	// The edit, through the API, as the app sends it: add a mobile number.
	var changes struct{ Upserts []card }
	book := w.book("", "family-book")
	w.call("mila", "GET", "/api/contacts/changes?book="+book, "", &changes)
	var id string
	for _, c := range changes.Upserts {
		if c.Href == "fatima.vcf" {
			id = c.ID
		}
	}
	if id == "" {
		t.Fatalf("the card is not in the app's copy: %+v", changes.Upserts)
	}
	patch := `{"changes": {"phones": {"from": [{"value": "+31 6 12345678", "types": ["cell", "voice"], "pref": true}, {"value": "010 123 4567"}], "to": [{"value": "+31 6 12345678", "types": ["cell", "voice"], "pref": true}, {"value": "010 123 4567"}, {"value": "+31 6 55501234", "types": ["cell"]}]}}}`
	var out struct{ Card card }
	if c := w.call("mila", "PATCH", "/api/contacts/cards/"+id, patch, &out); c != 200 || out.Card.ETag == "" {
		t.Fatalf("patch: %d", c)
	}

	code, second, _ := do("REPORT", base, syncBody(token), map[string]string{"Content-Type": "application/xml"})
	if code != 207 || !strings.Contains(second, "fatima.vcf") {
		t.Fatalf("second sync: %d %s", code, second)
	}
	newETag := strings.ReplaceAll(etagRe.FindStringSubmatch(second)[1], "&#34;", `"`)
	if newETag == oldETag {
		t.Fatalf("the ETag did not change: %s", newETag)
	}
	code, text, hdr := do("GET", href, "", nil)
	if code != 200 || hdr.Get("ETag") != newETag {
		t.Fatalf("GET: %d etag %q, sync said %q", code, hdr.Get("ETag"), newETag)
	}
	unfolded := strings.ReplaceAll(strings.ReplaceAll(text, "\r\n ", ""), "\r\n", "\n")
	for _, want := range []string{"+31 6 55501234", "item1.X-ABLabel:_$!<Home>!$_", "item2.X-ABLabel:school", "X-ABUID:5F3C8F2A-6B1D-4C2E-9A47-3D8E1F0B2C4D", "X-APPLE-OMIT-YEAR=1604", "PHOTO;ENCODING=b", "UID:9a8b7c6d-5e4f-4a3b-8c2d-1e0f9a8b7c6d", "NOTE:Class 4B"} {
		if !strings.Contains(unfolded, want) {
			t.Errorf("the card lost %q:\n%s", want, text)
		}
	}

	// Deleting from the app reaches the phone as a removal.
	token = tokenRe.FindStringSubmatch(second)[1]
	if c := w.call("mila", "DELETE", "/api/contacts/cards/"+id, "", nil, "If-Match", out.Card.ETag); c != 204 {
		t.Fatalf("delete: %d", c)
	}
	code, third, _ := do("REPORT", base, syncBody(token), map[string]string{"Content-Type": "application/xml"})
	if code != 207 || !strings.Contains(third, "fatima.vcf") || !strings.Contains(third, "404") {
		t.Fatalf("delete sync: %d %s", code, third)
	}
}
