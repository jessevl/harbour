// @file mailbox_set.go
// @description The fake's Mailbox/set update (a new name) and destroy (with onDestroyRemoveEmails), as RFC 8621 §2.5 describes them: a mailbox with a role or with child mailboxes is not destroyed, nor one that holds emails unless onDestroyRemoveEmails is set; an email only in the destroyed mailbox is destroyed, one in others only leaves it.
// Used by: methods.go (mailboxSet).
package jmapfake

import "strings"

// mailboxUpdate renames mailboxes. Callers hold f.mu.
func (f *Fake) mailboxUpdate(args map[string]any) (map[string]any, map[string]any) {
	updated, notUpdated := map[string]any{}, map[string]any{}
	updates, _ := args["update"].(map[string]any)
	for id, v := range updates {
		p, _ := v.(map[string]any)
		m := f.box(id)
		name, hasName := p["name"].(string)
		switch {
		case m == nil:
			notUpdated[id] = map[string]string{"type": "notFound"}
		case !hasName || name == "" || strings.Contains(name, "/"):
			notUpdated[id] = map[string]string{"type": "invalidProperties", "description": "bad name"}
		case !strings.EqualFold(m.name, name) && f.nameTaken(m.parent, name):
			notUpdated[id] = map[string]string{"type": "invalidProperties", "description": "a mailbox with that name exists"}
		default:
			m.name = name
			f.mstate++
			f.notify("Mailbox", f.mstate)
			updated[id] = nil
		}
	}
	return updated, notUpdated
}

// mailboxDestroy removes mailboxes. Callers hold f.mu.
func (f *Fake) mailboxDestroy(args map[string]any) ([]string, map[string]any) {
	destroyed, notDestroyed := []string{}, map[string]any{}
	ids, _ := strList(args["destroy"])
	removeEmails, _ := args["onDestroyRemoveEmails"].(bool)
	for _, id := range ids {
		m := f.box(id)
		if m == nil {
			notDestroyed[id] = map[string]string{"type": "notFound"}
			continue
		}
		if m.role != "" || f.hasChild(id) {
			notDestroyed[id] = map[string]string{"type": "forbidden", "description": "the mailbox has a role or child mailboxes"}
			continue
		}
		var held []string
		for eid, e := range f.emails {
			if e.boxes[id] {
				held = append(held, eid)
			}
		}
		if len(held) > 0 && !removeEmails {
			notDestroyed[id] = map[string]string{"type": "mailboxHasEmail"}
			continue
		}
		for _, eid := range held {
			e := f.emails[eid]
			delete(e.boxes, id)
			if len(e.boxes) == 0 {
				delete(f.emails, eid)
				delete(f.blobs, e.blob)
				f.touch(eid, 'd')
			} else {
				f.touch(eid, 'u')
			}
		}
		for i, b := range f.mailboxes {
			if b.id == id {
				f.mailboxes = append(f.mailboxes[:i], f.mailboxes[i+1:]...)
				break
			}
		}
		f.mstate++
		f.notify("Mailbox", f.mstate)
		destroyed = append(destroyed, id)
	}
	return destroyed, notDestroyed
}

func (f *Fake) hasChild(id string) bool {
	for _, m := range f.mailboxes {
		if m.parent == id {
			return true
		}
	}
	return false
}
