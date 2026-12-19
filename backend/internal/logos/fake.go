// @file fake.go
// @description The lookup of fake mode (HARBOUR_FAKE=1) and of the e2e suite: three of the seeded household's
// senders have a bundled logo (the school, the football club and the energy supplier), every other domain misses,
// and nothing touches the network.
// Used by: internal/server (newMailService with HARBOUR_FAKE=1).
package logos

import (
	"context"
	"embed"
	"io/fs"
	"strings"
)

//go:embed fake/*
var fakeFiles embed.FS

// FakeLookup answers from the bundled logos, named by domain.
func FakeLookup() Lookup {
	byDomain := map[string][]byte{}
	entries, _ := fs.ReadDir(fakeFiles, "fake")
	for _, e := range entries {
		b, err := fakeFiles.ReadFile("fake/" + e.Name())
		if err == nil {
			byDomain[e.Name()[:strings.LastIndexByte(e.Name(), '.')]] = b
		}
	}
	return func(_ context.Context, domain string) (Logo, error) {
		b, ok := byDomain[domain]
		if !ok {
			return Logo{}, ErrNoLogo
		}
		return Logo{Data: b, Type: Sniff(b)}, nil
	}
}
