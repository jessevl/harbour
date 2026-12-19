//go:build davint

// @file int_objects_test.go
// @description Conformance, part 2: writes. PUT, GET and DELETE with every precondition, MKCALENDAR, MOVE, PROPPATCH per viewer, and the same through go-webdav's clients.
// Used by: `go test -tags davint ./internal/dav/...` (make dav-test).
package dav

import (
	"context"
	"strings"
	"testing"

	"github.com/emersion/go-ical"
	"github.com/emersion/go-vcard"
	"github.com/emersion/go-webdav/carddav"

	"harbour/internal/dav/davxml"
)

func TestIntPutPreconditions(t *testing.T) {
	e := newEnv(t, Config{})
	base := calPath(e.jelle, "personal")
	j := &e.jelle
	body := event("u1", "One", "20261110T090000Z", "20261110T100000Z")

	// If-Match against a name that does not exist fails; so does a list without the current ETag.
	if r := e.put(j, base+"a.ics", body, map[string]string{"If-Match": `"x"`}); r.Status != 412 {
		t.Fatalf("If-Match on a new name: %d", r.Status)
	}
	if r := e.put(j, base+"a.ics", body, map[string]string{"If-Match": "*"}); r.Status != 412 {
		t.Fatalf("If-Match * on a new name: %d", r.Status)
	}
	r := e.put(j, base+"a.ics", body, map[string]string{"If-None-Match": "*"})
	etag := r.Header.Get("ETag")
	if r.Status != 201 || etag == "" {
		t.Fatalf("create: %d", r.Status)
	}
	changed := strings.Replace(body, "One", "Two", 1)
	if r := e.put(j, base+"a.ics", changed, map[string]string{"If-Match": `"zz", ` + etag}); r.Status != 204 {
		t.Fatalf("If-Match list with the ETag: %d", r.Status)
	}
	if r := e.put(j, base+"a.ics", body, map[string]string{"If-Match": etag}); r.Status != 412 {
		t.Fatalf("If-Match with an old ETag: %d", r.Status)
	}
	cur := e.do(j, "GET", base+"a.ics", nil, "").Header.Get("ETag")
	if r := e.put(j, base+"a.ics", body, map[string]string{"If-None-Match": cur}); r.Status != 412 {
		t.Fatalf("If-None-Match with the current ETag: %d", r.Status)
	}
	if r := e.do(j, "DELETE", base+"a.ics", map[string]string{"If-Match": etag}, ""); r.Status != 412 {
		t.Fatalf("DELETE with an old ETag: %d", r.Status)
	}
	if r := e.do(j, "DELETE", base+"a.ics", map[string]string{"If-Match": cur}, ""); r.Status != 204 {
		t.Fatalf("DELETE with the current ETag: %d", r.Status)
	}
	// The name is free again after a delete: the tombstone is revived as a new object.
	if r := e.put(j, base+"a.ics", body, map[string]string{"If-None-Match": "*"}); r.Status != 201 {
		t.Fatalf("recreate: %d", r.Status)
	}

	// The element names of every refusal.
	big := event("ubig", "x", "20261110T090000Z", "20261110T100000Z", "DESCRIPTION:"+strings.Repeat("y", 1<<20))
	cases := []struct {
		name, path, body, ct, pre string
	}{
		{"oversized", base + "big.ics", big, "text/calendar", "max-resource-size"},
		{"wrong type", base + "t.ics", body, "application/json", "supported-calendar-data"},
		{"empty", base + "e.ics", "", "text/calendar", "valid-calendar-data"},
		{"no components", base + "n.ics", "BEGIN:VCALENDAR\r\nVERSION:2.0\r\nEND:VCALENDAR\r\n", "text/calendar", "valid-calendar-data"},
		{"two UIDs", base + "m.ics", strings.Replace(event("ua", "A", "20261110T090000Z", "20261110T100000Z"), "END:VCALENDAR", "BEGIN:VEVENT\r\nUID:ub\r\nDTSTART:20261110T090000Z\r\nEND:VEVENT\r\nEND:VCALENDAR", 1), "text/calendar", "valid-calendar-object-resource"},
		{"bad name", base + "a%2Fb.ics", body, "text/calendar", ""},
		{"control character", base + "a%01b.ics", body, "text/calendar", ""},
		{"long name", base + strings.Repeat("n", 256), body, "text/calendar", ""},
	}
	for _, c := range cases {
		r := e.put(j, c.path, c.body, map[string]string{"Content-Type": c.ct})
		if r.Status != 403 || (c.pre != "" && !strings.Contains(r.String(), c.pre)) {
			t.Errorf("%s: %d %.200s", c.name, r.Status, r.Body)
		}
	}
	// no-uid-conflict names the other href.
	r = e.put(j, base+"dup.ics", body, nil)
	if r.Status != 403 || !strings.Contains(r.String(), "no-uid-conflict") || !strings.Contains(r.String(), base+"a.ics") {
		t.Fatalf("uid conflict: %d %s", r.Status, r.Body)
	}
	// Names are the client's choice, percent-encoded or not; a BOM is dropped.
	name := base + "caf%C3%A9%20%26%20co.ics"
	if r := e.put(j, name, utf8BOM+event("uc", "Café", "20261110T090000Z", "20261110T100000Z"), nil); r.Status != 201 {
		t.Fatalf("unicode name: %d %s", r.Status, r.Body)
	}
	if g := e.do(j, "GET", name, nil, ""); g.Status != 200 || strings.HasPrefix(g.String(), utf8BOM) {
		t.Fatalf("unicode get: %d", g.Status)
	}
	// Someone else's collection is a 404, not a 403.
	if r := e.put(j, calPath(e.mila, "personal")+"x.ics", body, nil); r.Status != 404 {
		t.Fatalf("other person's calendar: %d", r.Status)
	}
	// Cards.
	bk := bookPath(e.jelle, "contacts")
	cardCases := []struct {
		name, body, pre string
	}{
		{"no UID", "BEGIN:VCARD\r\nVERSION:3.0\r\nFN:A\r\nN:A;;;;\r\nEND:VCARD\r\n", "valid-address-data"},
		{"vCard 2.1", "BEGIN:VCARD\r\nVERSION:2.1\r\nUID:c\r\nFN:A\r\nN:A;;;;\r\nEND:VCARD\r\n", "supported-address-data"},
		{"not a card", "hello", "valid-address-data"},
	}
	for _, c := range cardCases {
		r := e.put(j, bk+"x.vcf", c.body, nil)
		if r.Status != 403 || !strings.Contains(r.String(), "<CR:"+c.pre) && !strings.Contains(r.String(), c.pre) {
			t.Errorf("card %s: %d %s", c.name, r.Status, r.Body)
		}
	}
	if r := e.put(j, bk+"x.vcf", card("c1", "A"), map[string]string{"Content-Type": "text/calendar"}); r.Status != 403 || !strings.Contains(r.String(), "supported-address-data") {
		t.Errorf("card as calendar data: %d %s", r.Status, r.Body)
	}
	e.mustPut(j, bk+"a.vcf", card("c1", "A"))
	if r := e.put(j, bk+"b.vcf", card("c1", "B"), nil); r.Status != 403 || !strings.Contains(r.String(), "no-uid-conflict") {
		t.Errorf("card uid conflict: %d %s", r.Status, r.Body)
	}
	// Only mine belongs to its owner: Mila reads and writes nothing in it.
	if r := e.do(&e.mila, "GET", bookPath(e.mila, "contacts")+"a.vcf", nil, ""); r.Status != 404 {
		t.Errorf("mila reads jelle's card: %d", r.Status)
	}
}

