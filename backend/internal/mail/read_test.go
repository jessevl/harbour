// @file read_test.go
// @description Tests of the reader on its own: the limits the hostile corpus cannot hold in a committed file (nesting 50, 1,000 parts, a header over 2 MiB), part numbering and download of a part, attachment names (a right-to-left override removed, directories dropped), cid: images, multipart/alternative, a forwarded message and a multipart without a boundary.
package mail_test

import (
	"fmt"
	"os"
	"strings"
	"testing"
	"time"

	"harbour/internal/mail"
)

func readOpts() mail.ReadOptions {
	return mail.ReadOptions{
		ImageURL: func(n int, _ string) string { return fmt.Sprintf("/api/mail/img/i%d", n) },
		PartURL:  func(part string) string { return "/api/mail/img/p" + part },
	}
}

func mustRead(t *testing.T, raw string) *mail.Reading {
	t.Helper()
	start := time.Now()
	rd, err := mail.ReadMessage([]byte(raw), readOpts())
	if err != nil {
		t.Fatal(err)
	}
	if d := time.Since(start); d > 3*time.Second {
		t.Errorf("reading took %s", d)
	}
	return rd
}

const hdr = "From: a@example.org\r\nSubject: s\r\nMIME-Version: 1.0\r\n"

func TestNestingStopsAtTwenty(t *testing.T) {
	var b strings.Builder
	b.WriteString(hdr)
	n := 50
	for i := 0; i < n; i++ {
		fmt.Fprintf(&b, "Content-Type: multipart/mixed; boundary=\"b%d\"\r\n\r\n--b%d\r\n", i, i)
		if i == 5 {
			// a body at depth 6 survives, then the nesting goes on in the same part
			b.WriteString("Content-Type: text/plain\r\n\r\nMARKER-SHALLOW\r\n--b5\r\n")
		}
	}
	b.WriteString("Content-Type: text/plain\r\n\r\nMARKER-DEEP\r\n")
	for i := n - 1; i >= 0; i-- {
		fmt.Fprintf(&b, "--b%d--\r\n", i)
	}
	rd := mustRead(t, b.String())
	if !strings.Contains(rd.Result.Text, "MARKER-SHALLOW") {
		t.Errorf("a part at depth 6 was lost: %q", rd.Result.Text)
	}
	if strings.Contains(rd.Result.Text, "MARKER-DEEP") {
		t.Error("a part at depth 50 was read")
	}
}

func TestPartsStopAtTwoHundred(t *testing.T) {
	var b strings.Builder
	b.WriteString(hdr + "Content-Type: multipart/mixed; boundary=\"p\"\r\n\r\n")
	for i := 1; i <= 1000; i++ {
		fmt.Fprintf(&b, "--p\r\nContent-Type: text/plain\r\n\r\nPART-%04d\r\n", i)
	}
	b.WriteString("--p--\r\n")
	rd := mustRead(t, b.String())
	if !strings.Contains(rd.Result.Text, "PART-0001") || !strings.Contains(rd.Result.Text, "PART-0199") {
		t.Error("the first parts were lost")
	}
	if strings.Contains(rd.Result.Text, "PART-0300") {
		t.Error("parts after 200 were read")
	}
}

func TestHeaderOverTwoMiBShowsTheBodyAsText(t *testing.T) {
	big := hdr + "X-Pad: " + strings.Repeat("a", 2<<20+100) + "\r\nContent-Type: text/html\r\n\r\n<script>alert(1)</script>MARKER-BODY\r\n"
	rd := mustRead(t, big)
	if rd.Format != "text" || !strings.Contains(rd.Result.Text, "MARKER-BODY") || strings.Contains(rd.Result.HTML, "<script") {
		t.Errorf("format %s, html %.200s", rd.Format, rd.Result.HTML)
	}
}

func TestAttachmentsPartsAndNames(t *testing.T) {
	raw, err := os.ReadFile("../sanitize/testdata/hostile/23-attachments.eml")
	if err != nil {
		t.Fatal(err)
	}
	rd := mustRead(t, string(raw))
	var names []string
	for _, a := range rd.Attachments {
		names = append(names, a.Name)
		if strings.ContainsAny(a.Name, "‮‭⁦") {
			t.Errorf("name %q keeps a direction override", a.Name)
		}
		if a.Inline {
			t.Errorf("%s is marked inline", a.Name)
		}
	}
	want := []string{"invoice.pdf.exe", "page.html", "fdp.exe"}
	if strings.Join(names, ",") != strings.Join(want, ",") {
		t.Fatalf("attachments = %v, want %v", names, want)
	}
	if rd.Attachments[0].Part != "2" || rd.Attachments[0].Size != 12 {
		t.Errorf("first attachment = %+v", rd.Attachments[0])
	}
	if p := mail.PartOf(raw, "2"); p == nil || len(p.Data) != 12 || p.Name != "invoice.pdf.exe" {
		t.Errorf("part 2 = %+v", p)
	}
	if mail.PartOf(raw, "9") != nil || mail.PartOf(raw, "") != nil || mail.PartOf(raw, "2.1") != nil {
		t.Error("a part that does not exist was found")
	}
	if strings.Contains(rd.Result.HTML, "MARKER-23-ATTACHED-HTML") || !strings.Contains(rd.Result.Text, "MARKER-23-inline") {
		t.Errorf("body parts wrong: %.300s", rd.Result.HTML)
	}
}

