// @file methods.go
// @description The fake's API endpoint: request decoding, result references, creation ids, the read methods (Mailbox/get, Email/query, Email/get, Email/changes) and Mailbox/set create.
// Used by: fake.go.
package jmapfake

import (
	"encoding/json"
	"fmt"
	"net/http"
	"slices"
	"strconv"
	"strings"
	"time"
)

// mErr is a method-level error.
type mErr struct{ typ, desc string }

func (e *mErr) Error() string { return e.typ + ": " + e.desc }

func invalid(format string, a ...any) *mErr {
	return &mErr{"invalidArguments", fmt.Sprintf(format, a...)}
}

type resp struct {
	name string
	args any
}

type ctx struct {
	created map[string]string // creation id to server id
}

func (f *Fake) api(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Using       []string
		MethodCalls [][3]json.RawMessage
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil || !slices.Contains(req.Using, "urn:ietf:params:jmap:core") {
		w.Header().Set("Content-Type", "application/problem+json")
		w.WriteHeader(http.StatusBadRequest)
		writeJSON(w, map[string]any{"type": "urn:ietf:params:jmap:error:notRequest", "status": 400, "detail": "not a JMAP request"})
		return
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	c := &ctx{created: map[string]string{}}
	results := map[string]any{}
	out := make([][]any, 0, len(req.MethodCalls))
	for _, mc := range req.MethodCalls {
		var name, id string
		var args map[string]any
		if json.Unmarshal(mc[0], &name) != nil || json.Unmarshal(mc[1], &args) != nil || json.Unmarshal(mc[2], &id) != nil {
			out = append(out, []any{"error", map[string]string{"type": "invalidArguments"}, "?"})
			continue
		}
		f.calls = append(f.calls, name)
		rs, err := f.dispatch(c, results, name, args)
		if err != nil {
			out = append(out, []any{"error", map[string]string{"type": err.typ, "description": err.desc}, id})
			continue
		}
		for _, x := range rs {
			out = append(out, []any{x.name, x.args, id})
			b, _ := json.Marshal(x.args)
			var generic any
			_ = json.Unmarshal(b, &generic)
			results[id+"|"+x.name] = generic
		}
	}
	writeJSON(w, map[string]any{"methodResponses": out, "sessionState": "s1"})
}

func (f *Fake) dispatch(c *ctx, results map[string]any, name string, args map[string]any) ([]resp, *mErr) {
	for k, v := range args {
		if !strings.HasPrefix(k, "#") {
			continue
		}
		ref, _ := v.(map[string]any)
		got, ok := results[fmt.Sprint(ref["resultOf"])+"|"+fmt.Sprint(ref["name"])]
		if !ok {
			return nil, &mErr{"invalidResultReference", "no such result"}
		}
		val, ok := pointer(got, strings.Split(strings.TrimPrefix(fmt.Sprint(ref["path"]), "/"), "/"))
		if !ok {
			return nil, &mErr{"invalidResultReference", "no such path"}
		}
		delete(args, k)
		args[strings.TrimPrefix(k, "#")] = val
	}
	if a, _ := args["accountId"].(string); a != accountID {
		return nil, &mErr{"accountNotFound", ""}
	}
	switch name {
	case "Mailbox/get":
		return f.mailboxGet(args)
	case "Mailbox/set":
		return f.mailboxSet(c, args)
	case "Email/query":
		return f.emailQuery(args)
	case "Email/get":
		return f.emailGet(args)
	case "Email/changes":
		return f.emailChanges(args)
	case "Email/set":
		return f.emailSet(c, args)
	case "Email/import":
		return f.emailImport(c, args)
	case "Identity/get":
		return f.identityGet(args)
	case "EmailSubmission/set":
		return f.submissionSet(c, args)
	}
	return nil, &mErr{"unknownMethod", name}
}

// pointer follows a JSON pointer path, with "*" mapping over an array.
func pointer(v any, path []string) (any, bool) {
	if len(path) == 0 || (len(path) == 1 && path[0] == "") {
		return v, true
	}
	switch x := v.(type) {
	case map[string]any:
		n, ok := x[path[0]]
		if !ok {
			return nil, false
		}
		return pointer(n, path[1:])
	case []any:
		if path[0] != "*" {
			return nil, false
		}
		var out []any
		for _, e := range x {
			n, ok := pointer(e, path[1:])
			if !ok {
				return nil, false
			}
			if l, isList := n.([]any); isList {
				out = append(out, l...)
			} else {
				out = append(out, n)
			}
		}
		return out, true
	}
	return nil, false
}

func strList(v any) ([]string, bool) {
	l, ok := v.([]any)
	if !ok {
		return nil, false
	}
	out := make([]string, len(l))
	for i, x := range l {
		s, ok := x.(string)
		if !ok {
			return nil, false
		}
		out[i] = s
	}
	return out, true
}

func stateStr(prefix string, n int) string { return prefix + strconv.Itoa(n) }

func parseState(s, prefix string) (int, bool) {
	n, err := strconv.Atoi(strings.TrimPrefix(s, prefix))
	return n, err == nil && strings.HasPrefix(s, prefix)
}

func (f *Fake) mailboxJSON(m *mbox) map[string]any {
	n := 0
	for _, e := range f.emails {
		if e.boxes[m.id] {
			n++
		}
	}
	var parent any
	if m.parent != "" {
		parent = m.parent
	}
	var role any
	if m.role != "" {
		role = m.role
	}
	return map[string]any{"id": m.id, "name": m.name, "parentId": parent, "role": role, "sortOrder": m.sort, "totalEmails": n, "isSubscribed": true}
}

func (f *Fake) mailboxGet(args map[string]any) ([]resp, *mErr) {
	list := []map[string]any{}
	var notFound []string
	want, hasIDs := strList(args["ids"])
	for _, m := range f.mailboxes {
		if !hasIDs || slices.Contains(want, m.id) {
			list = append(list, f.mailboxJSON(m))
		}
	}
	for _, id := range want {
		if f.box(id) == nil {
			notFound = append(notFound, id)
		}
	}
	return []resp{{"Mailbox/get", map[string]any{"accountId": accountID, "state": stateStr("m", f.mstate), "list": list, "notFound": notFound}}}, nil
}

func (f *Fake) mailboxSet(c *ctx, args map[string]any) ([]resp, *mErr) {
	created, notCreated := map[string]any{}, map[string]any{}
	creates, _ := args["create"].(map[string]any)
	for cid, v := range creates {
		p, _ := v.(map[string]any)
		name, _ := p["name"].(string)
		parent, _ := p["parentId"].(string)
		switch {
		case name == "" || strings.Contains(name, "/"):
			notCreated[cid] = map[string]string{"type": "invalidProperties", "description": "bad name"}
		case parent != "" && f.box(parent) == nil:
			notCreated[cid] = map[string]string{"type": "invalidProperties", "description": "no such parent"}
		case f.nameTaken(parent, name):
			notCreated[cid] = map[string]string{"type": "invalidProperties", "description": "a mailbox with that name exists"}
		default:
			m := &mbox{id: fmt.Sprintf("M%d", f.nextBox), name: name, parent: parent, sort: 100 + f.nextBox}
			f.nextBox++
			f.mailboxes = append(f.mailboxes, m)
			f.mstate++
			f.notify("Mailbox", f.mstate)
			c.created[cid] = m.id
			created[cid] = map[string]any{"id": m.id}
		}
	}
	updated, notUpdated := f.mailboxUpdate(args)
	destroyed, notDestroyed := f.mailboxDestroy(args)
	return []resp{{"Mailbox/set", map[string]any{"accountId": accountID, "newState": stateStr("m", f.mstate), "created": created, "notCreated": notCreated,
		"updated": updated, "notUpdated": notUpdated, "destroyed": destroyed, "notDestroyed": notDestroyed}}}, nil
}

// match evaluates an Email/query filter on one email.
func (f *Fake) match(e *email, flt map[string]any) (bool, *mErr) {
	if op, _ := flt["operator"].(string); op != "" {
		conds, _ := flt["conditions"].([]any)
		for i, cv := range conds {
			cm, _ := cv.(map[string]any)
			ok, err := f.match(e, cm)
			if err != nil {
				return false, err
			}
			switch {
			case op == "OR" && ok:
				return true, nil
			case op == "AND" && !ok:
				return false, nil
			case op == "NOT" && ok:
				return false, nil
			case i == len(conds)-1 && op == "OR":
				return false, nil
			}
		}
		return op != "OR" || len(conds) == 0, nil
	}
	if v, ok := flt["inMailbox"].(string); ok && !e.boxes[v] {
		return false, nil
	}
	if v, ok := flt["notKeyword"].(string); ok && e.kw[v] {
		return false, nil
	}
	if v, ok := flt["after"].(string); ok {
		t, err := time.Parse(time.RFC3339, v)
		if err != nil {
			return false, invalid("bad after")
		}
		if e.received.Before(t) {
			return false, nil
		}
	}
	if v, ok := flt["before"].(string); ok {
		t, err := time.Parse(time.RFC3339, v)
		if err != nil {
			return false, invalid("bad before")
		}
		if !e.received.Before(t) {
			return false, nil
		}
	}
	if v, ok := flt["hasKeyword"].(string); ok && !e.kw[v] {
		return false, nil
	}
	for key, list := range map[string][]addr{"to": e.p.To, "cc": e.p.Cc} {
		v, ok := flt[key].(string)
		if !ok {
			continue
		}
		found := false
		for _, a := range list {
			name := ""
			if a.Name != nil {
				name = *a.Name
			}
			found = found || strings.Contains(strings.ToLower(a.Email+" "+name), strings.ToLower(v))
		}
		if !found {
			return false, nil
		}
	}
	if v, ok := flt["from"].(string); ok {
		found := false
		for _, a := range e.p.From {
			found = found || strings.Contains(strings.ToLower(a.Email), strings.ToLower(v))
		}
		if !found {
			return false, nil
		}
	}
	if v, ok := flt["hasAttachment"].(bool); ok && e.p.HasAttachment != v {
		return false, nil
	}
	if v, ok := flt["text"].(string); ok {
		low := strings.ToLower(string(e.raw))
		for _, w := range strings.Fields(strings.ToLower(v)) {
			if !strings.Contains(low, w) {
				return false, nil
			}
		}
	}
	return true, nil
}

func (f *Fake) emailQuery(args map[string]any) ([]resp, *mErr) {
	flt, _ := args["filter"].(map[string]any)
	list := f.sorted()
	if s, _ := args["sort"].([]any); len(s) > 0 {
		if m, _ := s[0].(map[string]any); m["isAscending"] == false {
			slices.Reverse(list)
		}
	}
	var ids []string
	for _, e := range list {
		ok, err := f.match(e, flt)
		if err != nil {
			return nil, err
		}
		if ok {
			ids = append(ids, e.id)
		}
	}
	total, start := len(ids), 0
	if a, ok := args["anchor"].(string); ok {
		i := slices.Index(ids, a)
		if i < 0 {
			return nil, &mErr{"anchorNotFound", ""}
		}
		off, _ := args["anchorOffset"].(float64)
		start = max(0, i+int(off))
	} else if p, ok := args["position"].(float64); ok {
		start = max(0, int(p))
	}
	ids = ids[min(start, len(ids)):]
	if l, ok := args["limit"].(float64); ok && int(l) < len(ids) {
		ids = ids[:int(l)]
	}
	if ids == nil {
		ids = []string{}
	}
	return []resp{{"Email/query", map[string]any{"accountId": accountID, "queryState": stateStr("q", f.estate), "canCalculateChanges": false, "position": start, "ids": ids, "total": total}}}, nil
}

func propSet(args map[string]any, key string) map[string]bool {
	l, ok := strList(args[key])
	if !ok {
		return nil
	}
	m := map[string]bool{}
	for _, p := range l {
		m[p] = true
	}
	return m
}

func (f *Fake) emailGet(args map[string]any) ([]resp, *mErr) {
	want, hasIDs := strList(args["ids"])
	if !hasIDs {
		return nil, invalid("ids must be a list")
	}
	props, bodyProps := propSet(args, "properties"), propSet(args, "bodyProperties")
	list, notFound := []map[string]any{}, []string{}
	for _, id := range want {
		if e := f.emails[id]; e != nil {
			list = append(list, emailJSON(e, props, bodyProps))
		} else {
			notFound = append(notFound, id)
		}
	}
	return []resp{{"Email/get", map[string]any{"accountId": accountID, "state": stateStr("e", f.estate), "list": list, "notFound": notFound}}}, nil
}

func (f *Fake) emailChanges(args map[string]any) ([]resp, *mErr) {
	since, ok := parseState(fmt.Sprint(args["sinceState"]), "e")
	if !ok || since < f.minState || since > f.estate {
		return nil, &mErr{"cannotCalculateChanges", "state is too old"}
	}
	maxN, _ := args["maxChanges"].(float64)
	type span struct{ first, last byte }
	seen := map[string]*span{}
	var order []string
	newState, more := f.estate, false
	for _, le := range f.log {
		if le.state <= since {
			continue
		}
		if s := seen[le.id]; s != nil {
			s.last = le.kind
		} else {
			if maxN > 0 && len(order) >= int(maxN) {
				more = true
				break
			}
			seen[le.id] = &span{le.kind, le.kind}
			order = append(order, le.id)
		}
		newState = le.state
	}
	if more {
		// Stop before the first entry that did not fit: its state, minus one, is where the next call starts.
		for _, le := range f.log {
			if le.state > newState {
				newState = le.state - 1
				break
			}
		}
	}
	created, updated, destroyed := []string{}, []string{}, []string{}
	for _, id := range order {
		s := seen[id]
		switch {
		case s.last == 'd' && s.first == 'c':
		case s.last == 'd':
			destroyed = append(destroyed, id)
		case s.first == 'c':
			created = append(created, id)
		default:
			updated = append(updated, id)
		}
	}
	return []resp{{"Email/changes", map[string]any{"accountId": accountID, "oldState": stateStr("e", since), "newState": stateStr("e", newState),
		"hasMoreChanges": more, "created": created, "updated": updated, "destroyed": destroyed}}}, nil
}

func (f *Fake) nameTaken(parent, name string) bool {
	for _, m := range f.mailboxes {
		if m.parent == parent && strings.EqualFold(m.name, name) {
			return true
		}
	}
	return false
}
