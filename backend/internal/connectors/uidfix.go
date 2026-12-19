// @file uidfix.go
// @description Keeping Harbour's UID when a provider sends its own: an object made in Harbour and created at Graph comes back with the UID the provider chose, but a UID never changes, so the stored one is written into the provider's text.
// Used by: pullpush.go (applyPull).
package connectors

import (
	"context"
	"errors"
	"strings"

	"harbour/internal/calstore"
	"harbour/internal/contentline"
)

// isUIDChange reports whether err refuses a changed UID.
func isUIDChange(err error) bool {
	var inv *calstore.InvalidError
	return errors.As(err, &inv) && strings.Contains(inv.Message, "UID never changes")
}

// withStoredUID returns data with the UID lines of the object stored at href; false when nothing could be done.
func (r *Registry) withStoredUID(ctx context.Context, collection, href string, data []byte) ([]byte, bool) {
	stored, err := r.store.Object(ctx, collection, href)
	if err != nil {
		return nil, false
	}
	old, err := contentline.Parse(stored.Data)
	if err != nil {
		return nil, false
	}
	next, err := contentline.Parse(data)
	if err != nil {
		return nil, false
	}
	uid := uidLine(old)
	if uid == nil {
		return nil, false
	}
	set := 0
	var walk func(c *contentline.Component)
	walk = func(c *contentline.Component) {
		if c.Name == "VEVENT" || c.Name == "VCARD" {
			if l := c.Get("UID"); l != nil && l.Value != uid.Value {
				l.SetValue(uid.Value)
				set++
			}
		}
		for _, ch := range c.Children {
			walk(ch)
		}
	}
	walk(next)
	return next.Bytes(), set > 0
}

func uidLine(root *contentline.Component) *contentline.Line {
	if l := root.Get("UID"); l != nil {
		return l
	}
	for _, c := range root.Children {
		if l := c.Get("UID"); l != nil {
			return l
		}
	}
	return nil
}
