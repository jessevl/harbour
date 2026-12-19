// @file darkmail.go
// @description How a mail follows the dark theme. Mail that sets no colours of its own is drawn on the dark paper in the light ink. Mail that does (bgcolor, background, or a colour in a style: a designed newsletter) cannot be recoloured by a script in the sandboxed frame, so the whole page is inverted with its hue turned back (invert + hue-rotate) and every picture is inverted again, which keeps logos and photos as they were made. The reader's "Show original colours" asks for the light document instead.
// Used by: readdoc.go.
package mail

import "regexp"

// designedRe finds the places a mail sets its own colours: the old bgcolor and background attributes and a colour in a style attribute or style element (the sanitizer keeps only colour properties it knows).
var designedRe = regexp.MustCompile(`(?i)\sbgcolor\s*=|\sbackground\s*=|(?:^|[\s;"'{])(?:background(?:-color)?|color)\s*:`)

// designedMail reports whether a sanitized fragment brings its own colours.
func designedMail(fragment string) bool {
	return designedRe.MatchString(fragment)
}

// invertedCSS is the document style for designed mail in the dark theme: the page is painted with the inverse of the dark paper and ink, then inverted with its hue turned back, and each picture is inverted once more to be itself again.
const invertedCSS = `html{background:#E8EAEA;color:#0D1116;filter:invert(1) hue-rotate(180deg)}` +
	`img,video,picture,[style*="url("]{filter:invert(1) hue-rotate(180deg)}`
