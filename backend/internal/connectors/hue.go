// @file hue.go
// @description NearestHue: the Harbour hue that is closest to a colour a provider gives a calendar (a CSS hex such as #3F7FD1 or Apple's #RRGGBBFF), so a connected calendar keeps something of the colour it has at its provider.
// Used by: connectors/google (calendarList backgroundColor), connectors/icloud (calendar-color).
package connectors

import (
	"strconv"
	"strings"
)

// hueRGB are Harbour's ten hues as the DAV layer writes them (dav/tz.go hueStroke).
var hueRGB = []struct {
	Name    string
	R, G, B int
}{
	{"gray", 0x8C, 0x85, 0x7D}, {"brown", 0xA0, 0x71, 0x4F}, {"orange", 0xD9, 0x77, 0x2B}, {"yellow", 0xC9, 0x9A, 0x06}, {"green", 0x3E, 0x9A, 0x5B},
	{"teal", 0x2A, 0x96, 0x90}, {"blue", 0x3F, 0x7F, 0xD1}, {"purple", 0x7F, 0x62, 0xD1}, {"pink", 0xCF, 0x5C, 0x8E}, {"red", 0xCC, 0x4B, 0x3E},
}

// NearestHue returns the hue closest to a colour like "#RRGGBB" or "#RRGGBBAA"; "gray" when the text is not a colour.
func NearestHue(color string) string {
	c := strings.TrimPrefix(strings.TrimSpace(color), "#")
	if len(c) != 6 && len(c) != 8 {
		return "gray"
	}
	v, err := strconv.ParseUint(c[:6], 16, 32)
	if err != nil {
		return "gray"
	}
	r, g, b := int(v>>16&0xFF), int(v>>8&0xFF), int(v&0xFF)
	best, bestD := "gray", 1<<30
	for _, h := range hueRGB {
		d := (r-h.R)*(r-h.R) + (g-h.G)*(g-h.G) + (b-h.B)*(b-h.B)
		if d < bestD {
			best, bestD = h.Name, d
		}
	}
	return best
}