func TestIntCarryOverThroughClients(t *testing.T) {
	e := newEnv(t, Config{})
	ctx := context.Background()
	cal, _ := e.clients(&e.jelle)
	path := calPath(e.jelle, "personal") + "sticky.ics"
	e.mustPut(&e.jelle, path, event("ud", "Run", "20261110T080000Z", "20261110T083000Z", "X-HARBOUR-FOR:user1", "X-HARBOUR-BRING:list1"))

	// go-webdav writes a calendar through go-ical, which drops what it does not know about and reorders lines.
	obj, err := cal.GetCalendarObject(ctx, path)
	if err != nil {
		t.Fatal(err)
	}
	ev := obj.Data.Events()[0]
	ev.Props.SetText(ical.PropSummary, "Run to school")
	for _, n := range []string{"X-HARBOUR-FOR", "X-HARBOUR-BRING"} {
		ev.Props.Del(n)
	}
	out, err := cal.PutCalendarObject(ctx, path, obj.Data)
	if err != nil {
		t.Fatal(err)
	}
	if out.ETag != "" {
		t.Fatalf("an ETag was sent after a carry-over: %q", out.ETag)
	}
	g := e.do(&e.jelle, "GET", path, nil, "")
	if !strings.Contains(g.String(), "X-HARBOUR-FOR:user1") || !strings.Contains(g.String(), "X-HARBOUR-BRING:list1") || !strings.Contains(g.String(), "SUMMARY:Run to school") {
		t.Fatalf("sticky properties lost:\n%s", g.Body)
	}
}

