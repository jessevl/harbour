// @file proppatch.go
// @description PROPPATCH and the per-viewer property store: a name, colour, order or description set from a phone is kept for that viewer only (`dav_collection_prefs`), never on the shared collection.
// Used by: server.go, props.go.
//
// Protected properties answer 403 and the rest of the request 424 (RFC 4918 §9.2: the request is all or nothing). Dead
// properties and the four display properties share one budget of 4 KiB per collection and viewer; beyond it the
// properties that would grow it answer 507.
package dav

import (
	"encoding/json"
	"fmt"
	"net/http"
	"sort"

	"ganigeorgiev.com/pocketbase/dbx"

	"harbour/internal/dav/davxml"
)

// MaxPrefsSize is the budget of dead properties per collection and viewer, in bytes of stored XML.
const MaxPrefsSize = 4 << 10

// settable are the live properties a viewer may change for themselves.
var settable = map[davxml.Name]bool{dName: true, cCalColor: true, cCalOrder: true, cCalDesc: true, crBookDesc: true}

// alsoProtected are live properties of other resources; setting them on a collection is as forbidden as on their own.
var alsoProtected = map[davxml.Name]bool{dGetETag: true, dGetCType: true, dGetLength: true, dGetModified: true, davxml.D("lockdiscovery"): true, davxml.D("supportedlock"): true,
	davxml.D("principal-URL"): true, davxml.D("current-user-principal"): true, davxml.C("calendar-home-set"): true, davxml.CR("addressbook-home-set"): true}

type prefs struct {
	m map[davxml.Name]*davxml.Elem
}

func nameKey(n davxml.Name) string { return "{" + n.Space + "}" + n.Local }

func keyName(k string) (davxml.Name, bool) {
	if len(k) < 2 || k[0] != '{' {
		return davxml.Name{}, false
	}
	for i := 1; i < len(k); i++ {
		if k[i] == '}' {
			return davxml.Name{Space: k[1:i], Local: k[i+1:]}, true
		}
	}
	return davxml.Name{}, false
}

// prefsOf loads the viewer's properties of a collection once per request.
func (q *rq) prefsOf(cv *collView) *prefs {
	if cv.prefs != nil {
		return cv.prefs
	}
	p := &prefs{m: map[davxml.Name]*davxml.Elem{}}
	cv.prefs = p
	var raw string
	err := q.s.app.DB().NewQuery("SELECT props FROM dav_collection_prefs WHERE collection = {:c} AND user = {:u}").
		Bind(dbx.Params{"c": cv.Collection.ID, "u": q.v.User}).Row(&raw)
	if err != nil || raw == "" {
		return p
	}
	var stored map[string]string
	if json.Unmarshal([]byte(raw), &stored) != nil {
		return p
	}
	for k, xml := range stored {
		n, ok := keyName(k)
		if !ok {
			continue
		}
		if e, err := davxml.ParseBytes([]byte(xml)); err == nil {
			p.m[n] = e
		}
	}
	return p
}

// elems lists the stored properties in a fixed order.
func (p *prefs) elems() []*davxml.Elem {
	keys := make([]string, 0, len(p.m))
	byKey := map[string]*davxml.Elem{}
	for n, e := range p.m {
		k := nameKey(n)
		keys = append(keys, k)
		byKey[k] = e
	}
	sort.Strings(keys)
	out := make([]*davxml.Elem, len(keys))
	for i, k := range keys {
		out[i] = byKey[k]
	}
	return out
}

// encode is the stored JSON of the properties.
func (p *prefs) encode() (string, error) {
	stored := make(map[string]string, len(p.m))
	for n, e := range p.m {
		stored[nameKey(n)] = davxml.Marshal(e)
	}
	b, err := json.Marshal(stored)
	return string(b), err
}

func (q *rq) savePrefs(cv *collView, p *prefs) error {
	if len(p.m) == 0 {
		_, err := q.s.app.DB().NewQuery("DELETE FROM dav_collection_prefs WHERE collection = {:c} AND user = {:u}").
			Bind(dbx.Params{"c": cv.Collection.ID, "u": q.v.User}).Execute()
		return err
	}
	raw, err := p.encode()
	if err != nil {
		return err
	}
	_, err = q.s.app.DB().NewQuery("INSERT INTO dav_collection_prefs (collection, user, props) VALUES ({:c}, {:u}, {:p}) " +
		"ON CONFLICT (collection, user) DO UPDATE SET props = excluded.props").
		Bind(dbx.Params{"c": cv.Collection.ID, "u": q.v.User, "p": raw}).Execute()
	return err
}

type patchOp struct {
	name davxml.Name
	set  bool
	elem *davxml.Elem
}

