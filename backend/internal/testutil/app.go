// @file app.go
// @description Test helpers: a temporary PocketBase app with the Harbour schema and a test server, bound to the test
// harness in Frameer's Go kit (github.com/jessevl/frameer/go/testkit). The household and its people are in people.go.
// Used by: tests in every backend package.
//
// NewApp returns a bare app (schema only). Each test registers the hooks and routes it exercises,
// which keeps this package free of imports from the packages under test.
package testutil

import (
	"testing"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
	"ganigeorgiev.com/pocketbase/pocketbase/tests"
	"github.com/jessevl/frameer/go/testkit"

	// Registers Harbour's migrations; the harness applies them to the temporary database.
	_ "harbour/migrations"
)

// harness builds the migrated template once per test binary. Requests come from 192.168.1.9, a home address, so the
// superuser rule does not trip tests.
var harness = &testkit.Harness{Name: "harbour", RemoteAddr: "192.168.1.9:4321"}

type (
	// Server is a test app plus its fully built HTTP router (PocketBase's API and everything bound to OnServe).
	Server = testkit.Server
	// Request describes one HTTP call. Token is sent as the Authorization header; Body is sent as JSON.
	Request = testkit.Request
)

// NewApp creates a temporary PocketBase app with the full Harbour schema applied and removes it when the test ends.
func NewApp(t testing.TB) *tests.TestApp { return harness.NewApp(t) }

// NewServer creates a test app, lets setup register hooks and OnServe routes, then builds the router.
// Create the household and its people on s.App afterwards, so the registered hooks run for them.
func NewServer(t testing.TB, setup func(*tests.TestApp)) *Server { return harness.NewServer(t, setup) }

// Token returns an auth token for the user, for the Authorization header in API tests.
func Token(t testing.TB, user *core.Record) string { return testkit.Token(t, user) }

// ExplainPlan returns the `EXPLAIN QUERY PLAN` detail lines for query, joined with newlines.
func ExplainPlan(t testing.TB, app core.App, query string, params dbx.Params) string {
	return testkit.ExplainPlan(t, app, query, params)
}
