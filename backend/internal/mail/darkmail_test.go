// @file darkmail_test.go
// @description Which mail is inverted in the dark theme, and that the light theme and the plain dark paper stay as they were.
package mail

import (
	"strings"
	"testing"
)

func TestDesignedMail(t *testing.T) {
	cases := map[string]bool{
		`<p>Hello <b>there</b></p>`:                              false,
		`<table bgcolor="#ffffff"><tr><td>x</td></tr></table>`:   true,
		`<td background="https://x/img.png">x</td>`:              true,
		`<p style="color:#333">x</p>`:                            true,
		`<div style="margin:0;background-color:#eee">x</div>`:    true,
		`<style>.a{background:#fff}</style><p class="a">x</p>`:   true,
		`<p style="text-decoration:underline">colour: words</p>`: false,
	}
	for in, want := range cases {
		if got := designedMail(in); got != want {
			t.Errorf("designedMail(%q) = %v, want %v", in, got, want)
		}
	}
}

func TestBuildDocumentDark(t *testing.T) {
	plain := buildDocument(`<p>Hi</p>`, "http://h.test", "dark")
	if strings.Contains(plain, "invert(") || !strings.Contains(plain, "background:#171515") {
		t.Errorf("plain mail in the dark theme should sit on the dark paper, got %s", plain)
	}
	designed := buildDocument(`<table bgcolor="#fff"><tr><td>x</td></tr></table><img src="a">`, "http://h.test", "dark")
	if !strings.Contains(designed, "html{background:#E8EAEA") || strings.Count(designed, "invert(1) hue-rotate(180deg)") != 2 {
		t.Errorf("designed mail should be inverted with pictures put back, got %s", designed)
	}
	light := buildDocument(`<table bgcolor="#fff"><tr><td>x</td></tr></table>`, "http://h.test", "light")
	if strings.Contains(light, "invert(") || !strings.Contains(light, "background:#FFFFFF") {
		t.Errorf("light theme must not change, got %s", light)
	}
}
