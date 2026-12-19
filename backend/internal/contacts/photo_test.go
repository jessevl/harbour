// @file photo_test.go
// @description A card's photo is served only as a sniffed raster image, under a sandboxing CSP; SVG, HTML and script photos answer 404.
// Used by: go test.
package contacts_test

import (
	"encoding/base64"
	"fmt"
	"strings"
	"testing"
)

func TestPhotoIsSniffedAndSandboxed(t *testing.T) {
	w := newWorld(t, false)
	book := w.book("mila", "contacts")
	png, _ := base64.StdEncoding.DecodeString("iVBORw0KGgoAAAANSUhEUgAAAAEAAAABCAYAAAAfFcSJAAAADUlEQVR42mNkYPhfDwAChwGA60e6kgAAAABJRU5ErkJggg==")
	enc := func(b []byte) string { return base64.StdEncoding.EncodeToString(b) }
	photos := map[string]string{
		"Pic Png":  "data:image/png;base64," + enc(png),
		"Pic Svg":  "data:image/svg+xml;base64," + enc([]byte(`<svg xmlns="http://www.w3.org/2000/svg"><script>alert(1)</script></svg>`)),
		"Pic Html": "data:text/html;base64," + enc([]byte("<script>alert(1)</script>")),
		"Pic Lied": "data:image/png;base64," + enc([]byte("<html><script>alert(1)</script></html>")),
	}
	var vcf strings.Builder
	for name, val := range photos {
		fmt.Fprintf(&vcf, "BEGIN:VCARD\r\nVERSION:3.0\r\nUID:photo-%s\r\nFN:%s\r\nN:%s;;;;\r\nPHOTO;VALUE=uri:%s\r\nEND:VCARD\r\n", strings.ReplaceAll(name, " ", "-"), name, name, val)
	}
	if code, body := w.upload("mila", book, "p.vcf", "", []byte(vcf.String())); code != 200 {
		t.Fatalf("import: %d %s", code, body)
	}
	var changes struct{ Upserts []card }
	w.call("mila", "GET", "/api/contacts/changes?book="+book, "", &changes)
	seen := 0
	for _, c := range changes.Upserts {
		if _, ok := photos[c.Name.Full]; !ok {
			continue
		}
		seen++
		code, body, h := w.do("mila", "GET", "/api/contacts/cards/"+c.ID+"/photo", "")
		if c.Name.Full == "Pic Png" {
			if code != 200 || h.Get("Content-Type") != "image/png" || !strings.Contains(h.Get("Content-Security-Policy"), "sandbox") || h.Get("X-Content-Type-Options") != "nosniff" {
				t.Errorf("png: %d %v", code, h)
			}
			continue
		}
		if code != 404 {
			t.Errorf("%s: %d %q, want 404", c.Name.Full, code, body)
		}
	}
	if seen != len(photos) {
		t.Fatalf("found %d of %d cards", seen, len(photos))
	}
}
