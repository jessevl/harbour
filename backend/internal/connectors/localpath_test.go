// @file localpath_test.go
// @description ReturnTo must be a path on this server that no browser reads as another site, and Purpose.Validate refuses the rest.
// Used by: go test.
package connectors

import "testing"

func TestLocalPath(t *testing.T) {
	for in, want := range map[string]bool{
		"/settings/connectors":   true,
		"/onboarding":            true,
		"/settings/connectors?a": true,
		"/\tevil.test":           false,
		"/\nevil.test":           false,
		"/\\evil.test":           false,
		"/%5Cevil.test":          false,
		"/%5cevil.test":          false,
		"//evil.test":            false,
		"https://evil.test":      false,
		"/a b":                   false,
		"evil.test":              false,
	} {
		if got := LocalPath(in); got != want {
			t.Errorf("LocalPath(%q) = %v, want %v", in, got, want)
		}
		p := Purpose{Calendar: true, ReturnTo: in}
		if err := p.Validate(); (err == nil) != want {
			t.Errorf("Validate(%q) error = %v, want ok=%v", in, err, want)
		}
	}
}
