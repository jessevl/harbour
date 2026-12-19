// @file methods_set.go
// @description The fake's writing methods: Email/set (keyword and mailbox patches, destroy), Email/import from an uploaded blob, Identity/get and EmailSubmission/set with onSuccessUpdateEmail and onSuccessDestroyEmail.
// Used by: methods.go (dispatch).
package jmapfake

import (
	"strings"
	"time"
)

// resolve maps a creation id ("#m1") to the id it was given in this request.
func (c *ctx) resolve(id string) string {
	if rest, ok := strings.CutPrefix(id, "#"); ok {
		if real, ok := c.created[rest]; ok {
			return real
		}
	}
	return id
}

// patch applies one Email/set update object. It returns a method-level problem as an error string.
func (f *Fake) patch(e *email, p map[string]any) string {
	boxes, kw := map[string]bool{}, map[string]bool{}
	for k, v := range e.boxes {
		boxes[k] = v
	}
	for k, v := range e.kw {
		kw[k] = v
	}
	for key, v := range p {
		switch {
		case key == "keywords":
			kw = map[string]bool{}
			m, _ := v.(map[string]any)
			for k := range m {
				kw[k] = true
			}
		case key == "mailboxIds":
			boxes = map[string]bool{}
			m, _ := v.(map[string]any)
			for k := range m {
				boxes[k] = true
			}
		case strings.HasPrefix(key, "keywords/"):
			if v == nil {
				delete(kw, strings.TrimPrefix(key, "keywords/"))
			} else {
				kw[strings.TrimPrefix(key, "keywords/")] = true
			}
		case strings.HasPrefix(key, "mailboxIds/"):
			id := strings.TrimPrefix(key, "mailboxIds/")
			if v == nil {
				delete(boxes, id)
			} else {
				boxes[id] = true
			}
		default:
			return "cannot set " + key
		}
	}
	if len(boxes) == 0 {
		return "an email must be in at least one mailbox"
	}
	for id := range boxes {
		if f.box(id) == nil {
			return "no such mailbox " + id
		}
	}
	e.boxes, e.kw = boxes, kw
	f.touch(e.id, 'u')
	return ""
}

func (f *Fake) emailSet(c *ctx, args map[string]any) ([]resp, *mErr) {
	updated, notUpdated := map[string]any{}, map[string]any{}
	upd, _ := args["update"].(map[string]any)
	for rawID, pv := range upd {
		id := c.resolve(rawID)
		p, _ := pv.(map[string]any)
		e := f.emails[id]
		if e == nil {
			notUpdated[id] = map[string]string{"type": "notFound"}
			continue
		}
		if msg := f.patch(e, p); msg != "" {
			notUpdated[id] = map[string]string{"type": "invalidProperties", "description": msg}
			continue
		}
		updated[id] = nil
	}
	destroyed, notDestroyed := []string{}, map[string]any{}
	dl, _ := strList(args["destroy"])
	for _, rawID := range dl {
		id := c.resolve(rawID)
		e := f.emails[id]
		if e == nil {
			notDestroyed[id] = map[string]string{"type": "notFound"}
			continue
		}
		delete(f.emails, id)
		delete(f.blobs, e.blob)
		f.touch(id, 'd')
		destroyed = append(destroyed, id)
	}
	return []resp{{"Email/set", map[string]any{"accountId": accountID, "newState": stateStr("e", f.estate), "updated": updated, "notUpdated": notUpdated,
		"destroyed": destroyed, "notDestroyed": notDestroyed}}}, nil
}

func (f *Fake) emailImport(c *ctx, args map[string]any) ([]resp, *mErr) {
	created, notCreated := map[string]any{}, map[string]any{}
	emails, _ := args["emails"].(map[string]any)
	for cid, v := range emails {
		p, _ := v.(map[string]any)
		blob, _ := p["blobId"].(string)
		raw, ok := f.blobs[blob]
		boxes, kw := map[string]bool{}, map[string]bool{}
		if m, _ := p["mailboxIds"].(map[string]any); m != nil {
			for k := range m {
				boxes[k] = f.box(k) != nil
			}
		}
		if m, _ := p["keywords"].(map[string]any); m != nil {
			for k := range m {
				kw[k] = true
			}
		}
		bad := len(boxes) == 0
		for _, exists := range boxes {
			bad = bad || !exists
		}
		switch {
		case !ok:
			notCreated[cid] = map[string]string{"type": "blobNotFound"}
		case bad:
			notCreated[cid] = map[string]string{"type": "invalidProperties", "description": "mailboxIds"}
		default:
			e := f.newEmail(raw, boxes, kw, time.Now())
			c.created[cid] = e.id
			created[cid] = map[string]any{"id": e.id, "blobId": e.blob, "threadId": e.thread, "size": len(e.raw)}
		}
	}
	return []resp{{"Email/import", map[string]any{"accountId": accountID, "newState": stateStr("e", f.estate), "created": created, "notCreated": notCreated}}}, nil
}

