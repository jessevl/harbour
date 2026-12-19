// @file draft_signature.go
// @description The signature block of a draft: `--` on its own line and the account's signature after it, written into a new draft and swapped for the other account's block when the From account changes, but only while the block is untouched (the saved body still holds it exactly). A block the person edited, moved or deleted is left alone, and an account with no signature has no block to swap. A signature is rich text (`signatureHtml`, the compose set's HTML with its picture as a data URI); one saved before that, plain text only, reads as paragraphs of its text. A picture of the signature becomes an inline picture of the draft it is written into, so each draft holds its own copy, and the swap finds the old block whatever ids those pictures got.
// Used by: draft_new.go (a new draft), drafts.go (SaveDraft), accounts.go (what an account shows).
package mail

import (
	"regexp"
	"strings"

	"ganigeorgiev.com/pocketbase/pocketbase/core"

	"harbour/internal/sanitize"
)

// emptyLine is the blank paragraph the compose set uses for a gap: the cursor's line, in front of the signature block
// (a new draft has this one and no other above the `--`).
const emptyLine = "<p><br></p>"

// signatureHTML is the HTML of an account's signature as stored (pictures as data URIs), "" when it has none: the
// rich one, else the plain text read into paragraphs (a signature saved before it could be rich).
func signatureHTML(rec *core.Record) string {
	if h := strings.TrimSpace(rec.GetString("signatureHtml")); h != "" {
		return h
	}
	if t := strings.TrimSpace(rec.GetString("signature")); t != "" {
		return sanitize.ComposeText(t).HTML
	}
	return ""
}

// signatureBlock is the HTML of the block for a signature's HTML, "" when there is none. Its pictures are still data
// URIs; `place` (when not nil) turns each into an inline picture of the draft and names it by id.
func signatureBlock(html string, place func(sanitize.SignaturePicture) string) string {
	html = strings.TrimSpace(html)
	if html == "" {
		return ""
	}
	if place != nil {
		html, _ = sanitize.SignatureWithCIDs(html, place)
	}
	return "<p>--</p>" + html
}

// placePicture returns what makes a signature's picture an inline attachment of the draft.
func (s *Service) placePicture(d *Draft) func(sanitize.SignaturePicture) string {
	return func(p sanitize.SignaturePicture) string {
		ref, err := s.writeAttachment(d.ID, "signature", p.Type, p.Data)
		if err != nil {
			return "x"
		}
		ref.Inline = true
		d.Attachments = append(d.Attachments, ref)
		return ref.ID
	}
}

var picIDRe = `[A-Za-z0-9._@~+=-]+`

// blockPattern matches the block of a signature's HTML as a draft holds it: a picture, whatever id it was given. The
// blank line in front of it is the first submatch, empty once the person has written on the cursor's line.
func blockPattern(html string) *regexp.Regexp {
	block, _ := sanitize.SignatureWithCIDs(strings.TrimSpace(html), func(sanitize.SignaturePicture) string { return "@@PIC@@" })
	q := regexp.QuoteMeta("<p>--</p>" + block)
	return regexp.MustCompile("((?:" + regexp.QuoteMeta(emptyLine) + ")?)" + strings.ReplaceAll(q, "@@PIC@@", picIDRe))
}

// swapSignature replaces the block of the signature `from` in the body with the block of `to` (both signature HTML).
// It returns the body and true when the block was found untouched; otherwise the body as it was.
func (s *Service) swapSignature(d *Draft, b DraftBody, from, to string) (DraftBody, bool) {
	if strings.TrimSpace(from) == strings.TrimSpace(to) {
		return b, false
	}
	if strings.TrimSpace(from) == "" {
		return s.addSignature(d, b, to)
	}
	loc := blockPattern(from).FindStringSubmatchIndex(b.HTML)
	if loc == nil {
		return b, false
	}
	// The block goes with the blank line it had (none when the person wrote on the cursor's line).
	next := signatureBlock(to, s.placePicture(d))
	if next != "" {
		next = b.HTML[loc[2]:loc[3]] + next
	}
	html := b.HTML[:loc[0]] + next + b.HTML[loc[1]:]
	rich := sanitize.Compose(html)
	return DraftBody{Text: rich.Text, HTML: rich.HTML}, true
}

// addSignature puts the block of `to` into a body that had none (the account it came from has no signature): at the
// end of a new mail, above the quoted original of a reply or the forwarded message of a forward. A body that already
// carries a `--` line of its own is left alone.
func (s *Service) addSignature(d *Draft, b DraftBody, to string) (DraftBody, bool) {
	if strings.TrimSpace(to) == "" || strings.Contains(b.HTML, "<p>--</p>") {
		return b, false
	}
	block := signatureBlock(to, s.placePicture(d))
	if block == "" {
		return b, false
	}
	at := len(b.HTML)
	if bq := strings.Index(b.HTML, "<blockquote>"); bq >= 0 {
		if lead := strings.LastIndex(b.HTML[:bq], "<p><br></p><p>"); lead >= 0 {
			at = lead
		}
	} else if fw := strings.Index(b.HTML, "<p>---------- Forwarded message"); fw >= 0 {
		// Above the forwarded block, with one blank line between them (the one before the block, when it has one, is taken).
		at = fw
		before := strings.TrimSuffix(b.HTML[:fw], emptyLine)
		rich := sanitize.Compose(before + emptyLine + block + emptyLine + b.HTML[fw:])
		return DraftBody{Text: rich.Text, HTML: rich.HTML}, true
	}
	// Under the cursor's line: the one blank line there is, not a second.
	head := b.HTML[:at]
	if !strings.HasSuffix(head, emptyLine) {
		head += emptyLine
	}
	rich := sanitize.Compose(head + block + b.HTML[at:])
	return DraftBody{Text: rich.Text, HTML: rich.HTML}, true
}
