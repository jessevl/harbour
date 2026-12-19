// @file compose_signature.go
// @description A rich signature: the compose set's HTML with one more thing, a small picture kept in the HTML itself as a base64 data URI (PNG, JPEG, GIF or WebP, up to 200 KB once decoded), so the signature is one value. ComposeSignature swaps each such picture for a cid: reference, reduces the HTML to the compose set (which keeps cid: pictures and nothing else), and swaps the pictures back; a picture that is too big, is not a picture by its bytes or cannot be decoded is an error. `SignatureWithCIDs` is how a draft takes the pictures out again (each becomes an inline attachment).
// Used by: mail (saving an account's signature, writing it under a new mail).
package sanitize

import (
	"encoding/base64"
	"fmt"
	"net/http"
	"regexp"
	"strconv"
	"strings"
)

// MaxSignaturePicture is the most one picture in a signature may be, decoded.
const MaxSignaturePicture = 200 * 1024

var signatureImgRe = regexp.MustCompile(`src=("|')(data:image/(?:png|jpeg|gif|webp);base64,([A-Za-z0-9+/=\s]+))("|')`)

// SignaturePicture is a picture of a signature, decoded.
type SignaturePicture struct {
	Type string
	Data []byte
}

// ComposeSignature reduces a signature's HTML to the compose set with its pictures (data URIs) kept.
func ComposeSignature(src string) (Rich, error) {
	pics := map[string]string{}
	var failed error
	n := 0
	swapped := signatureImgRe.ReplaceAllStringFunc(src, func(m string) string {
		parts := signatureImgRe.FindStringSubmatch(m)
		raw, err := base64.StdEncoding.DecodeString(strings.Join(strings.Fields(parts[3]), ""))
		if err != nil {
			failed = fmt.Errorf("the picture in the signature could not be read")
			return `src="x:"`
		}
		if len(raw) > MaxSignaturePicture {
			failed = fmt.Errorf("the picture in the signature is over %d KB", MaxSignaturePicture/1024)
			return `src="x:"`
		}
		typ := http.DetectContentType(raw)
		if !strings.HasPrefix(typ, "image/") || typ == "image/bmp" {
			failed = fmt.Errorf("the picture in the signature is not a picture")
			return `src="x:"`
		}
		n++
		id := "sigpic" + strconv.Itoa(n)
		pics[id] = "data:" + typ + ";base64," + base64.StdEncoding.EncodeToString(raw)
		return `src="cid:` + id + `"`
	})
	if failed != nil {
		return Rich{}, failed
	}
	rich := Compose(swapped)
	for id, uri := range pics {
		rich.HTML = strings.ReplaceAll(rich.HTML, `src="cid:`+id+`"`, `src="`+uri+`"`)
	}
	// A cid: reference that no picture of this signature backs names nothing.
	rich.HTML = regexp.MustCompile(`<p><img src="cid:[^"]*"[^>]*></p>`).ReplaceAllString(rich.HTML, "")
	return rich, nil
}

// SignatureWithCIDs takes the pictures out of a signature's HTML: each data URI becomes `cid:<id>` for the id that
// `name` gives it (in order), and the pictures are returned.
func SignatureWithCIDs(html string, name func(SignaturePicture) string) (string, bool) {
	changed := false
	out := signatureImgRe.ReplaceAllStringFunc(html, func(m string) string {
		parts := signatureImgRe.FindStringSubmatch(m)
		raw, err := base64.StdEncoding.DecodeString(strings.Join(strings.Fields(parts[3]), ""))
		if err != nil {
			return `src="x:"`
		}
		changed = true
		return `src="cid:` + name(SignaturePicture{Type: http.DetectContentType(raw), Data: raw}) + `"`
	})
	return out, changed
}
