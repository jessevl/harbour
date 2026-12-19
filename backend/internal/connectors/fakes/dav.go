// @file dav.go
// @description The fake CalDAV and CardDAV server: iCloud (caldav.icloud.com, contacts.icloud.com and the pNN hosts the home sets move to) and any other server (dav.fake.harbour.test). Basic auth with an app password, principal and home discovery, collections with sync tokens and ctags, sync-collection, multiget, PUT and DELETE with ETags, and the controls tests use.
// Used by: transport.go (the hosts), the icloud, connectors and server tests, HARBOUR_FAKE=1.
//
// Behaves as RFC 4791, 6352, 6578 and 6764 say, and as Apple does where it differs from other servers: the account's home sets
// are on a p42 host (caldav.icloud.com only names the principal), a Reminders list is a calendar that holds VTODO only, and a
// PUT may be answered without an ETag. Where it differs from a real server: every id is a readable string, and one account
// (mila, any user name) is served.
package fakes

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"io"
	"net/http"
	"regexp"
	"sort"
	"strings"
	"sync"
)

// DAVWrite is one write the fake received.
type DAVWrite struct{ Method, Path, IfMatch, IfNoneMatch string }

type davObject struct {
	data    []byte
	etag    string
	changed int
}

type davColl struct {
	path, name, color string
	book              bool
	comps             []string
	seq               int
	objects           map[string]*davObject
	tombs             map[string]int // name -> seq of its deletion
}

// DAV is the fake. It is safe for concurrent use.
type DAV struct {
	// Apple moves the home sets to p42 hosts, as iCloud does.
	Apple bool

	mu          sync.Mutex
	password    string // "" accepts any app-password-shaped one (xxxx-xxxx-xxxx-xxxx)
	anyPassword bool   // accept any password (a generic server)
	revoked     bool
	down        bool
	noSync      bool
	noCTag      bool
	noPutETag   bool
	refuse      map[string]bool // object paths whose writes answer 403, as a read-only calendar does
	epoch       int
	colls       map[string]*davColl
	writes      []DAVWrite
	reqs        []string
}

var appPassword = regexp.MustCompile(`^[a-z]{4}-[a-z]{4}-[a-z]{4}-[a-z]{4}$`)

const (
	davPrincipal = "/12345678/principal/"
	davCalHome   = "/12345678/calendars/"
	davBookHome  = "/12345678/carddavhome/"
)

// DAVEvent and DAVCard make the text of an object in the fixtures.
func DAVEvent(uid, summary, start string) []byte {
	return []byte("BEGIN:VCALENDAR\r\nVERSION:2.0\r\nPRODID:-//Fake DAV//EN\r\nBEGIN:VEVENT\r\nUID:" + uid + "\r\nDTSTAMP:20261101T080000Z\r\nDTSTART:" + start +
		"\r\nSUMMARY:" + summary + "\r\nX-FAKE-UNKNOWN;X-PARAM=1:keep this line\r\nEND:VEVENT\r\nEND:VCALENDAR\r\n")
}

func davTodo(uid, summary string) []byte {
	return []byte("BEGIN:VCALENDAR\r\nVERSION:2.0\r\nPRODID:-//Fake DAV//EN\r\nBEGIN:VTODO\r\nUID:" + uid + "\r\nDTSTAMP:20261101T080000Z\r\nSUMMARY:" + summary + "\r\nEND:VTODO\r\nEND:VCALENDAR\r\n")
}

// DAVCard makes a vCard 3.0, as iCloud writes them.
func DAVCard(uid, name string) []byte {
	return []byte("BEGIN:VCARD\r\nVERSION:3.0\r\nUID:" + uid + "\r\nFN:" + name + "\r\nN:" + name + ";;;;\r\nEND:VCARD\r\n")
}

// NewDAV returns the fake with an account that has a calendar "Home" and a "Work" calendar, a Reminders list (VTODO only),
// a calendar that mixes events and tasks, and an address book.
func NewDAV(apple bool) *DAV {
	d := &DAV{Apple: apple, anyPassword: !apple, colls: map[string]*davColl{}}
	d.add(&davColl{path: davCalHome + "home/", name: "Home", color: "#1BADF8FF", comps: []string{"VEVENT"}}, map[string][]byte{
		"e1.ics": DAVEvent("fake-e1@dav", "Dentist", "20261110T100000Z"), "e2.ics": DAVEvent("fake-e2@dav", "Piano lesson", "20261112T160000Z")})
	d.add(&davColl{path: davCalHome + "work/", name: "Work", color: "#FF2968FF", comps: []string{"VEVENT"}}, map[string][]byte{
		"w1.ics": DAVEvent("fake-w1@dav", "Roadmap review", "20261117T090000Z")})
	d.add(&davColl{path: davCalHome + "reminders/", name: "Reminders", color: "#63DA38FF", comps: []string{"VTODO"}}, map[string][]byte{
		"t1.ics": davTodo("fake-t1@dav", "Buy stamps")})
	d.add(&davColl{path: davCalHome + "mixed/", name: "Mixed", color: "#CC73E1FF", comps: []string{"VEVENT", "VTODO"}}, map[string][]byte{
		"m1.ics": DAVEvent("fake-m1@dav", "Parents evening", "20261119T190000Z"), "m2.ics": davTodo("fake-m2@dav", "Sign the form")})
	d.add(&davColl{path: davBookHome + "card/", name: "Contacts", book: true}, map[string][]byte{
		"c1.vcf": DAVCard("fake-c1@dav", "Opa Bakker"), "c2.vcf": DAVCard("fake-c2@dav", "Tante Jet")})
	return d
}

