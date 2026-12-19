// @file image.go
// @description What a fetched logo is, from its bytes only (never from the server's Content-Type): the sniffed type
// from a short allow-list (PNG, JPEG, WebP, GIF, SVG, ICO) and its size in pixels, so a 16-pixel favicon is refused
// (no logo reads better than a blurry one). SVG scales, so it has no size to check.
// Used by: lookup.go, the logo route (the type it serves with).
package logos

import (
	"bytes"
	"encoding/binary"
	"image"
	_ "image/gif"  // registers the GIF size reader
	_ "image/jpeg" // registers the JPEG size reader
	_ "image/png"  // registers the PNG size reader
	"strings"
)

// Sniff returns the content type of a logo's bytes, or "" when they are none of the allowed kinds.
func Sniff(b []byte) string {
	switch {
	case bytes.HasPrefix(b, []byte("\x89PNG\r\n\x1a\n")):
		return "image/png"
	case bytes.HasPrefix(b, []byte("\xff\xd8\xff")):
		return "image/jpeg"
	case bytes.HasPrefix(b, []byte("GIF87a")), bytes.HasPrefix(b, []byte("GIF89a")):
		return "image/gif"
	case len(b) >= 12 && string(b[:4]) == "RIFF" && string(b[8:12]) == "WEBP":
		return "image/webp"
	case len(b) >= 6 && bytes.Equal(b[:4], []byte{0, 0, 1, 0}) && binary.LittleEndian.Uint16(b[4:6]) > 0:
		return "image/x-icon"
	case isSVG(b):
		return "image/svg+xml"
	}
	return ""
}

// isSVG accepts text whose first element is <svg>, after an optional byte-order mark, XML declaration, comments and
// a doctype.
func isSVG(b []byte) bool {
	s := strings.TrimPrefix(string(b[:min(len(b), 4096)]), "\ufeff")
	for {
		s = strings.TrimLeft(s, " \t\r\n")
		switch {
		case strings.HasPrefix(s, "<?"):
			_, rest, ok := strings.Cut(s, "?>")
			if !ok {
				return false
			}
			s = rest
		case strings.HasPrefix(s, "<!--"):
			_, rest, ok := strings.Cut(s, "-->")
			if !ok {
				return false
			}
			s = rest
		case strings.HasPrefix(strings.ToUpper(s), "<!DOCTYPE"):
			_, rest, ok := strings.Cut(s, ">")
			if !ok {
				return false
			}
			s = rest
		default:
			return strings.HasPrefix(s, "<svg") && len(s) > 4 && strings.ContainsRune(" \t\r\n>/", rune(s[4]))
		}
	}
}

// Size is the width and height of a raster logo (the largest image of an ICO); 0, 0 when it cannot be read.
func Size(b []byte, typ string) (int, int) {
	switch typ {
	case "image/png", "image/jpeg", "image/gif":
		c, _, err := image.DecodeConfig(bytes.NewReader(b))
		if err != nil {
			return 0, 0
		}
		return c.Width, c.Height
	case "image/webp":
		return webpSize(b)
	case "image/x-icon":
		return icoSize(b)
	}
	return 0, 0
}

// icoSize reads the directory of an ICO: the largest entry (a width byte of 0 means 256).
func icoSize(b []byte) (int, int) {
	n := int(binary.LittleEndian.Uint16(b[4:6]))
	best := 0
	for i := 0; i < n && 6+16*(i+1) <= len(b); i++ {
		e := b[6+16*i:]
		w, h := int(e[0]), int(e[1])
		if w == 0 {
			w = 256
		}
		if h == 0 {
			h = 256
		}
		if s := min(w, h); s > best {
			best = s
		}
	}
	return best, best
}

// webpSize reads the canvas of a WebP: VP8X, lossless VP8L or lossy VP8.
func webpSize(b []byte) (int, int) {
	if len(b) < 30 {
		return 0, 0
	}
	switch string(b[12:16]) {
	case "VP8X":
		w := 1 + (int(b[24]) | int(b[25])<<8 | int(b[26])<<16)
		h := 1 + (int(b[27]) | int(b[28])<<8 | int(b[29])<<16)
		return w, h
	case "VP8L":
		if b[20] != 0x2f {
			return 0, 0
		}
		bits := binary.LittleEndian.Uint32(b[21:25])
		return int(bits&0x3fff) + 1, int((bits>>14)&0x3fff) + 1
	case "VP8 ":
		if b[23] != 0x9d || b[24] != 0x01 || b[25] != 0x2a {
			return 0, 0
		}
		return int(binary.LittleEndian.Uint16(b[26:28]) & 0x3fff), int(binary.LittleEndian.Uint16(b[28:30]) & 0x3fff)
	}
	return 0, 0
}

// sharpEnough reports whether a logo of this type is at least minPx on its short side (SVG always is).
func sharpEnough(b []byte, typ string, minPx int) bool {
	if typ == "image/svg+xml" {
		return true
	}
	w, h := Size(b, typ)
	return min(w, h) >= minPx
}
