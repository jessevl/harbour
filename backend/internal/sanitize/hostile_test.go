// @file hostile_test.go
// @description The hostile-mail corpus: every testdata/hostile/NN-name.eml (or its generator, for bodies too big to commit) runs through mail.ReadMessage, the reader the body endpoint uses (go-message parse, charset decoding, part limits, sanitize), and is checked against its NN-name.want.json and the general invariants (design §7). 28 fixtures; the test fails if one is missing. It is an external test package because mail imports sanitize.
// Used by: go test.
package sanitize_test

import (
	"bytes"
	"encoding/json"
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"harbour/internal/mail"
	"harbour/internal/sanitize"
)

var update = flag.Bool("update", false, "rewrite golden files")

const fixtureCount = 28

type want struct {
	Absent   []string           `json:"absent"`
	Present  []string           `json:"present"`
	Trackers *sanitize.Trackers `json:"trackers"`
	Images   *int               `json:"images"`
	Trunc    bool               `json:"truncated"`
	Quoted   bool               `json:"quoted"`
}

// readEML runs the read path on raw: the reader the endpoint uses, with proxy-shaped URLs.
func readEML(t testing.TB, raw []byte) sanitize.Result {
	t.Helper()
	rd, err := mail.ReadMessage(raw, mail.ReadOptions{
		ImageURL: func(n int, _ string) string { return fmt.Sprintf("/api/mail/img/t%d", n+1) },
		PartURL:  func(part string) string { return "/api/mail/img/p" + part },
	})
	if err != nil {
		t.Fatalf("parse: %v", err)
	}
	return rd.Result
}

// generated fixtures are too big to commit; their .want.json still lives beside the name.
var generated = map[string]func() []byte{
	"19-data-images": genDataImages,
	"25-size":        genSize,
}

func genDataImages() []byte {
	var b bytes.Buffer
	b.WriteString("From: a@example.org\nSubject: data\nMIME-Version: 1.0\nContent-Type: text/html; charset=utf-8\n\n")
	b.WriteString("<p>MARKER-19</p>")
	b.WriteString(`<img src="data:image/png;base64,iVBORw0KGgoAAAANSUhEUgAAAAEAAAABCAYAAAAfFcSJAAAADUlEQVR42mNkYPhfDwAChwGA60e6kgAAAABJRU5ErkJggg==" width="40" alt="small">`)
	b.WriteString(`<img src="data:image/png;base64,` + strings.Repeat("A", 400000) + `" alt="big">`)
	b.WriteString(`<img src="data:image/svg+xml;base64,PHN2ZyBvbmxvYWQ9ImFsZXJ0KDEpIj48L3N2Zz4=" alt="svg">`)
	return b.Bytes()
}

func genSize() []byte {
	var b bytes.Buffer
	b.WriteString("From: a@example.org\nSubject: big\nMIME-Version: 1.0\nContent-Type: text/html; charset=utf-8\n\n<html><body>")
	b.WriteString(strings.Repeat("<div>", 10000))
	b.WriteString("MARKER-25")
	b.WriteString(strings.Repeat("</div>", 10000))
	for b.Len() < 5<<20 {
		b.WriteString("<p>filler filler filler filler filler filler filler filler</p>\n")
	}
	b.WriteString("<p>MARKER-25-END</p></body></html>")
	return b.Bytes()
}

func TestHostileCorpus(t *testing.T) {
	wants, err := filepath.Glob("testdata/hostile/*.want.json")
	if err != nil {
		t.Fatal(err)
	}
	if len(wants) != fixtureCount {
		t.Fatalf("found %d fixtures, want %d", len(wants), fixtureCount)
	}
	for _, wf := range wants {
		name := strings.TrimSuffix(filepath.Base(wf), ".want.json")
		t.Run(name, func(t *testing.T) {
			var w want
			data, err := os.ReadFile(wf)
			if err != nil {
				t.Fatal(err)
			}
			if err := json.Unmarshal(data, &w); err != nil {
				t.Fatalf("%s: %v", wf, err)
			}
			var raw []byte
			if gen, ok := generated[name]; ok {
				raw = gen()
			} else if raw, err = os.ReadFile(strings.TrimSuffix(wf, ".want.json") + ".eml"); err != nil {
				t.Fatal(err)
			}
			start := time.Now()
			res := readEML(t, raw)
			if d := time.Since(start); d > 3*time.Second {
				t.Errorf("took %s", d)
			}
			sanitize.CheckInvariants(t, res.HTML)
			sanitize.CheckRaw(t, res.HTML)
			lower := strings.ToLower(res.HTML)
			for _, a := range w.Absent {
				if strings.Contains(lower, strings.ToLower(a)) {
					t.Errorf("output contains %q:\n%s", a, sanitize.Clip(res.HTML))
				}
			}
			for _, p := range w.Present {
				if !strings.Contains(res.HTML, p) && !strings.Contains(res.Text, p) {
					t.Errorf("output lacks %q:\n%s", p, sanitize.Clip(res.HTML))
				}
			}
			if w.Trackers != nil && *w.Trackers != res.Trackers {
				t.Errorf("trackers = %+v, want %+v", res.Trackers, *w.Trackers)
			}
			if w.Images != nil && len(res.Images) != *w.Images {
				t.Errorf("images = %d, want %d", len(res.Images), *w.Images)
			}
			if res.Truncated != w.Trunc {
				t.Errorf("truncated = %v, want %v", res.Truncated, w.Trunc)
			}
			if res.Quoted != w.Quoted {
				t.Errorf("quoted = %v, want %v", res.Quoted, w.Quoted)
			}
			if name == "28-newsletter" {
				golden(t, "testdata/newsletter.golden.html", res.HTML)
			}
		})
	}
}

func golden(t *testing.T, path, got string) {
	t.Helper()
	if *update {
		if err := os.WriteFile(path, []byte(got), 0o644); err != nil {
			t.Fatal(err)
		}
		return
	}
	wantB, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if string(wantB) != got {
		t.Errorf("output differs from %s (run with -update and read the diff):\n%s", path, sanitize.Clip(got))
	}
}

func TestDeepNestingIsFast(t *testing.T) {
	src := strings.Repeat("<div>", 10000) + "MARKER-DEEP" + strings.Repeat("</div>", 10000)
	start := time.Now()
	res, err := sanitize.HTML([]byte(src), sanitize.Options{})
	if err != nil {
		t.Fatal(err)
	}
	if d := time.Since(start); d > time.Second {
		t.Errorf("10,000 nested divs took %s", d)
	}
	if !strings.Contains(res.HTML, "MARKER-DEEP") {
		t.Errorf("text lost")
	}
	sanitize.CheckInvariants(t, res.HTML)
}