func (d *DAV) add(c *davColl, objs map[string][]byte) {
	c.objects, c.tombs = map[string]*davObject{}, map[string]int{}
	for name, data := range objs {
		c.seq++
		c.objects[name] = &davObject{data: data, etag: etagOf(data, c.seq), changed: c.seq}
	}
	d.colls[c.path] = c
}

func etagOf(data []byte, seq int) string {
	sum := sha256.Sum256(data)
	return fmt.Sprintf(`"%d-%s"`, seq, hex.EncodeToString(sum[:4]))
}

// Unavailable makes the transport refuse connections (Down).
func (d *DAV) Unavailable() bool { d.mu.Lock(); defer d.mu.Unlock(); return d.down }

// Down turns connection refusals on or off.
func (d *DAV) Down(on bool) { d.mu.Lock(); d.down = on; d.mu.Unlock() }

// Password sets the only password the server accepts.
func (d *DAV) Password(p string) { d.mu.Lock(); d.password, d.anyPassword = p, false; d.mu.Unlock() }

// Revoke makes the server refuse every request (the person removed the app password at Apple).
func (d *DAV) Revoke() { d.mu.Lock(); d.revoked = true; d.mu.Unlock() }

// Restore undoes Revoke.
func (d *DAV) Restore() { d.mu.Lock(); d.revoked = false; d.mu.Unlock() }

// NoSyncCollection makes the server answer 501 to sync-collection (a server without RFC 6578).
func (d *DAV) NoSyncCollection(on bool) { d.mu.Lock(); d.noSync = on; d.mu.Unlock() }

// NoCTag makes the server leave getctag out.
func (d *DAV) NoCTag(on bool) { d.mu.Lock(); d.noCTag = on; d.mu.Unlock() }

// NoPutETag makes a PUT answer without an ETag header.
func (d *DAV) NoPutETag(on bool) { d.mu.Lock(); d.noPutETag = on; d.mu.Unlock() }

// RefuseWrites makes every PUT and DELETE of one object answer 403, as a server does for a calendar shared read-only.
func (d *DAV) RefuseWrites(coll, name string) {
	d.mu.Lock()
	defer d.mu.Unlock()
	if d.refuse == nil {
		d.refuse = map[string]bool{}
	}
	d.refuse[strings.TrimRight(coll, "/")+"/"+name] = true
}

// ExpireSyncTokens makes every sync token issued so far invalid (valid-sync-token).
func (d *DAV) ExpireSyncTokens() { d.mu.Lock(); d.epoch++; d.mu.Unlock() }

// Writes returns every PUT and DELETE the server received.
func (d *DAV) Writes() []DAVWrite {
	d.mu.Lock()
	defer d.mu.Unlock()
	return append([]DAVWrite(nil), d.writes...)
}

// Requests returns "METHOD host+path" of every request.
func (d *DAV) Requests() []string {
	d.mu.Lock()
	defer d.mu.Unlock()
	return append([]string(nil), d.reqs...)
}

// Path returns the path of the collection with the name (Home, Work, Reminders, Mixed, Contacts).
func (d *DAV) Path(name string) string {
	d.mu.Lock()
	defer d.mu.Unlock()
	for p, c := range d.colls {
		if c.name == name {
			return p
		}
	}
	return ""
}

// Set creates or replaces an object as if it were edited at the provider; the bytes are kept as they are.
func (d *DAV) Set(coll, name string, data []byte) {
	d.mu.Lock()
	defer d.mu.Unlock()
	d.setLocked(d.colls[coll], name, data)
}

func (d *DAV) setLocked(c *davColl, name string, data []byte) string {
	c.seq++
	delete(c.tombs, name)
	o := &davObject{data: append([]byte(nil), data...), etag: etagOf(data, c.seq), changed: c.seq}
	c.objects[name] = o
	return o.etag
}

// Remove deletes an object as if it were deleted at the provider.
func (d *DAV) Remove(coll, name string) {
	d.mu.Lock()
	defer d.mu.Unlock()
	c := d.colls[coll]
	if _, ok := c.objects[name]; ok {
		c.seq++
		delete(c.objects, name)
		c.tombs[name] = c.seq
	}
}

