// @file compose_test.go
// @description The compose set: every case of shared/compose-vectors.json (the file the TypeScript editor's
// serializers run too), hostile input that must never come out active, and the model being stable (its own HTML and
// its own text read back to the same thing).
// Used by: go test.
package sanitize

import (
	"encoding/json"
	"os"
	"regexp"
	"strings"
	"testing"
)

type composeVectors struct {
	HTML []struct {
		Name, In, HTML, Text string
	} `json:"html"`
	Text []struct {
		Name, In, HTML string
	} `json:"text"`
}

func loadComposeVectors(t *testing.T) composeVectors {
	t.Helper()
	raw, err := os.ReadFile("../../../shared/compose-vectors.json")
	if err != nil {
		t.Fatal(err)
	}
	var v composeVectors
	if err := json.Unmarshal(raw, &v); err != nil {
		t.Fatal(err)
	}
	if len(v.HTML) < 10 || len(v.Text) < 3 {
		t.Fatalf("too few cases: %d html, %d text", len(v.HTML), len(v.Text))
	}
	return v
}

func TestComposeVectors(t *testing.T) {
	v := loadComposeVectors(t)
	for _, c := range v.HTML {
		t.Run("html: "+c.Name, func(t *testing.T) {
			got := Compose(c.In)
			if got.HTML != c.HTML {
				t.Errorf("html\n got %q\nwant %q", got.HTML, c.HTML)
			}
			if got.Text != c.Text {
				t.Errorf("text\n got %q\nwant %q", got.Text, c.Text)
			}
			// The canonical form reads back to itself.
			if again := Compose(got.HTML); again != got {
				t.Errorf("not stable: %q", again.HTML)
			}
		})
	}
	for _, c := range v.Text {
		t.Run("text: "+c.Name, func(t *testing.T) {
			got := ComposeText(c.In)
			if got.HTML != c.HTML {
				t.Errorf("html\n got %q\nwant %q", got.HTML, c.HTML)
			}
			if again := Compose(got.HTML); again.Text != got.Text {
				t.Errorf("the HTML of a text reads as %q, the text as %q", again.Text, got.Text)
			}
		})
	}
}

func TestComposeNeverActive(t *testing.T) {
	for _, in := range []string{
		`<a href="jav&#x09;ascript:alert(1)">x</a>`,
		`<a href=" javascript:alert(1)">x</a>`,
		`<a href="JAVASCRIPT:alert(1)">x</a>`,
		`<a href="vbscript:x">x</a>`,
		`<svg><a href="javascript:x"><text>t</text></a></svg>`,
		`<iframe src="https://evil.example"></iframe><object data="x"></object>`,
		`<form action="https://evil.example"><input name="pw"><button>Go</button></form>`,
		`<p style="background:url(javascript:x)">x</p>`,
		`<math><mi xlink:href="javascript:x">m</mi></math>`,
		`<p>javascript:alert(1)</p>`,
		`<a href="https://ok.example/" onclick="x()" target="_top" rel="opener">ok</a>`,
		`<table background="javascript:x"><tr><td>c</td></tr></table>`,
		`<noscript><img src=x onerror=alert(1)></noscript>`,
		`<template><script>x</script></template>`,
		`<p>` + strings.Repeat("<div>", 300) + "deep" + strings.Repeat("</div>", 300) + `</p>`,
	} {
		got := Compose(in)
		l := strings.ToLower(got.HTML)
		for _, bad := range []string{"<script", "<iframe", "<svg", "<math", "<form", "<input", "<button", "<object", "<img", "onclick", "onerror", "target=", "rel=", `href="javascript`, `href="vbscript`, "background"} {
			if strings.Contains(l, bad) {
				t.Errorf("%q came out as %q (%s)", in, got.HTML, bad)
			}
		}
		for _, m := range regexp.MustCompile(`style="([^"]*)"`).FindAllStringSubmatch(got.HTML, -1) {
			if !allowedStyle.MatchString(m[1]) {
				t.Errorf("%q came out with the style %q", in, m[1])
			}
		}
		if strings.Contains(l, "<a ") && !strings.Contains(l, `href="https://ok.example/"`) && !strings.Contains(l, `href="mailto:`) {
			t.Errorf("%q kept a link: %q", in, got.HTML)
		}
	}
}

// allowedStyle is every style the compose set writes: an alignment, a picture's size, or the marks of a run.
var allowedStyle = regexp.MustCompile(`^(text-align:(center|right)|(width:100%;)?max-width:100%;height:auto|(color:#[0-9a-f]{6}|background-color:#[0-9a-f]{6}|font-size:(small|large))(;(color:#[0-9a-f]{6}|background-color:#[0-9a-f]{6}|font-size:(small|large)))*)$`)

func TestComposeOnlyTheComposeSet(t *testing.T) {
	got := Compose(`<h2>Head</h2><p><u>u</u><s>s</s><code>c</code><sub>2</sub><mark>m</mark></p><dl><dt>t</dt><dd>d</dd></dl><hr><pre>a
  b</pre>`)
	allowed := map[string]bool{"p": true, "h3": true, "br": true, "strong": true, "em": true, "u": true, "s": true, "a": true, "ul": true, "ol": true, "li": true, "blockquote": true, "hr": true, "span": true}
	for _, tag := range strings.Split(got.HTML, "<")[1:] {
		name := strings.TrimPrefix(strings.FieldsFunc(tag, func(r rune) bool { return r == '>' || r == ' ' })[0], "/")
		if !allowed[name] {
			t.Errorf("element %q in %q", name, got.HTML)
		}
	}
	if got.Text != "Head\nusc2m\nt\nd\n---\na\nb" {
		t.Errorf("text = %q", got.Text)
	}
}

func FuzzCompose(f *testing.F) {
	for _, s := range []string{"<p>a</p>", "<ul><li>x<ol><li>y</li></ol></li></ul>", "<h2>a</h2><s><u>b</u></s>", "<blockquote><blockquote>q</blockquote></blockquote>", "a\n> b\n- c"} {
		f.Add(s)
	}
	f.Fuzz(func(t *testing.T, in string) {
		got := Compose(in)
		if again := Compose(got.HTML); again.HTML != got.HTML {
			t.Errorf("unstable: %q -> %q -> %q", in, got.HTML, again.HTML)
		}
		_ = ComposeText(in)
	})
}

func TestComposeNestingIsCapped(t *testing.T) {
	in := strings.Repeat("<ul><li>x", 12) + strings.Repeat("</li></ul>", 12)
	got := Compose(in)
	if n := strings.Count(got.HTML, "<ul>"); n != composeMaxLevels {
		t.Errorf("%d nested lists in %q, want %d", n, got.HTML, composeMaxLevels)
	}
	if again := Compose(got.HTML); again != got {
		t.Errorf("not stable: %q", again.HTML)
	}
}
