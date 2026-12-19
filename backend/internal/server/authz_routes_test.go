// @file authz_routes_test.go
// @description Lists every route of the assembled router (by reading the router's route tree), for the authorization matrix.
package server

import (
	"reflect"
	"sort"
	"strings"
	"unsafe"

	"ganigeorgiev.com/pocketbase/pocketbase/core"
	"ganigeorgiev.com/pocketbase/pocketbase/tests"
	"ganigeorgiev.com/pocketbase/pocketbase/tools/router"
)

// routeKey is "METHOD /path" as registered.
type routeKey string

// listRoutes walks the router's groups. PocketBase keeps the children private, so they are read by reflection: the
// alternative, a hand-kept list of routes, is exactly what the matrix exists to avoid.
func listRoutes(r *router.Router[*core.RequestEvent]) []routeKey {
	var out []routeKey
	var walk func(group reflect.Value, prefix string)
	walk = func(group reflect.Value, prefix string) {
		prefix += group.FieldByName("Prefix").String()
		children := group.FieldByName("children")
		children = reflect.NewAt(children.Type(), unsafe.Pointer(children.UnsafeAddr())).Elem()
		for i := 0; i < children.Len(); i++ {
			child := children.Index(i).Elem()
			if child.Kind() == reflect.Ptr {
				child = child.Elem()
			}
			if child.FieldByName("Action").IsValid() { // a Route
				method := child.FieldByName("Method").String()
				path := prefix + child.FieldByName("Path").String()
				out = append(out, routeKey(strings.TrimSpace(method+" "+path)))
				continue
			}
			walk(child, prefix) // a nested group
		}
	}
	walk(reflect.ValueOf(r.RouterGroup).Elem(), "")
	sort.Slice(out, func(i, j int) bool { return out[i] < out[j] })
	return out
}

// captureRouter returns the router once the server's routes are bound. The capture runs after Setup's own OnServe handler
// finished (it calls Next last), so every route is registered by then.
func captureRouter(app *tests.TestApp, into **router.Router[*core.RequestEvent]) {
	app.OnServe().BindFunc(func(se *core.ServeEvent) error {
		if err := se.Next(); err != nil {
			return err
		}
		*into = se.Router
		return nil
	})
}