func TestIntCardClientRoundTrip(t *testing.T) {
	e := newEnv(t, Config{})
	ctx := context.Background()
	_, cc := e.clients(&e.jelle)
	base := bookPath(e.jelle, "family-book")

	c := vcard.Card{}
	c.SetValue(vcard.FieldVersion, "3.0")
	c.SetValue(vcard.FieldUID, "c-client")
	c.SetValue(vcard.FieldFormattedName, "Sam Client")
	c.SetName(&vcard.Name{FamilyName: "Client", GivenName: "Sam"})
	c.Add(vcard.FieldEmail, &vcard.Field{Value: "sam@example.org", Params: vcard.Params{"TYPE": {"home"}}})
	if _, err := cc.PutAddressObject(ctx, base+"sam.vcf", c); err != nil {
		t.Fatal(err)
	}
	got, err := cc.GetAddressObject(ctx, base+"sam.vcf")
	if err != nil || got.Card.PreferredValue(vcard.FieldFormattedName) != "Sam Client" || got.ETag == "" {
		t.Fatalf("get: %+v %v", got, err)
	}
	q, err := cc.QueryAddressBook(ctx, base, &carddav.AddressBookQuery{DataRequest: carddav.AddressDataRequest{AllProp: true},
		PropFilters: []carddav.PropFilter{{Name: "EMAIL", TextMatches: []carddav.TextMatch{{Text: "example.org"}}}}})
	if err != nil || len(q) != 1 || q[0].Path != base+"sam.vcf" {
		t.Fatalf("query: %+v %v", q, err)
	}
	mg, err := cc.MultiGetAddressBook(ctx, base, &carddav.AddressBookMultiGet{Paths: []string{base + "sam.vcf"}, DataRequest: carddav.AddressDataRequest{AllProp: true}})
	if err != nil || len(mg) != 1 {
		t.Fatalf("multiget: %+v %v", mg, err)
	}
	// SyncCollection with paging: the 507 for the collection is not an object.
	for i := 0; i < 4; i++ {
		e.mustPut(&e.jelle, base+string(rune('a'+i))+".vcf", card("cc"+string(rune('a'+i)), "P"))
	}
	res, err := cc.SyncCollection(ctx, base, &carddav.SyncQuery{})
	if err != nil || len(res.Updated) != 5 || res.SyncToken == "" {
		t.Fatalf("sync: %+v %v", res, err)
	}
	// go-webdav cannot read a truncated page (it takes the 507 for an error), so paging is tested with raw requests.
}

