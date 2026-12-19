// @file backof_test.go
// @description backOf never answers a Location a browser reads as another site.
// Used by: go test.
package google

import (
	"testing"

	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

func TestBackOfRefusesOffSiteTargets(t *testing.T) {
	for in, want := range map[string]string{
		"/onboarding":       "/onboarding",
		"/\tevil.test":      defaultBack,
		"//evil.test":       defaultBack,
		"https://evil.test": defaultBack,
		"":                  defaultBack,
	} {
		rec := core.NewRecord(core.NewBaseCollection("flows"))
		rec.Set("returnTo", in)
		if got := backOf(rec); got != want {
			t.Errorf("backOf(%q) = %q, want %q", in, got, want)
		}
	}
}
