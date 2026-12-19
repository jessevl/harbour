//go:build davint

// @file int_helpers_test.go
// @description Helpers only the davint conformance tests use (int_*_test.go). They live behind the same build tag so
// staticcheck's U1000 pass, which runs without the tag, does not report them as unused.
package dav

import (
	"context"
	"strings"

	"harbour/internal/calstore"
	"harbour/internal/household"
	"harbour/internal/visibility"

	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

func card(uid, fn string, extra ...string) string {
	lines := []string{"BEGIN:VCARD", "VERSION:3.0", "UID:" + uid, "FN:" + fn, "N:" + fn + ";;;;"}
	lines = append(lines, extra...)
	lines = append(lines, "END:VCARD")
	return strings.Join(lines, "\r\n") + "\r\n"
}

// setLevel sets what a viewer sees of a collection.
func (e *env) setLevel(c *calstore.Collection, viewer *core.Record, lvl Level) {
	e.t.Helper()
	err := e.vis.SetRules(context.Background(), c.ID, []visibility.RuleChange{{Viewer: "user:" + viewer.Id, Level: &lvl}}, nil)
	if err != nil {
		e.t.Fatal(err)
	}
}

func (e *env) revoke(p *person) {
	e.t.Helper()
	owner := &household.Person{ID: p.rec.Id, Role: household.Role(p.rec.GetString("role")), Admin: p.rec.GetBool("admin")}
	if err := e.devs.Revoke(context.Background(), owner, p.device); err != nil {
		e.t.Fatal(err)
	}
}