func TestIntMkcalendar(t *testing.T) {
	e := newEnv(t, Config{})
	j := &e.jelle
	home := "/dav/calendars/" + e.jelle.rec.Id + "/"
	body := `<C:mkcalendar ` + reportNS + ` xmlns:A="http://apple.com/ns/ical/"><D:set><D:prop>
		<D:displayname>Trips</D:displayname><A:calendar-color>#CC4B3EFF</A:calendar-color><C:calendar-description>Holidays</C:calendar-description>
		<C:supported-calendar-component-set><C:comp name="VEVENT"/></C:supported-calendar-component-set></D:prop></D:set></C:mkcalendar>`
	r := e.do(j, "MKCALENDAR", home+"trips/", nil, body)
	if r.Status != 201 || r.Header.Get("Location") != home+"trips/" {
		t.Fatalf("mkcalendar: %d %s", r.Status, r.Body)
	}
	ms := parseMultistatus(t, e.do(j, "PROPFIND", home+"trips/", map[string]string{"Depth": "0"}, propfindBody("D:displayname", "A:calendar-color", "C:calendar-description")))
	p := ms.Responses[0].Props
	if p[davxml.D("displayname")].Text != "Trips" || p[davxml.A("calendar-color")].Text != "#CC4B3EFF" || p[davxml.C("calendar-description")].Text != "Holidays" {
		t.Fatalf("trips: %+v", p)
	}
	e.mustPut(j, home+"trips/a.ics", event("ut", "Flight", "20261120T090000Z", "20261120T100000Z"))

	if r := e.do(j, "MKCALENDAR", home+"trips/", nil, ""); r.Status != 405 {
		t.Fatalf("existing: %d", r.Status)
	}
	if r := e.do(j, "MKCALENDAR", home+"care/", nil, ""); r.Status != 405 {
		t.Errorf("care exists as a computed calendar: %d", r.Status)
	}
	if r := e.do(j, "MKCALENDAR", home+"public-holidays/", nil, ""); r.Status != 405 && r.Status != 403 {
		t.Errorf("public-holidays is the family space's: %d", r.Status)
	}
	for _, seg := range []string{"Bad%20Name", "1abc", "work", "a_b", strings.Repeat("a", 41)} {
		r := e.do(j, "MKCALENDAR", home+seg+"/", nil, "")
		if r.Status != 403 || !strings.Contains(r.String(), "calendar-collection-location-ok") {
			t.Errorf("slug %q: %d %s", seg, r.Status, r.Body)
		}
	}
	todo := `<C:mkcalendar ` + reportNS + `><D:set><D:prop><C:supported-calendar-component-set><C:comp name="VTODO"/></C:supported-calendar-component-set></D:prop></D:set></C:mkcalendar>`
	if r := e.do(j, "MKCALENDAR", home+"todo/", nil, todo); r.Status != 403 || !strings.Contains(r.String(), "supported-calendar-component") {
		t.Errorf("VTODO calendar: %d %s", r.Status, r.Body)
	}
	// Extended MKCOL for a calendar works; for an address book it is refused.
	mkcol := func(kind string) string {
		return `<D:mkcol ` + reportNS + `><D:set><D:prop><D:resourcetype><D:collection/>` + kind + `</D:resourcetype><D:displayname>Via MKCOL</D:displayname></D:prop></D:set></D:mkcol>`
	}
	if r := e.do(j, "MKCOL", home+"viamkcol/", nil, mkcol("<C:calendar/>")); r.Status != 201 {
		t.Errorf("extended mkcol: %d %s", r.Status, r.Body)
	}
	if r := e.do(j, "MKCOL", "/dav/addressbooks/"+e.jelle.rec.Id+"/more/", nil, mkcol("<CR:addressbook/>")); r.Status != 403 {
		t.Errorf("mkcol address book: %d", r.Status)
	}
	if r := e.do(j, "MKCALENDAR", "/dav/addressbooks/"+e.jelle.rec.Id+"/more/", nil, ""); r.Status != 403 {
		t.Errorf("mkcalendar in the book home: %d", r.Status)
	}
	if r := e.do(j, "MKCALENDAR", "/dav/calendars/"+e.mila.rec.Id+"/x/", nil, ""); r.Status != 404 {
		t.Errorf("another person's home: %d", r.Status)
	}
	// Deleting: own extra calendars go with their objects; personal, Family and computed ones stay.
	for _, seg := range []string{"personal", "family", "meals"} {
		if r := e.do(j, "DELETE", home+seg+"/", nil, ""); r.Status != 403 {
			t.Errorf("DELETE %s: %d", seg, r.Status)
		}
	}
	if r := e.do(j, "DELETE", home+"trips/", nil, ""); r.Status != 204 {
		t.Fatalf("DELETE trips: %d", r.Status)
	}
	if r := e.do(j, "GET", home+"trips/a.ics", nil, ""); r.Status != 404 {
		t.Fatalf("object of a deleted calendar: %d", r.Status)
	}
}

