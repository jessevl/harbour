// @file compose_pictures_test.go
// @description Pictures in the text of a mail (compose.md, "Pictures in the text"): a picture added to a draft is read back for the editor, a sent message carries it as a multipart/related part named by cid: from the HTML (and the plain text says "[picture: name]"), a picture the text no longer names is not sent, and only a picture can be inline.
// Used by: go test.
package mail

import (
	"bytes"
	"fmt"
	"image"
	"image/png"
	"io"
	"strings"
	"testing"

	"github.com/emersion/go-message"
)

func tinyPNG(t *testing.T) []byte {
	t.Helper()
	var b bytes.Buffer
	if err := png.Encode(&b, image.NewRGBA(image.Rect(0, 0, 4, 3))); err != nil {
		t.Fatal(err)
	}
	return b.Bytes()
}

// walkParts lists the content types of a message's tree, depth first, with the Content-ID of each leaf.
func walkParts(t *testing.T, raw []byte) (types []string, cids map[string]string, texts map[string]string) {
	t.Helper()
	cids, texts = map[string]string{}, map[string]string{}
	var walk func(e *message.Entity)
	walk = func(e *message.Entity) {
		mt, _, _ := e.Header.ContentType()
		types = append(types, mt)
		if mr := e.MultipartReader(); mr != nil {
			for {
				p, err := mr.NextPart()
				if err == io.EOF {
					return
				}
				if err != nil {
					t.Fatal(err)
				}
				walk(p)
			}
		}
		b, _ := io.ReadAll(e.Body)
		if id := e.Header.Get("Content-Id"); id != "" {
			cids[strings.Trim(id, "<>")] = mt
		} else {
			texts[mt] = string(b)
		}
	}
	e, err := message.Read(bytes.NewReader(raw))
	if err != nil {
		t.Fatal(err)
	}
	walk(e)
	return types, cids, texts
}

func TestSentMessageCarriesPicturesAsRelatedParts(t *testing.T) {
	h := newHarness(t, Config{})
	p := h.person(h.jelle)
	d := h.draftWith("With pictures", "x", wil)
	pic, err := h.svc.AddAttachment(p, d.ID, "plan.png", "application/octet-stream", tinyPNG(t), true)
	if err != nil || !pic.Inline || pic.Type != "image/png" {
		t.Fatalf("%+v %v", pic, err)
	}
	gone, err := h.svc.AddAttachment(p, d.ID, "removed.png", "", tinyPNG(t), true)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := h.svc.AddAttachment(p, d.ID, "notes.txt", "text/plain", []byte("hello"), true); err == nil {
		t.Error("a text file was written into the body as a picture")
	}
	html := fmt.Sprintf(`<p>Look:</p><p><img src="cid:%s" alt="plan.png" width="400" style="max-width:100%%;height:auto"></p><p>Bye</p>`, pic.ID)
	d, err = h.svc.SaveDraft(p, d.ID, DraftInput{To: d.To, Subject: d.Subject, Body: DraftBody{HTML: html}, Version: mustDraft(t, h, d.ID).Version})
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(d.Body.HTML, `cid:`+pic.ID) || !strings.Contains(d.Body.Text, "[picture: plan.png]") {
		t.Fatalf("saved body: %+v", d.Body)
	}
	built, err := h.svc.buildMessage(d, h.acc, true)
	if err != nil {
		t.Fatal(err)
	}
	types, cids, texts := walkParts(t, built.Raw)
	if strings.Join(types, " ") != "multipart/alternative text/plain multipart/related text/html image/png" {
		t.Errorf("tree = %v", types)
	}
	if len(cids) != 1 {
		t.Fatalf("cids = %v (the removed picture %s must not travel)", cids, gone.ID)
	}
	for cid := range cids {
		if !strings.HasPrefix(cid, pic.ID+"@") || !strings.Contains(texts["text/html"], `src="cid:`+cid+`"`) {
			t.Errorf("cid %q not named by the html %q", cid, texts["text/html"])
		}
	}
	if !strings.Contains(string(built.Raw), "Content-Disposition: inline;") || strings.Contains(string(built.Raw), "Content-Disposition: attachment") {
		t.Errorf("a picture in the text is an inline part, not an attachment")
	}
	if !strings.Contains(texts["text/plain"], "[picture: plan.png]") {
		t.Errorf("text = %q", texts["text/plain"])
	}

	// With a real attachment too: multipart/mixed around the alternative.
	if _, err := h.svc.AddAttachment(p, d.ID, "map.pdf", "application/pdf", []byte("pdf"), false); err != nil {
		t.Fatal(err)
	}
	built, err = h.svc.buildMessage(mustDraft(t, h, d.ID), h.acc, true)
	if err != nil {
		t.Fatal(err)
	}
	types, _, _ = walkParts(t, built.Raw)
	if strings.Join(types, " ") != "multipart/mixed multipart/alternative text/plain multipart/related text/html image/png application/pdf" {
		t.Errorf("tree with a file = %v", types)
	}

	// The editor gets its picture back; a file that is not one is never served as a page.
	ref, data, err := h.svc.ReadDraftAttachment(p, d.ID, pic.ID)
	if err != nil || !ref.Inline || !bytes.Equal(data, tinyPNG(t)) {
		t.Errorf("read back: %+v %v", ref, err)
	}
}

func TestPictureTakenOutOfTheTextLeavesTheDraft(t *testing.T) {
	h := newHarness(t, Config{})
	p := h.person(h.jelle)
	d := h.draftWith("pic", "x")
	ref, err := h.svc.AddAttachment(p, d.ID, "plan.png", "image/png", tinyPNG(t), true)
	if err != nil {
		t.Fatal(err)
	}
	save := func(html string) Draft {
		t.Helper()
		d, err = h.svc.SaveDraft(p, d.ID, DraftInput{Account: h.acc.Id, To: d.To, Subject: d.Subject, Body: DraftBody{HTML: html}, Version: d.Version})
		if err != nil {
			t.Fatal(err)
		}
		return d
	}
	// Uploaded but not yet in the saved text: a save without it keeps it.
	d, _ = h.svc.GetDraft(p, d.ID)
	if got := save("<p>Hello</p>"); len(got.Attachments) != 1 {
		t.Fatalf("a picture not yet in the text was dropped: %v", got.Attachments)
	}
	// In the text, then out of it: gone from the draft and from the disk.
	if got := save(`<p><img src="cid:` + ref.ID + `"></p><p>Hello</p>`); len(got.Attachments) != 1 {
		t.Fatalf("a picture in the text left: %v", got.Attachments)
	}
	got := save("<p>Hello</p>")
	if len(got.Attachments) != 0 {
		t.Fatalf("the picture stayed on the draft: %v", got.Attachments)
	}
	if _, _, err := h.svc.ReadDraftAttachment(p, d.ID, ref.ID); err == nil {
		t.Error("the picture can still be read")
	}
}
