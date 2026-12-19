// @file readdoc_test.go
// @description The reader's page carries exactly one script, the measure script (height, and the fit of a mail wider than the frame), and the policy allows its address and nothing else; a phone-wide page keeps a 16 px margin.
package mail

import (
	"strings"
	"testing"
)

func TestBuildDocumentMeasureScript(t *testing.T) {
	doc := buildDocument(`<p>Hi</p>`, "http://h.test", "light")
	if n := strings.Count(doc, "<script"); n != 1 || !strings.Contains(doc, `<script src="http://h.test/api/mail/measure.js"></script>`) {
		t.Fatalf("want one script, the reporter by address: %s", doc)
	}
	if !strings.Contains(doc, "script-src http://h.test/api/mail/measure.js;") {
		t.Errorf("the policy must allow the reporter's address only: %s", doc)
	}
	if strings.Contains(buildDocument(`<p>Hi</p>`, "", "light"), "<script") {
		t.Error("no origin, no script")
	}
}

// A mail wider than the frame is fitted: the script scales the body with zoom (to half at most), measures at zoom 1 and
// posts the width a mail still too wide needs; a phone-wide page keeps a 16 px margin.
func TestBuildDocumentFitsWideMail(t *testing.T) {
	for _, want := range []string{"M=0.5", "b.style.zoom=''", "Math.max(M,a/w)", "harbourMailWidth:m", "addEventListener('resize',s)"} {
		if !strings.Contains(measureScript, want) {
			t.Errorf("measure script lacks %q: %s", want, measureScript)
		}
	}
	if doc := buildDocument(`<p>Hi</p>`, "http://h.test", "light"); !strings.Contains(doc, "@media (max-width:480px){body{padding:16px}}") {
		t.Errorf("no narrow padding: %s", doc)
	}
}
