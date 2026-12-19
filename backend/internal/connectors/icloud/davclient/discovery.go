// @file discovery.go
// @description Finding where an account's calendars and address books are: the current-user-principal, the calendar-home-set or addressbook-home-set (which Apple moves to a pNN host), and the collections of a home with their names, colours and supported components.
// Used by: connectors/icloud (connect and the list of collections).
package davclient

import (
	"context"
	"strings"

	"harbour/internal/dav/davxml"
)

// Collection is a calendar or address book.
type Collection struct {
	URL         string // absolute
	Name        string
	Color       string
	Components  []string // supported-calendar-component-set; empty for an address book
	AddressBook bool
}

// HasComponent reports whether the calendar holds a component type ("VEVENT"). An absent set means the server allows all.
func (c Collection) HasComponent(name string) bool {
	if len(c.Components) == 0 {
		return !c.AddressBook
	}
	for _, x := range c.Components {
		if strings.EqualFold(x, name) {
			return true
		}
	}
	return false
}

// Principal asks base for the current user's principal and returns its absolute URL. A server that does not say
// treats base itself as the principal.
func (c *Client) Principal(ctx context.Context, base string) (string, error) {
	rs, err := c.propfind(ctx, base, "0", davxml.El(davxml.D("current-user-principal")))
	if err != nil {
		return "", err
	}
	for _, r := range rs {
		if p := hrefOf(r.Props[davxml.D("current-user-principal")]); p != "" {
			return resolve(parse(r.Href), p), nil
		}
	}
	return base, nil
}

// Home returns the calendar-home-set (or addressbook-home-set) of a principal as an absolute URL.
func (c *Client) Home(ctx context.Context, principal string, addressBook bool) (string, error) {
	name := davxml.C("calendar-home-set")
	if addressBook {
		name = davxml.CR("addressbook-home-set")
	}
	rs, err := c.propfind(ctx, principal, "0", davxml.El(name))
	if err != nil {
		return "", err
	}
	for _, r := range rs {
		if h := hrefOf(r.Props[name]); h != "" {
			return resolve(parse(r.Href), h), nil
		}
	}
	return "", ErrNotFound
}

// Collections lists the calendars or address books in a home.
func (c *Client) Collections(ctx context.Context, home string, addressBook bool) ([]Collection, error) {
	rs, err := c.propfind(ctx, home, "1", davxml.El(davxml.D("resourcetype")), davxml.El(davxml.D("displayname")),
		davxml.El(davxml.A("calendar-color")), davxml.El(davxml.C("supported-calendar-component-set")))
	if err != nil {
		return nil, err
	}
	var out []Collection
	for _, r := range rs {
		rt := r.Props[davxml.D("resourcetype")]
		isCal, isBook := rt.Child(davxml.C("calendar")) != nil, rt.Child(davxml.CR("addressbook")) != nil
		if (addressBook && !isBook) || (!addressBook && !isCal) {
			continue
		}
		col := Collection{URL: r.Href, Name: r.Props[davxml.D("displayname")].Content(), Color: r.Props[davxml.A("calendar-color")].Content(), AddressBook: addressBook}
		for _, comp := range r.Props[davxml.C("supported-calendar-component-set")].Children(davxml.C("comp")) {
			col.Components = append(col.Components, comp.Attr("name"))
		}
		if col.Name == "" {
			col.Name = lastSegment(r.Href)
		}
		out = append(out, col)
	}
	return out, nil
}

func lastSegment(u string) string {
	p := strings.TrimRight(parse(u).Path, "/")
	return p[strings.LastIndexByte(p, '/')+1:]
}
