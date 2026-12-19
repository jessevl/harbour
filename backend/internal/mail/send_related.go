// @file send_related.go
// @description A message with pictures in its text (compose.md, "Pictures in the text"): multipart/alternative of the plain text and a multipart/related of the HTML with its pictures as parts that carry a Content-ID, which the HTML names as cid:; with real attachments, multipart/mixed around it. A picture the HTML no longer names is left out, so a removed picture never travels.
// Used by: send.go (compose).
package mail

import (
	"bytes"
	"fmt"
	"io"
	"strings"

	"github.com/emersion/go-message"
	gomail "github.com/emersion/go-message/mail"

	"harbour/internal/itip"
)

// splitInline takes the pictures the HTML names out of the spec's attachments and returns them with the files that
// remain. The HTML is changed to name them by their Content-ID (an id on the domain of the sender).
func splitInline(sp *composeSpec) (inline, files []attachmentData) {
	domain := domainOf(sp.From[0].Address)
	for _, a := range sp.Attachments {
		if a.CID == "" {
			files = append(files, a)
			continue
		}
		ref := `cid:` + a.CID + `"`
		if !strings.Contains(sp.HTML, ref) {
			continue
		}
		sp.HTML = strings.ReplaceAll(sp.HTML, ref, `cid:`+a.CID+"@"+domain+`"`)
		a.CID += "@" + domain
		inline = append(inline, a)
	}
	return inline, files
}

func textPart(w *message.Writer, ctype, body string) error {
	var h message.Header
	h.Set("Content-Type", ctype)
	h.Set("Content-Transfer-Encoding", "quoted-printable")
	pw, err := w.CreatePart(h)
	if err != nil {
		return err
	}
	if _, err := io.WriteString(pw, body); err != nil {
		return err
	}
	return pw.Close()
}

func filePart(w *message.Writer, a attachmentData, disposition string) error {
	var ah gomail.AttachmentHeader
	ah.Set("Content-Type", a.Type)
	ah.Set("Content-Transfer-Encoding", "base64")
	ah.SetContentDisposition(disposition, map[string]string{"filename": a.Name})
	if a.CID != "" {
		ah.Set("Content-ID", "<"+a.CID+">")
	}
	pw, err := w.CreatePart(ah.Header)
	if err != nil {
		return err
	}
	if _, err := pw.Write(a.Data); err != nil {
		return err
	}
	return pw.Close()
}

// writeRelated writes the whole message when it has pictures in its text.
func writeRelated(buf *bytes.Buffer, h gomail.Header, sp composeSpec, inline, files []attachmentData) error {
	top := h.Header
	top.Set("Content-Type", "multipart/alternative")
	if len(files) > 0 {
		top.Set("Content-Type", "multipart/mixed")
	}
	root, err := message.CreateWriter(buf, top)
	if err != nil {
		return fmt.Errorf("start message: %w", err)
	}
	alt := root
	if len(files) > 0 {
		var ah message.Header
		ah.Set("Content-Type", "multipart/alternative")
		if alt, err = root.CreatePart(ah); err != nil {
			return fmt.Errorf("start body: %w", err)
		}
	}
	if err := textPart(alt, "text/plain; charset=utf-8", sp.Text); err != nil {
		return fmt.Errorf("write text: %w", err)
	}
	var rh message.Header
	rh.Set("Content-Type", `multipart/related; type="text/html"`)
	rel, err := alt.CreatePart(rh)
	if err != nil {
		return fmt.Errorf("start html: %w", err)
	}
	if err := textPart(rel, "text/html; charset=utf-8", sp.HTML); err != nil {
		return fmt.Errorf("write html: %w", err)
	}
	for _, a := range inline {
		if err := filePart(rel, a, "inline"); err != nil {
			return fmt.Errorf("write picture %s: %w", a.Name, err)
		}
	}
	if err := rel.Close(); err != nil {
		return fmt.Errorf("end html: %w", err)
	}
	if len(sp.Calendar) > 0 {
		if err := textPart(alt, itip.ContentType(sp.Method), string(sp.Calendar)); err != nil {
			return fmt.Errorf("write calendar: %w", err)
		}
	}
	if len(files) > 0 {
		if err := alt.Close(); err != nil {
			return fmt.Errorf("end body: %w", err)
		}
		for _, a := range files {
			if err := filePart(root, a, "attachment"); err != nil {
				return fmt.Errorf("attach %s: %w", a.Name, err)
			}
		}
	}
	if err := root.Close(); err != nil {
		return fmt.Errorf("end message: %w", err)
	}
	return nil
}
