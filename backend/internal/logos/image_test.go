// @file image_test.go
// @description Tests sniffing against the allow-list and the sizes of raster logos (PNG, ICO, WebP), and the icons a page names.
package logos

import (
	"bytes"
	"encoding/binary"
	"image"
	"image/png"
	"net/url"
	"testing"
)

// pngOf is a blank PNG of n×n pixels.
func pngOf(t testing.TB, n int) []byte {
	t.Helper()
	var b bytes.Buffer
	if err := png.Encode(&b, image.NewNRGBA(image.Rect(0, 0, n, n))); err != nil {
		t.Fatal(err)
	}
	return b.Bytes()
}

// icoOf is an ICO directory naming one image per size (the images themselves are not needed for the size).
func icoOf(sizes ...int) []byte {
	b := []byte{0, 0, 1, 0, 0, 0}
	binary.LittleEndian.PutUint16(b[4:], uint16(len(sizes)))
	for _, s := range sizes {
		e := make([]byte, 16)
		e[0], e[1] = byte(s), byte(s) // 256 wraps to 0, as the format says
		b = append(b, e...)
	}
	return b
}

const svgLogo = `<?xml version="1.0"?><!-- logo --><svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 8 8"><rect width="8" height="8"/></svg>`

func TestSniff(t *testing.T) {
	cases := map[string][]byte{
		"image/png":     pngOf(t, 4),
		"image/jpeg":    []byte("\xff\xd8\xff\xe0rest"),
		"image/gif":     []byte("GIF89a...."),
		"image/webp":    []byte("RIFF\x00\x00\x00\x00WEBPVP8 "),
		"image/x-icon":  icoOf(32),
		"image/svg+xml": []byte(svgLogo),
	}
	for want, b := range cases {
		if got := Sniff(b); got != want {
			t.Errorf("Sniff = %q, want %q", got, want)
		}
	}
	for _, b := range [][]byte{[]byte("<html><body>hi</body></html>"), []byte("<svgx>"), []byte("%PDF-1.4"), {0, 0, 1, 0, 0, 0}, nil, []byte(`<script>alert(1)</script><svg>`)} {
		if got := Sniff(b); got != "" {
			t.Errorf("Sniff(%q) = %q, want refused", b, got)
		}
	}
}

func TestSizes(t *testing.T) {
	if w, h := Size(pngOf(t, 96), "image/png"); w != 96 || h != 96 {
		t.Errorf("png %dx%d", w, h)
	}
	if w, _ := Size(icoOf(16, 32, 256), "image/x-icon"); w != 256 {
		t.Errorf("ico takes the largest entry, got %d", w)
	}
	if w, _ := Size(icoOf(16), "image/x-icon"); w != 16 {
		t.Errorf("ico of 16 px read as %d", w)
	}
	vp8x := append([]byte("RIFF\x00\x00\x00\x00WEBPVP8X\x0a\x00\x00\x00\x00\x00\x00\x00"), 127, 0, 0, 63, 0, 0)
	if w, h := Size(vp8x, "image/webp"); w != 128 || h != 64 {
		t.Errorf("webp VP8X %dx%d", w, h)
	}
	if !sharpEnough([]byte(svgLogo), "image/svg+xml", 64) || sharpEnough(pngOf(t, 32), "image/png", 64) || !sharpEnough(pngOf(t, 64), "image/png", 64) {
		t.Error("SVG always scales; a raster logo needs the minimum size")
	}
}

func TestIconCandidates(t *testing.T) {
	page := []byte(`<!doctype html><html><head>
		<link rel="icon" href="/favicon-16.png" sizes="16x16">
		<link rel="shortcut icon" href="/favicon.ico">
		<link rel="icon" type="image/png" href="/icon-192.png" sizes="192x192">
		<link rel="apple-touch-icon" href="https://cdn.shop.example/touch.png">
		<link rel="icon" href="data:image/png;base64,AAAA">
		<link rel="mask-icon" href="/pinned.svg">
		<link rel="icon" href="/logo.svg" type="image/svg+xml">
		<link rel="icon" href="/icon-192.png#again" sizes="192x192">
		</head><body><link rel="icon" href="/late.png" sizes="512x512"></body></html>`)
	base, _ := url.Parse("https://www.shop.example/home/")
	got := iconCandidates(page, base, 64, 10)
	want := []string{"https://www.shop.example/logo.svg", "https://www.shop.example/icon-192.png", "https://cdn.shop.example/touch.png", "https://www.shop.example/favicon.ico"}
	if len(got) != len(want) {
		t.Fatalf("got %v", got)
	}
	for i, c := range got {
		if c.url != want[i] {
			t.Errorf("candidate %d = %s, want %s", i, c.url, want[i])
		}
	}
	if len(iconCandidates(page, base, 64, 2)) != 2 {
		t.Error("the limit caps how many icons are tried")
	}
}

func TestBIMILocation(t *testing.T) {
	cases := map[string]string{
		"v=BIMI1; l=https://bimi.bol.com/logo.svg; a=;": "https://bimi.bol.com/logo.svg",
		"v=BIMI1;l=https://x.example/l.svg":             "https://x.example/l.svg",
		"v=BIMI1; l=http://x.example/l.svg":             "",
		"v=BIMI1; l=":                                   "",
		"v=spf1 include:_spf.google.com ~all":           "",
		"v=BIMI2; l=https://x.example/l.svg":            "",
	}
	for in, want := range cases {
		if got := bimiLocation(in); got != want {
			t.Errorf("bimiLocation(%q) = %q, want %q", in, got, want)
		}
	}
}