func (q *rq) proppatch() {
	t := q.t
	if t.Kind != KindCollection {
		q.notAllowed()
		return
	}
	cv, ok := q.resolveCollection()
	if !ok {
		return
	}
	body, ok := q.readXML(false)
	if !ok {
		return
	}
	if body.Name != davxml.D("propertyupdate") {
		q.fail(http.StatusBadRequest, "expected D:propertyupdate")
		return
	}
	var ops []patchOp
	for _, action := range body.Kids {
		isSet := action.Name == davxml.D("set")
		if !isSet && action.Name != davxml.D("remove") {
			continue
		}
		for _, prop := range action.Children(davxml.D("prop")) {
			for _, e := range prop.Kids {
				ops = append(ops, patchOp{name: e.Name, set: isSet, elem: e})
			}
		}
	}
	if len(ops) == 0 {
		q.fail(http.StatusBadRequest, "no properties to change")
		return
	}

	alarms := map[davxml.Name]string{} // new default reminders, applied to the collection when the request succeeds
	live := q.collBuiltin(cv).m
	status := make([]int, len(ops))
	failed := false
	for i, op := range ops {
		if op.name == cAlarmTimed || op.name == cAlarmDay {
			trigger, err := "", error(nil)
			if op.set {
				trigger, err = alarmTrigger(op.elem.Text)
			}
			if err != nil || !q.canManageCollection(cv) || !q.canWrite(cv) {
				status[i], failed = http.StatusForbidden, true
			} else {
				alarms[op.name] = trigger
			}
			continue
		}
		if _, isLive := live[op.name]; (isLive || alsoProtected[op.name]) && !settable[op.name] {
			status[i], failed = http.StatusForbidden, true
		}
	}

	next := &prefs{m: map[davxml.Name]*davxml.Elem{}}
	for n, e := range q.prefsOf(cv).m {
		next.m[n] = e
	}
	if !failed {
		for _, op := range ops {
			if _, isAlarm := alarms[op.name]; isAlarm {
				continue
			}
			if op.set {
				next.m[op.name] = cloneProp(op.elem)
			} else {
				delete(next.m, op.name)
			}
		}
		if raw, err := next.encode(); err != nil {
			q.fail(http.StatusInternalServerError, fmt.Sprintf("encode properties: %v", err))
			return
		} else if len(raw) > MaxPrefsSize {
			// The properties that overflow the budget on their own answer 507; when only the sum overflows, every one of them does.
			any := false
			for i, op := range ops {
				if !op.set {
					continue
				}
				alone := &prefs{m: map[davxml.Name]*davxml.Elem{op.name: cloneProp(op.elem)}}
				if s, _ := alone.encode(); len(s) > MaxPrefsSize {
					status[i], any = http.StatusInsufficientStorage, true
				}
			}
			if !any {
				for i, op := range ops {
					if op.set {
						status[i] = http.StatusInsufficientStorage
					}
				}
			}
			failed = true
		}
	}
	if failed {
		for i := range status {
			if status[i] == 0 {
				status[i] = http.StatusFailedDependency
			}
		}
	} else {
		if err := q.saveAlarms(cv, alarms); err != nil {
			q.fail(http.StatusInternalServerError, fmt.Sprintf("save default reminder: %v", err))
			return
		}
		if err := q.savePrefs(cv, next); err != nil {
			q.fail(http.StatusInternalServerError, fmt.Sprintf("save properties: %v", err))
			return
		}
		cv.prefs = next
		for i := range status {
			status[i] = http.StatusOK
		}
	}

	resp := davxml.Response{Href: collHref(t.Home, t.User, t.Seg)}
	for _, code := range []int{http.StatusOK, http.StatusForbidden, http.StatusInsufficientStorage, http.StatusFailedDependency} {
		var props []*davxml.Elem
		for i, op := range ops {
			if status[i] == code {
				props = append(props, davxml.El(op.name))
			}
		}
		if len(props) > 0 {
			resp.Propstats = append(resp.Propstats, davxml.Propstat{Status: code, Props: props})
		}
	}
	q.multistatus([]davxml.Response{resp}, "")
}

// cloneProp keeps a property as the client sent it: name, attributes and content.
func cloneProp(e *davxml.Elem) *davxml.Elem {
	out := &davxml.Elem{Name: e.Name, Attrs: append([]davxml.Attr(nil), e.Attrs...), Text: e.Text}
	for _, k := range e.Kids {
		out.Kids = append(out.Kids, cloneProp(k))
	}
	return out
}

// resolveCollection resolves the request's collection or writes 404.
func (q *rq) resolveCollection() (*collView, bool) {
	cv, ok, err := q.collection(q.t)
	if err != nil {
		q.fail(http.StatusInternalServerError, fmt.Sprintf("resolve collection: %v", err))
		return nil, false
	}
	if !ok {
		q.fail(http.StatusNotFound, "not found")
		return nil, false
	}
	return cv, true
}