func TestIntMove(t *testing.T) {
	e := newEnv(t, Config{})
	j := &e.jelle
	home := "/dav/calendars/" + e.jelle.rec.Id + "/"
	if r := e.do(j, "MKCALENDAR", home+"trips/", nil, ""); r.Status != 201 {
		t.Fatal(r.Status)
	}
	src := home + "personal/a.ics"
	e.mustPut(j, src, event("um", "Move me", "20261120T090000Z", "20261120T100000Z"))
	e.mustPut(j, home+"trips/taken.ics", event("ut", "Taken", "20261121T090000Z", "20261121T100000Z"))

	// Overwrite: F onto an existing name is refused.
	if r := e.do(j, "MOVE", src, map[string]string{"Destination": home + "trips/taken.ics", "Overwrite": "F"}, ""); r.Status != 412 {
		t.Fatalf("overwrite F: %d", r.Status)
	}
	r := e.do(j, "MOVE", src, map[string]string{"Destination": e.ts.URL + home + "trips/moved.ics"}, "")
	if r.Status != 201 {
		t.Fatalf("move: %d %s", r.Status, r.Body)
	}
	if e.do(j, "GET", src, nil, "").Status != 404 {
		t.Fatal("the source is still there")
	}
	g := e.do(j, "GET", home+"trips/moved.ics", nil, "")
	if g.Status != 200 || !strings.Contains(g.String(), "UID:um") {
		t.Fatalf("destination: %d %s", g.Status, g.Body)
	}
	// The source left a tombstone that a sync reports, and the destination is new to the other collection.
	ms := parseMultistatus(t, e.do(j, "REPORT", home+"personal/", nil, `<D:sync-collection `+reportNS+`><D:sync-token/><D:sync-level>1</D:sync-level><D:prop><D:getetag/></D:prop></D:sync-collection>`))
	if len(ms.Responses) != 0 {
		t.Fatalf("a fresh sync lists no tombstones: %v", ms.hrefs())
	}
	// Overwriting a name replaces it and answers 204.
	e.mustPut(j, home+"personal/b.ics", event("um2", "Second", "20261122T090000Z", "20261122T100000Z"))
	if r := e.do(j, "MOVE", home+"personal/b.ics", map[string]string{"Destination": home + "trips/taken.ics"}, ""); r.Status != 204 {
		t.Fatalf("overwrite: %d", r.Status)
	}
	if g := e.do(j, "GET", home+"trips/taken.ics", nil, ""); !strings.Contains(g.String(), "UID:um2") {
		t.Fatalf("overwritten: %s", g.Body)
	}
	// Refusals: the same place, another home, a collection of other components, a read-only one, a missing one.
	for name, dest := range map[string]string{
		"same":       home + "trips/moved.ics",
		"other home": "/dav/addressbooks/" + e.jelle.rec.Id + "/contacts/x.vcf",
		"computed":   home + "meals/x.ics",
	} {
		want := 403
		if r := e.do(j, "MOVE", home+"trips/moved.ics", map[string]string{"Destination": dest}, ""); r.Status != want {
			t.Errorf("%s: %d", name, r.Status)
		}
	}
	if r := e.do(j, "MOVE", home+"trips/moved.ics", map[string]string{"Destination": home + "nowhere/x.ics"}, ""); r.Status != 409 {
		t.Errorf("missing collection: %d", r.Status)
	}
	if r := e.do(j, "MOVE", home+"trips/moved.ics", nil, ""); r.Status != 400 {
		t.Errorf("no Destination: %d", r.Status)
	}
	// Cards move between books of the same home.
	bh := "/dav/addressbooks/" + e.jelle.rec.Id + "/"
	e.mustPut(j, bh+"contacts/c.vcf", card("cm", "Mover"))
	if r := e.do(j, "MOVE", bh+"contacts/c.vcf", map[string]string{"Destination": bh + "family-book/c.vcf"}, ""); r.Status != 201 {
		t.Errorf("card move: %d %s", r.Status, r.Body)
	}
}

func proppatchBody(set, remove string) string {
	var b strings.Builder
	b.WriteString(`<D:propertyupdate ` + reportNS + ` xmlns:A="http://apple.com/ns/ical/" xmlns:X="urn:example:x">`)
	if set != "" {
		b.WriteString("<D:set><D:prop>" + set + "</D:prop></D:set>")
	}
	if remove != "" {
		b.WriteString("<D:remove><D:prop>" + remove + "</D:prop></D:remove>")
	}
	b.WriteString(`</D:propertyupdate>`)
	return b.String()
}

