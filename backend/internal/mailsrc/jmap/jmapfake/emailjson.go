// @file emailjson.go
// @description The JSON of an Email object: the requested properties, header:Name:asText properties, and the body structure with the requested body properties.
// Used by: methods.go (Email/get).
package jmapfake

import (
	"strings"
	"time"
)

func emailJSON(e *email, props, bodyProps map[string]bool) map[string]any {
	out := map[string]any{"id": e.id}
	for name := range props {
		if v, ok := emailProp(e, name, bodyProps); ok {
			out[name] = v
		}
	}
	if props == nil {
		for _, name := range []string{"threadId", "mailboxIds", "keywords", "size", "receivedAt", "subject", "from", "to", "preview", "hasAttachment", "blobId"} {
			v, _ := emailProp(e, name, bodyProps)
			out[name] = v
		}
	}
	return out
}

func orNil[T any](l []T) any {
	if len(l) == 0 {
		return nil
	}
	return l
}

func emailProp(e *email, name string, bodyProps map[string]bool) (any, bool) {
	p := e.p
	switch name {
	case "threadId":
		return e.thread, true
	case "blobId":
		return e.blob, true
	case "mailboxIds":
		m := map[string]bool{}
		for k, v := range e.boxes {
			m[k] = v
		}
		return m, true
	case "keywords":
		m := map[string]bool{}
		for k, v := range e.kw {
			m[k] = v
		}
		return m, true
	case "size":
		return len(e.raw), true
	case "receivedAt":
		return e.received.UTC().Format(time.RFC3339), true
	case "sentAt":
		if p.Sent == nil {
			return nil, true
		}
		return p.Sent.Format(time.RFC3339), true
	case "messageId":
		return orNil(p.MessageID), true
	case "inReplyTo":
		return orNil(p.InReplyTo), true
	case "references":
		return orNil(p.References), true
	case "from":
		return orNil(p.From), true
	case "to":
		return orNil(p.To), true
	case "cc":
		return orNil(p.Cc), true
	case "replyTo":
		return orNil(p.ReplyTo), true
	case "subject":
		return p.Subject, true
	case "hasAttachment":
		return p.HasAttachment, true
	case "preview":
		return p.Preview, true
	case "bodyStructure":
		return partJSON(p.Body, bodyProps), true
	}
	if rest, ok := strings.CutPrefix(name, "header:"); ok {
		hdr, _, _ := strings.Cut(rest, ":")
		if p.Headers == nil {
			return nil, true
		}
		if v := strings.TrimSpace(p.Headers.Get(hdr)); v != "" {
			return v, true
		}
		return nil, true
	}
	return nil, false
}

func partJSON(p part, props map[string]bool) map[string]any {
	out := map[string]any{}
	all := props == nil
	if all || props["type"] {
		out["type"] = p.Type
	}
	if all || props["name"] {
		if p.Name != "" {
			out["name"] = p.Name
		} else {
			out["name"] = nil
		}
	}
	if all || props["disposition"] {
		if p.Disposition != nil {
			out["disposition"] = *p.Disposition
		} else {
			out["disposition"] = nil
		}
	}
	if props["header:Content-Type:asText"] {
		out["header:Content-Type:asText"] = strings.TrimSpace(p.ContentType)
	}
	if len(p.SubParts) > 0 {
		subs := make([]any, len(p.SubParts))
		for i, s := range p.SubParts {
			subs[i] = partJSON(s, props)
		}
		out["subParts"] = subs
	}
	return out
}