func (f *Fake) identityGet(map[string]any) ([]resp, *mErr) {
	list := make([]map[string]any, len(f.identities))
	for i, a := range f.identities {
		list[i] = map[string]any{"id": "I" + string(rune('1'+i)), "email": a, "name": "", "mayDelete": false}
	}
	return []resp{{"Identity/get", map[string]any{"accountId": accountID, "state": "i1", "list": list, "notFound": []string{}}}}, nil
}

func (f *Fake) mayUse(identity, from string) bool {
	from = strings.ToLower(from)
	for i, a := range f.identities {
		if "I"+string(rune('1'+i)) != identity {
			continue
		}
		a = strings.ToLower(a)
		if a == from {
			return true
		}
		if dom, ok := strings.CutPrefix(a, "*"); ok && strings.HasSuffix(from, dom) {
			return true
		}
	}
	return false
}

func (f *Fake) submissionSet(c *ctx, args map[string]any) ([]resp, *mErr) {
	created, notCreated := map[string]any{}, map[string]any{}
	subs, _ := args["create"].(map[string]any)
	emailOf := map[string]string{}
	for cid, v := range subs {
		p, _ := v.(map[string]any)
		eid, _ := p["emailId"].(string)
		e := f.emails[c.resolve(eid)]
		ident, _ := p["identityId"].(string)
		env, _ := p["envelope"].(map[string]any)
		mf, _ := env["mailFrom"].(map[string]any)
		from, _ := mf["email"].(string)
		var rcpt []string
		rl, _ := env["rcptTo"].([]any)
		for _, r := range rl {
			rm, _ := r.(map[string]any)
			if a, _ := rm["email"].(string); a != "" {
				rcpt = append(rcpt, a)
			}
		}
		if e == nil {
			notCreated[cid] = map[string]string{"type": "invalidProperties", "description": "emailId"}
			continue
		}
		if !f.mayUse(ident, from) {
			notCreated[cid] = map[string]string{"type": "forbiddenFrom"}
			continue
		}
		if len(rcpt) == 0 {
			notCreated[cid] = map[string]string{"type": "noRecipients"}
			continue
		}
		var refused []string
		for _, r := range rcpt {
			if f.RefuseRcpt[strings.ToLower(r)] {
				refused = append(refused, r)
			}
		}
		if len(refused) > 0 {
			notCreated[cid] = map[string]any{"type": "invalidRecipients", "invalidRecipients": refused}
			continue
		}
		f.outgoing = append(f.outgoing, Outgoing{From: from, Rcpt: rcpt, Raw: append([]byte(nil), e.raw...)})
		sid := "S" + e.id
		c.created[cid] = sid
		emailOf[sid] = e.id
		created[cid] = map[string]any{"id": sid, "undoStatus": "final"}
	}
	out := []resp{{"EmailSubmission/set", map[string]any{"accountId": accountID, "newState": "n1", "created": created, "notCreated": notCreated}}}

	// The implicit Email/set for onSuccessUpdateEmail and onSuccessDestroyEmail, run only for the submissions that were made.
	updated, destroyed := map[string]any{}, []string{}
	on, _ := args["onSuccessUpdateEmail"].(map[string]any)
	for ref, pv := range on {
		if eid, ok := emailOf[c.resolve(ref)]; ok {
			if e := f.emails[eid]; e != nil {
				if msg := f.patch(e, pv.(map[string]any)); msg == "" {
					updated[eid] = nil
				}
			}
		}
	}
	dl, _ := strList(args["onSuccessDestroyEmail"])
	for _, ref := range dl {
		if eid, ok := emailOf[c.resolve(ref)]; ok {
			if e := f.emails[eid]; e != nil {
				delete(f.emails, eid)
				delete(f.blobs, e.blob)
				f.touch(eid, 'd')
				destroyed = append(destroyed, eid)
			}
		}
	}
	if len(updated) > 0 || len(destroyed) > 0 {
		out = append(out, resp{"Email/set", map[string]any{"accountId": accountID, "newState": stateStr("e", f.estate), "updated": updated, "destroyed": destroyed}})
	}
	return out, nil
}