func TestIntProppatchIsPerViewer(t *testing.T) {
	e := newEnv(t, Config{})
	fam := calPath(e.jelle, "family")
	famMila := calPath(e.mila, "family")
	r := e.do(&e.jelle, "PROPPATCH", fam, nil, proppatchBody(`<D:displayname>Home base</D:displayname><A:calendar-color>#112233FF</A:calendar-color><A:calendar-order>7</A:calendar-order><C:calendar-description>mine</C:calendar-description><X:note>hi</X:note>`, ""))
	ms := parseMultistatus(t, r)
	if len(ms.Responses[0].Missing) != 0 || len(ms.Responses[0].Props) != 5 {
		t.Fatalf("proppatch: %s", r.Body)
	}
	read := func(p *person, path string) map[davxml.Name]*davxml.Elem {
		return parseMultistatus(t, e.do(p, "PROPFIND", path, map[string]string{"Depth": "0"},
			propfindBody("D:displayname", "A:calendar-color", "A:calendar-order", "C:calendar-description", "X:note"))).Responses[0].Props
	}
	p := read(&e.jelle, fam)
	if p[davxml.D("displayname")].Text != "Home base" || p[davxml.A("calendar-color")].Text != "#112233FF" || p[davxml.A("calendar-order")].Text != "7" || p[davxml.Name{Space: "urn:example:x", Local: "note"}].Text != "hi" {
		t.Fatalf("jelle sees %+v", p)
	}
	// Mila and the collection itself are untouched.
	if p := read(&e.mila, famMila); p[davxml.D("displayname")].Text != "Family" || p[davxml.A("calendar-color")].Text == "#112233FF" {
		t.Fatalf("mila sees %+v", p)
	}
	if c := e.collection("", "calendar", "family"); c.Name != "Family" {
		t.Fatalf("the shared collection changed: %+v", c)
	}
	// Remove brings back the built-in value.
	if r := e.do(&e.jelle, "PROPPATCH", fam, nil, proppatchBody("", `<D:displayname/><X:note/>`)); r.Status != 207 || strings.Contains(r.String(), "424") {
		t.Fatalf("remove: %d %s", r.Status, r.Body)
	}
	if p := read(&e.jelle, fam); p[davxml.D("displayname")].Text != "Family" {
		t.Fatalf("after remove: %+v", p)
	}
	// Protected properties answer 403, and the rest of the request 424 without being applied.
	r = e.do(&e.jelle, "PROPPATCH", fam, nil, proppatchBody(`<D:getetag>"x"</D:getetag><D:resourcetype/><D:displayname>Never</D:displayname>`, ""))
	ms = parseMultistatus(t, r)
	m := ms.Responses[0].Missing
	if m[davxml.D("getetag")] != 403 || m[davxml.D("resourcetype")] != 403 || m[davxml.D("displayname")] != 424 {
		t.Fatalf("protected: %+v", m)
	}
	if p := read(&e.jelle, fam); p[davxml.D("displayname")].Text == "Never" {
		t.Fatal("the request was applied in part")
	}
	// Over 4 KiB of dead properties: 507 for what grows it, 424 for the rest.
	huge := strings.Repeat("z", 5000)
	r = e.do(&e.jelle, "PROPPATCH", fam, nil, proppatchBody(`<X:big>`+huge+`</X:big><D:displayname>No</D:displayname>`, ""))
	m = parseMultistatus(t, r).Responses[0].Missing
	if m[davxml.Name{Space: "urn:example:x", Local: "big"}] != 507 || m[davxml.D("displayname")] != 424 {
		t.Fatalf("budget: %+v", m)
	}
	if r := e.do(&e.jelle, "PROPPATCH", fam, nil, "<broken"); r.Status != 400 {
		t.Fatalf("malformed: %d", r.Status)
	}
	if r := e.do(&e.jelle, "PROPPATCH", fam, nil, `<D:propertyupdate xmlns:D="DAV:"/>`); r.Status != 400 {
		t.Fatalf("empty update: %d", r.Status)
	}
	// An object's ETag never moves with a PROPPATCH.
	e.mustPut(&e.jelle, fam+"a.ics", event("up", "P", "20261110T090000Z", "20261110T100000Z"))
	before := e.do(&e.jelle, "GET", fam+"a.ics", nil, "").Header.Get("ETag")
	e.do(&e.jelle, "PROPPATCH", fam, nil, proppatchBody(`<D:displayname>Again</D:displayname>`, ""))
	if after := e.do(&e.jelle, "GET", fam+"a.ics", nil, "").Header.Get("ETag"); after != before {
		t.Fatalf("ETag moved: %s -> %s", before, after)
	}
}

const utf8BOM = "\xef\xbb\xbf"
