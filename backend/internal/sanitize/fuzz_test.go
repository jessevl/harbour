// @file fuzz_test.go
// @description FuzzSanitize: random input must never panic, hang or break the invariants.
// Seeds are the hostile corpus, so the fuzzer starts from every known attack.
// Used by: go test -fuzz=FuzzSanitize.
package sanitize

import (
	"os"
	"path/filepath"
	"testing"
	"time"
)

func FuzzSanitize(f *testing.F) {
	f.Add([]byte(`<p>hello <a href="https://example.org/?utm_source=x">link</a><img src="https://t.example/a.gif"></p>`))
	f.Add([]byte(`<math><mtext><table><mglyph><style><img src=x onerror=alert(1)>`))
	f.Add([]byte(`<noscript><p title="</noscript><img src=x onerror=alert(1)>">`))
	f.Add([]byte(`<div style="background:url(https://x.example/a.png);position:fixed">x</div>`))
	f.Add([]byte(`<style>@import url(x);b{background:url(javascript:alert(1))}</style>`))
	if files, _ := filepath.Glob("testdata/hostile/*.eml"); files != nil {
		for _, name := range files {
			if b, err := os.ReadFile(name); err == nil {
				f.Add(b)
			}
		}
	}
	opt := Options{
		ImageURL: func(n int, raw string) string { return "/api/mail/img/t" },
		CID:      func(cid string) (string, bool) { return "/api/mail/att/x", true },
	}
	f.Fuzz(func(t *testing.T, src []byte) {
		start := time.Now()
		res, err := HTML(src, opt)
		if err != nil {
			t.Fatal(err)
		}
		if d := time.Since(start); d > 5*time.Second {
			t.Fatalf("took %s", d)
		}
		checkInvariants(t, res.HTML)
		pt := PlainText(string(src))
		checkInvariants(t, pt.HTML)
	})
}
