// @file objects.go
// @description The object side of the client: sync-collection (RFC 6578), a plain ETag listing with the collection's ctag for servers without it, multiget that returns the server's calendar-data and address-data as raw bytes, and PUT and DELETE with If-Match and If-None-Match.
// Used by: connectors/icloud.
//
// The bytes of an object are what the server sent. The XML layer turns a CRLF the server wrote raw into LF, which the store
// writes back as CRLF; nothing else about the text is touched.
package davclient

import (
	"bytes"
	"context"
	"errors"
	"net/url"
	"strings"

	"harbour/internal/dav/davxml"
)

// Entry is one object the server listed: its href (absolute), its ETag, or a deletion.
type Entry struct {
	Href, ETag string
	Deleted    bool
}

// Object is an object with its text.
type Object struct {
	Href, ETag string
	Data       []byte
}

// SyncCollection runs the sync-collection report. An empty token lists everything. A token the server no longer knows is
// ErrTokenInvalid; a collection without the report is ErrNoSync.
func (c *Client) SyncCollection(ctx context.Context, coll, token string) ([]Entry, string, error) {
	var all []Entry
	for range 50 { // a server that truncates its answer (507) is asked again from the token it gave
		body := davxml.Document(davxml.El(davxml.D("sync-collection"), davxml.Txt(davxml.D("sync-token"), token),
			davxml.Txt(davxml.D("sync-level"), "1"), davxml.El(davxml.D("prop"), davxml.El(davxml.D("getetag")))))
		r, err := c.Do(ctx, "REPORT", coll, map[string]string{"Depth": "0"}, body, 400, 403, 405, 409, 412, 501)
		if err != nil {
			return nil, "", err
		}
		if r.Status/100 != 2 {
			if bytes.Contains(r.Body, []byte("valid-sync-token")) {
				return nil, "", ErrTokenInvalid
			}
			return nil, "", ErrNoSync
		}
		rs, next, err := multistatus(r.Body, r.URL)
		if err != nil {
			return nil, "", err
		}
		truncated := false
		for _, rsp := range rs {
			switch {
			case rsp.Status == 507:
				truncated = true
			case sameURL(rsp.Href, coll):
			case rsp.Status == 404:
				all = append(all, Entry{Href: rsp.Href, Deleted: true})
			case rsp.Props[davxml.D("getetag")].Content() != "":
				all = append(all, Entry{Href: rsp.Href, ETag: rsp.Props[davxml.D("getetag")].Content()})
			}
		}
		if next == "" {
			return nil, "", ErrNoSync
		}
		token = next
		if !truncated {
			return all, token, nil
		}
	}
	return all, token, nil
}

// Listing is the ETag listing of a collection and its ctag: what a server without sync-collection offers.
func (c *Client) Listing(ctx context.Context, coll string) ([]Entry, string, error) {
	rs, err := c.propfind(ctx, coll, "1", davxml.El(davxml.D("getetag")), davxml.El(davxml.D("resourcetype")), davxml.El(davxml.CS("getctag")))
	if err != nil {
		return nil, "", err
	}
	var out []Entry
	ctag := ""
	for _, r := range rs {
		if sameURL(r.Href, coll) {
			ctag = r.Props[davxml.CS("getctag")].Content()
			continue
		}
		if rt := r.Props[davxml.D("resourcetype")]; rt != nil && len(rt.Kids) > 0 { // a sub-collection
			continue
		}
		if e := r.Props[davxml.D("getetag")].Content(); e != "" {
			out = append(out, Entry{Href: r.Href, ETag: e})
		}
	}
	return out, ctag, nil
}

// CTag returns the collection's ctag ("" when the server has none).
func (c *Client) CTag(ctx context.Context, coll string) (string, error) {
	rs, err := c.propfind(ctx, coll, "0", davxml.El(davxml.CS("getctag")))
	if err != nil {
		return "", err
	}
	for _, r := range rs {
		if v := r.Props[davxml.CS("getctag")].Content(); v != "" {
			return v, nil
		}
	}
	return "", nil
}

// Multiget reads objects by href in one request. Hrefs the server does not have are left out.
func (c *Client) Multiget(ctx context.Context, coll string, hrefs []string, addressBook bool) ([]Object, error) {
	root, data := davxml.C("calendar-multiget"), davxml.C("calendar-data")
	if addressBook {
		root, data = davxml.CR("addressbook-multiget"), davxml.CR("address-data")
	}
	kids := []*davxml.Elem{davxml.El(davxml.D("prop"), davxml.El(davxml.D("getetag")), davxml.El(data))}
	for _, h := range hrefs {
		kids = append(kids, davxml.Href(PathOf(h)))
	}
	r, err := c.Do(ctx, "REPORT", coll, map[string]string{"Depth": "1"}, davxml.Document(davxml.El(root, kids...)))
	if err != nil {
		return nil, err
	}
	rs, _, err := multistatus(r.Body, r.URL)
	if err != nil {
		return nil, err
	}
	var out []Object
	for _, rsp := range rs {
		d := rsp.Props[data]
		if d == nil || d.Text == "" {
			continue
		}
		out = append(out, Object{Href: rsp.Href, ETag: rsp.Props[davxml.D("getetag")].Content(), Data: []byte(d.Text)})
	}
	return out, nil
}

// Put writes an object: a create (ifMatch empty, If-None-Match: *) or an update (If-Match). It returns the new ETag, asking
// for it when the server did not send one (Apple rewrites some objects and answers without).
func (c *Client) Put(ctx context.Context, target string, data []byte, ifMatch string, addressBook bool) (string, error) {
	ct := "text/calendar; charset=utf-8"
	if addressBook {
		ct = "text/vcard; charset=utf-8"
	}
	hdr := map[string]string{"Content-Type": ct}
	if ifMatch == "" {
		hdr["If-None-Match"] = "*"
	} else {
		hdr["If-Match"] = ifMatch
	}
	r, err := c.Do(ctx, "PUT", target, hdr, data)
	if err != nil {
		return "", err
	}
	if tag := r.Header.Get("ETag"); tag != "" {
		return tag, nil
	}
	return c.ETag(ctx, target)
}

// Delete removes an object; one that is already gone is fine.
func (c *Client) Delete(ctx context.Context, target, ifMatch string) error {
	hdr := map[string]string{}
	if ifMatch != "" {
		hdr["If-Match"] = ifMatch
	}
	_, err := c.Do(ctx, "DELETE", target, hdr, nil)
	if errors.Is(err, ErrNotFound) {
		return nil
	}
	return err
}

// ETag asks for an object's current ETag.
func (c *Client) ETag(ctx context.Context, target string) (string, error) {
	rs, err := c.propfind(ctx, target, "0", davxml.El(davxml.D("getetag")))
	if err != nil {
		return "", err
	}
	for _, r := range rs {
		if v := r.Props[davxml.D("getetag")].Content(); v != "" {
			return v, nil
		}
	}
	return "", nil
}

// sameURL compares two hrefs by host and path, ignoring a trailing slash.
func sameURL(a, b string) bool {
	ua, ub := parse(a), parse(b)
	return strings.EqualFold(ua.Host, ub.Host) && strings.TrimRight(ua.Path, "/") == strings.TrimRight(ub.Path, "/")
}

// PathOf is the escaped path of an absolute href: what the framework stores as an object's remote id.
func PathOf(href string) string {
	u, err := url.Parse(href)
	if err != nil {
		return href
	}
	return u.EscapedPath()
}