func TestDirectoriesAreDroppedFromNames(t *testing.T) {
	raw := hdr + "Content-Type: multipart/mixed; boundary=\"x\"\r\n\r\n--x\r\nContent-Type: text/plain\r\n\r\nhi\r\n--x\r\nContent-Type: application/pdf\r\nContent-Disposition: attachment; filename=\"../../etc/passwd\"\r\n\r\nPDF\r\n--x--\r\n"
	rd := mustRead(t, raw)
	if len(rd.Attachments) != 1 || rd.Attachments[0].Name != "passwd" {
		t.Errorf("attachments = %+v", rd.Attachments)
	}
}

func TestCIDImagesPointAtTheirPart(t *testing.T) {
	raw := hdr + "Content-Type: multipart/related; boundary=\"r\"\r\n\r\n--r\r\nContent-Type: text/html\r\n\r\n<p>MARKER</p><img src=\"cid:Logo@x\"><img src=\"cid:gone@x\"><img src=\"https://cdn.example/a.png\">\r\n--r\r\nContent-Type: image/png\r\nContent-ID: <logo@x>\r\nContent-Transfer-Encoding: base64\r\n\r\niVBORw0KGgo=\r\n--r--\r\n"
	rd := mustRead(t, raw)
	if !strings.Contains(rd.Result.HTML, `src="/api/mail/img/p2"`) || strings.Contains(rd.Result.HTML, "gone@x") || strings.Contains(rd.Result.HTML, "cid:") {
		t.Errorf("html = %s", rd.Result.HTML)
	}
	if len(rd.Result.Images) != 1 || rd.Result.Images[0].URL != "https://cdn.example/a.png" || !strings.Contains(rd.Result.HTML, "/api/mail/img/i0") {
		t.Errorf("remote images = %+v, html %s", rd.Result.Images, rd.Result.HTML)
	}
	if len(rd.Attachments) != 1 || !rd.Attachments[0].Inline || rd.Attachments[0].Part != "2" {
		t.Errorf("attachments = %+v", rd.Attachments)
	}
	// Without a PartURL the cid image is dropped.
	rd2, _ := mail.ReadMessage([]byte(raw), mail.ReadOptions{})
	if strings.Contains(rd2.Result.HTML, "<img") {
		t.Errorf("images kept without a hook: %s", rd2.Result.HTML)
	}
}

func TestAlternativeShowsTheHTML(t *testing.T) {
	raw := hdr + "Content-Type: multipart/alternative; boundary=\"a\"\r\n\r\n--a\r\nContent-Type: text/plain\r\n\r\nPLAIN-ONLY\r\n--a\r\nContent-Type: text/html\r\n\r\n<p>HTML-ONLY</p><script>x()</script>\r\n--a--\r\n"
	rd := mustRead(t, raw)
	if rd.Format != "html" || !strings.Contains(rd.Result.HTML, "HTML-ONLY") || strings.Contains(rd.Result.HTML, "PLAIN-ONLY") || strings.Contains(rd.Result.HTML, "<script") {
		t.Errorf("format %s: %s", rd.Format, rd.Result.HTML)
	}
}

func TestForwardedMessageIsItsOwnDocumentAndNumbered(t *testing.T) {
	raw := hdr + "Content-Type: multipart/mixed; boundary=\"m\"\r\n\r\n--m\r\nContent-Type: text/plain\r\n\r\nSee below\r\n--m\r\nContent-Type: message/rfc822\r\n\r\n" +
		"From: b@example.org\r\nSubject: inner\r\nContent-Type: multipart/mixed; boundary=\"in\"\r\n\r\n--in\r\nContent-Type: text/html\r\n\r\n<p>INNER</p><script>x()</script>\r\n--in\r\nContent-Type: application/pdf\r\nContent-Disposition: attachment; filename=inner.pdf\r\n\r\nPDFDATA\r\n--in--\r\n\r\n--m--\r\n"
	rd := mustRead(t, raw)
	if !strings.Contains(rd.Result.HTML, "INNER") || strings.Contains(rd.Result.HTML, "<script") {
		t.Errorf("html = %s", rd.Result.HTML)
	}
	if len(rd.Attachments) != 1 || rd.Attachments[0].Part != "2.2" {
		t.Fatalf("attachments = %+v", rd.Attachments)
	}
	if p := mail.PartOf([]byte(raw), "2.2"); p == nil || !strings.HasPrefix(string(p.Data), "PDFDATA") {
		t.Errorf("part 2.2 = %+v", p)
	}
}

func TestMultipartWithoutBoundaryIsText(t *testing.T) {
	rd := mustRead(t, hdr+"Content-Type: multipart/mixed\r\n\r\nMARKER-NOBOUNDARY <script>x()</script>\r\n")
	if rd.Format != "text" || !strings.Contains(rd.Result.Text, "MARKER-NOBOUNDARY") || strings.Contains(rd.Result.HTML, "<script") {
		t.Errorf("format %s: %s", rd.Format, rd.Result.HTML)
	}
}

func TestEstimatedHeightGrowsWithTheText(t *testing.T) {
	short := mustRead(t, hdr+"Content-Type: text/plain\r\n\r\nhi\r\n")
	long := mustRead(t, hdr+"Content-Type: text/plain\r\n\r\n"+strings.Repeat("a long line of words to wrap over the column. ", 200)+"\r\n")
	if mail.EstimateHeight(short.Result.Text, nil) >= mail.EstimateHeight(long.Result.Text, nil) {
		t.Error("height does not grow with the text")
	}
}
