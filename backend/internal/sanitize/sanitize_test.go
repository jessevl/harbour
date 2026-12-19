// @file sanitize_test.go
// @description Unit tests for the pieces under the corpus: the image seam (Options), the CSS
// filter, the link cleaner and plain text.
// Used by: go test.
package sanitize

import (
	"strings"
	"testing"
)

func TestImageSeam(t *testing.T) {
	var calls []string
	opt := Options{ImageURL: func(n int, raw string) string {
		calls = append(calls, raw)
		return "/api/mail/img/x" + string(rune('0'+n))
	}}
	res, err := HTML([]byte(`<img src="https://a.example/1.png"><img src="//a.example/1.png"><img src="https://b.example/2.png" width="50" height="20">`), opt)
	if err != nil {
		t.Fatal(err)
	}
	// "//a.example/1.png" is the same image as "https://a.example/1.png": one call.
	if len(calls) != 2 || len(res.Images) != 2 {
		t.Fatalf("calls %v images %v", calls, res.Images)
	}
	if res.Images[1].Width != 50 || res.Images[1].Height != 20 {
		t.Errorf("declared size lost: %+v", res.Images[1])
	}
	if strings.Count(res.HTML, "/api/mail/img/x0") != 2 {
		t.Errorf("same image should reuse its index: %s", res.HTML)
	}
}

func TestNoImageHookDropsRemoteImages(t *testing.T) {
	res, _ := HTML([]byte(`<p>x</p><img src="https://a.example/1.png">`), Options{})
	if strings.Contains(res.HTML, "<img") || len(res.Images) != 0 {
		t.Errorf("remote image survived: %s", res.HTML)
	}
}

func TestHookReturningEmptyDropsImage(t *testing.T) {
	res, _ := HTML([]byte(`<img src="https://a.example/1.png">`), Options{ImageURL: func(int, string) string { return "" }})
	if strings.Contains(res.HTML, "<img") {
		t.Errorf("image survived: %s", res.HTML)
	}
}

func TestCSSFilter(t *testing.T) {
	rw := func(raw string) (string, bool) { return "/api/mail/img/t", strings.HasPrefix(raw, "https://") }
	cases := []struct{ in, want string }{
		{"color:red;position:fixed", "color:red"},
		{"COLOR : Red ; Z-Index : 9", "color:Red"},
		{"background:url(https://x.example/a.png) no-repeat", `background:url("/api/mail/img/t") no-repeat`},
		{"background:url('javascript:alert(1)')", ""},
		{"width:expression(alert(1))", ""},
		{"background:u\\72l(https://x.example/a.png)", ""},
		{"margin:-10px", ""},
		{"margin:0 auto", "margin:0 auto"},
		{"display:none", ""},
		{"display:block", "display:block"},
		{"width:100vw", ""},
		{"color:red/*;position:fixed*/;font-size:12px", "color:red;font-size:12px"},
		{"font-family:'Helvetica Neue',Arial;color:rgb(1,2,3)", "font-family:'Helvetica Neue',Arial;color:rgb(1,2,3)"},
		{"content:url(https://x.example/a.png)", ""},
		{"background-image:image-set(url(https://x.example/a.png) 1x)", ""},
	}
	for _, c := range cases {
		if got := sanitizeDecls(c.in, rw); got != c.want {
			t.Errorf("sanitizeDecls(%q) = %q, want %q", c.in, got, c.want)
		}
	}
}

func TestSheetFilter(t *testing.T) {
	got := sanitizeSheet(`@charset "x"; @import url(a.css); a{color:red} @font-face{src:url(x)} @media (max-width:600px){ p{margin:0} } @keyframes k{from{top:0}} p{position:fixed}`, nil, 0)
	want := `a{color:red}@media (max-width:600px){p{margin:0}}`
	if got != want {
		t.Errorf("got %q want %q", got, want)
	}
}

func TestCleanLink(t *testing.T) {
	cases := []struct {
		in, want string
		tracked  bool
	}{
		{"https://a.example/p?x=1", "https://a.example/p?x=1", false},
		{"https://a.example/p?utm_source=a&x=1&fbclid=z", "https://a.example/p?x=1", true},
		{"https://a.example/p?utm_source=a", "https://a.example/p", true},
		{"https://www.google.com/url?q=https%3A%2F%2Fb.example%2F%3Futm_medium%3Dx&sa=D", "https://b.example/", true},
		{"https://www.google.com/search?q=cats", "https://www.google.com/search?q=cats", false},
		{"https://us2.list-manage.com/track/click?u=1", "https://us2.list-manage.com/track/click?u=1", true},
	}
	for _, c := range cases {
		got, tracked := cleanLink(c.in)
		if got != c.want || tracked != c.tracked {
			t.Errorf("cleanLink(%q) = %q,%v want %q,%v", c.in, got, tracked, c.want, c.tracked)
		}
	}
}

func TestQuotedGmailBlock(t *testing.T) {
	res, _ := HTML([]byte(`<p>reply</p><div class="gmail_quote">On Mon, A wrote:<blockquote class="gmail_quote">older</blockquote></div>`), Options{})
	if !res.Quoted || strings.Count(res.HTML, "<details>") != 1 {
		t.Errorf("want one folded block: %s", res.HTML)
	}
}

func TestPlainTextFoldsAttributionAndQuotes(t *testing.T) {
	p := PlainText("Thanks!\n\nOn Mon 2 Nov, A wrote:\n> hi\n> there\n")
	if !p.Quoted || !strings.Contains(p.HTML, "<details><summary>…</summary>On Mon 2 Nov, A wrote:") {
		t.Errorf("%s", p.HTML)
	}
}

func TestDefangKeepsTextReadable(t *testing.T) {
	res, _ := HTML([]byte(`<p>type javascript:void(0) here</p>`), Options{})
	if strings.Contains(res.HTML, "javascript:") || !strings.Contains(res.Text, "javascript:") {
		t.Errorf("html %q text %q", res.HTML, res.Text)
	}
}

func TestTruncated(t *testing.T) {
	src := "<p>" + strings.Repeat("é", MaxHTML) + "</p>"
	res, _ := HTML([]byte(src), Options{})
	if !res.Truncated || len(res.HTML) > MaxHTML+200 {
		t.Errorf("truncated=%v len=%d", res.Truncated, len(res.HTML))
	}
}

// Hidden images are dropped and counted however the declaration is spaced.
func TestSpacedHiddenImagesAreTrackers(t *testing.T) {
	for _, style := range []string{"display: none", "display : none", "visibility : hidden", "visibility:hidden"} {
		opt := Options{ImageURL: func(n int, _ string) string { return "/api/mail/img/x" }}
		res, err := HTML([]byte(`<p>x</p><img src="https://e.example/a.png" style="`+style+`" width="300" height="200">`), opt)
		if err != nil {
			t.Fatal(err)
		}
		if strings.Contains(res.HTML, "<img") || res.Trackers.Pixels != 1 {
			t.Errorf("%q: image kept or not counted: %s pixels=%d", style, res.HTML, res.Trackers.Pixels)
		}
	}
}
