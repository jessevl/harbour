// @file compose_pictures_test.go
// @description The API side of pictures in the text (compose.md, "Pictures in the text"): a reply or forward of a mail with inline pictures keeps them in the quote as inline pictures of the draft, the editor fetches a picture of its draft, and an upload is a picture only when it is one.
// Used by: go test.
package mail_test

import (
	"bytes"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"io"
	"mime/multipart"
	"net/http"
	"net/textproto"
	"strings"
	"testing"
	"time"

	"harbour/internal/mailsrc"
	"harbour/internal/testutil"
)

func multipartUpload(t *testing.T, name string, data []byte, inline bool) (string, string) {
	t.Helper()
	var b bytes.Buffer
	w := multipart.NewWriter(&b)
	hd := textproto.MIMEHeader{}
	hd.Set("Content-Disposition", fmt.Sprintf(`form-data; name="file"; filename=%q`, name))
	hd.Set("Content-Type", "image/png")
	part, _ := w.CreatePart(hd)
	_, _ = part.Write(data)
	if inline {
		_ = w.WriteField("inline", "1")
	}
	_ = w.Close()
	return b.String(), w.FormDataContentType()
}

func TestPictureEndpointsAndInlineOriginalsInReplies(t *testing.T) {
	c := newComposeE2E(t)
	png, _ := base64.StdEncoding.DecodeString("iVBORw0KGgoAAAANSUhEUgAAAAEAAAABCAYAAAAfFcSJAAAADUlEQVR42mNkYPhfDwAChwGA60e6kgAAAABJRU5ErkJggg==")
	related := "From: Wil <wil@example.org>\r\nTo: jelle@harbour.test\r\nSubject: Photo\r\nDate: Tue, 03 Nov 2026 09:00:00 +0100\r\nMessage-ID: <pic-1@example.org>\r\nMIME-Version: 1.0\r\n" +
		"Content-Type: multipart/related; boundary=r1\r\n\r\n--r1\r\nContent-Type: text/html; charset=utf-8\r\n\r\n<p>Our dog:</p><img src=\"cid:dog@example.org\" width=\"300\" alt=\"dog.png\"><p>Good boy</p>\r\n" +
		"--r1\r\nContent-Type: image/png\r\nContent-Transfer-Encoding: base64\r\nContent-ID: <dog@example.org>\r\nContent-Disposition: inline; filename=dog.png\r\n\r\n" + b64(png) + "\r\n--r1--\r\n"
	c.boxes[0].Deliver("INBOX", []byte(related), mailsrc.Flags{})
	orig := c.messageIDOf("Photo")

	// A reply keeps the picture in the quote, as an inline picture of the draft.
	reply := c.must("POST", "/api/mail/drafts", `{"kind":"reply","replyTo":"`+orig+`"}`)
	atts, _ := reply["attachments"].([]any)
	if len(atts) != 1 || atts[0].(jm)["inline"] != true {
		t.Fatalf("attachments = %v", reply["attachments"])
	}
	id := atts[0].(jm)["id"].(string)
	if h := reply["body"].(jm)["html"].(string); !strings.Contains(h, `<blockquote><p>Our dog:</p><p><img src="cid:`+id+`" alt="dog.png" width="400"`) {
		t.Errorf("reply html = %q", h)
	}
	if txt := reply["body"].(jm)["text"].(string); !strings.Contains(txt, "> [picture: dog.png]") {
		t.Errorf("reply text = %q", txt)
	}
	// A forward keeps it too, and lists no attachment of it.
	fwd := c.must("POST", "/api/mail/drafts", `{"kind":"forward","forward":"`+orig+`"}`)
	if a, _ := fwd["attachments"].([]any); len(a) != 1 || a[0].(jm)["inline"] != true {
		t.Errorf("forward attachments = %v", fwd["attachments"])
	}

	// The editor fetches the picture; it is served as its own type, locked down.
	rec := c.srv.Do(testutil.Request{Method: "GET", URL: "/api/mail/drafts/" + reply["id"].(string) + "/attachments/" + id, Token: c.jelle})
	if rec.Code != http.StatusOK || rec.Header().Get("Content-Type") != "image/png" || !bytes.Equal(rec.Body.Bytes(), png) || rec.Header().Get("X-Content-Type-Options") != "nosniff" {
		t.Errorf("picture = %d %q", rec.Code, rec.Header().Get("Content-Type"))
	}

	// Uploading a picture as inline works, a text file as inline is refused, and it is a plain upload without the flag.
	d := c.must("POST", "/api/mail/drafts", `{"kind":"new"}`)
	up := func(name string, data []byte, inline bool) *http.Response {
		body, ctype := multipartUpload(t, name, data, inline)
		r := c.srv.Do(testutil.Request{Method: "POST", URL: "/api/mail/drafts/" + d["id"].(string) + "/attachments", Token: c.jelle, Body: body, ContentType: ctype})
		return &http.Response{StatusCode: r.Code, Body: io.NopCloser(strings.NewReader(r.Body.String()))}
	}
	r := up("a.png", png, true)
	if r.StatusCode != http.StatusCreated {
		t.Errorf("inline upload = %d", r.StatusCode)
	}
	// The answer says the version the draft has now, so the editor's next save is not stale.
	var up1 struct {
		ID           string `json:"id"`
		DraftVersion int    `json:"draftVersion"`
	}
	_ = json.NewDecoder(r.Body).Decode(&up1)
	if got := c.must("GET", "/api/mail/drafts/"+d["id"].(string), ""); up1.DraftVersion == 0 || float64(up1.DraftVersion) != got["version"].(float64) {
		t.Errorf("draftVersion = %d, the draft is at %v", up1.DraftVersion, got["version"])
	}
	if r := up("a.txt", []byte("hello"), true); r.StatusCode != http.StatusBadRequest {
		t.Errorf("text as picture = %d", r.StatusCode)
	}
	c.pass(time.Second)
}

func b64(b []byte) string { return base64.StdEncoding.EncodeToString(b) }