// Object returns an object's text.
func (d *DAV) Object(coll, name string) ([]byte, bool) {
	d.mu.Lock()
	defer d.mu.Unlock()
	if o, ok := d.colls[coll].objects[name]; ok {
		return append([]byte(nil), o.data...), true
	}
	return nil, false
}

// Names lists a collection's object names, sorted.
func (d *DAV) Names(coll string) []string {
	d.mu.Lock()
	defer d.mu.Unlock()
	var out []string
	for n := range d.colls[coll].objects {
		out = append(out, n)
	}
	sort.Strings(out)
	return out
}

// Control handles the test controls of POST /api/fake/connectors/icloud/{action}.
func (d *DAV) Control(action string) error {
	switch action {
	case "down":
		d.Down(true)
	case "up":
		d.Down(false)
	case "revoke":
		d.Revoke()
	case "restore":
		d.Restore()
	case "change":
		p := d.Path("Home")
		d.Set(p, "e1.ics", DAVEvent("fake-e1@dav", "Dentist (moved)", "20261110T110000Z"))
	default:
		return fmt.Errorf("the dav fake knows down, up, revoke, restore and change")
	}
	return nil
}

// ServeHTTP answers a DAV request.
func (d *DAV) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	var body []byte
	if r.Body != nil {
		body, _ = io.ReadAll(io.LimitReader(r.Body, 8<<20))
	}
	d.mu.Lock()
	defer d.mu.Unlock()
	d.reqs = append(d.reqs, r.Method+" "+r.Host+r.URL.Path)
	_, pass, ok := r.BasicAuth()
	w.Header().Set("DAV", "1, 2, 3, calendar-access, addressbook")
	if strings.HasPrefix(r.URL.Path, "/.well-known/") { // RFC 6764: answered before any sign-in
		http.Redirect(w, r, "/", http.StatusMovedPermanently)
		return
	}
	if !ok || d.revoked || !d.acceptsLocked(pass) {
		w.Header().Set("WWW-Authenticate", `Basic realm="fake dav"`)
		w.WriteHeader(http.StatusUnauthorized)
		return
	}
	switch {
	case r.Method == "PROPFIND":
		d.propfind(w, r, body)
	case r.Method == "REPORT":
		d.report(w, r, body)
	case r.Method == "PUT" || r.Method == "DELETE":
		d.write(w, r, body)
	case r.Method == "GET" || r.Method == "HEAD":
		d.get(w, r)
	default:
		w.WriteHeader(http.StatusMethodNotAllowed)
	}
}

func (d *DAV) acceptsLocked(pass string) bool {
	switch {
	case d.password != "":
		return pass == d.password
	case d.anyPassword:
		return true
	}
	return appPassword.MatchString(pass)
}

// find splits a path into its collection and object name.
func (d *DAV) find(p string) (*davColl, string) {
	for cp, c := range d.colls {
		if p == cp {
			return c, ""
		}
		if rest, ok := strings.CutPrefix(p, cp); ok && !strings.Contains(rest, "/") {
			return c, rest
		}
	}
	return nil, ""
}

func (d *DAV) get(w http.ResponseWriter, r *http.Request) {
	if r.URL.Path == "/" { // the server's front door: well-known redirects end here
		w.WriteHeader(http.StatusOK)
		return
	}
	c, name := d.find(r.URL.Path)
	if c == nil || name == "" || c.objects[name] == nil {
		http.NotFound(w, r)
		return
	}
	o := c.objects[name]
	w.Header().Set("ETag", o.etag)
	_, _ = w.Write(o.data)
}

func (d *DAV) write(w http.ResponseWriter, r *http.Request, body []byte) {
	d.writes = append(d.writes, DAVWrite{Method: r.Method, Path: r.URL.Path, IfMatch: r.Header.Get("If-Match"), IfNoneMatch: r.Header.Get("If-None-Match")})
	c, name := d.find(r.URL.Path)
	if c == nil || name == "" || d.refuse[r.URL.Path] {
		w.WriteHeader(http.StatusForbidden)
		return
	}
	cur := c.objects[name]
	if m := r.Header.Get("If-Match"); m != "" && (cur == nil || cur.etag != m) {
		w.WriteHeader(http.StatusPreconditionFailed)
		return
	}
	if r.Header.Get("If-None-Match") == "*" && cur != nil {
		w.WriteHeader(http.StatusPreconditionFailed)
		return
	}
	if r.Method == "DELETE" {
		if cur == nil {
			w.WriteHeader(http.StatusNotFound)
			return
		}
		c.seq++
		delete(c.objects, name)
		c.tombs[name] = c.seq
		w.WriteHeader(http.StatusNoContent)
		return
	}
	etag := d.setLocked(c, name, body)
	if !d.noPutETag {
		w.Header().Set("ETag", etag)
	}
	if cur == nil {
		w.WriteHeader(http.StatusCreated)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}
