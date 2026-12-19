// @file import.go
// @description Import and export of cards: vCard 2.1 (Android's export, converted to 3.0), 3.0, 4.0 and CSV (Google Contacts, Outlook, a plain header row); up to 200 cards at once, more as a job with progress.
// Used by: routes.go (POST /api/contacts/import), the contacts-import job.
//
// Cards of 3.0 and 4.0 are stored as given, with a UID added when missing. A 2.1 card is converted first: quoted-printable
// decoded, CHARSET dropped, bare types turned into TYPE=. Duplicates are checked by key as each card arrives.
package contacts

import (
	"bytes"
	"context"
	"encoding/csv"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"time"
	"unicode/utf8"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"

	"harbour/internal/calstore"
	"harbour/internal/calstore/vcard"
	"harbour/internal/contentline"
	"harbour/internal/jobs"
	"harbour/internal/realtime"
	"harbour/internal/visibility"
)

// MaxImportBytes is the largest import file (413 beyond).
const MaxImportBytes = 20 << 20

// ImmediateImport is how many cards an import handles in the request; more is a job.
const ImmediateImport = 200

// ImportFailure is a card that could not be imported.
type ImportFailure struct {
	Index   int    `json:"index"`
	Message string `json:"message"`
}

// ImportResult is the outcome of an import.
type ImportResult struct {
	Added   int             `json:"added"`
	Merged  int             `json:"merged"`
	Skipped int             `json:"skipped"`
	Failed  []ImportFailure `json:"failed"`
}

// ImportOptions say where the cards go and what to do with duplicates.
type ImportOptions struct {
	Book, Folder, OnDuplicate, User string
}

// SplitFile turns an uploaded file into vCard 3.0/4.0 texts, whatever the format (vCard of any version, or CSV).
func SplitFile(name string, data []byte) ([]string, error) {
	data = bytes.TrimPrefix(data, []byte("\xef\xbb\xbf"))
	if !utf8.Valid(data) {
		return nil, fmt.Errorf("the file is not UTF-8 text")
	}
	text := string(data)
	if strings.Contains(strings.ToUpper(text), "BEGIN:VCARD") {
		return convertVCards(text), nil
	}
	if strings.HasSuffix(strings.ToLower(name), ".csv") || strings.Contains(strings.SplitN(text, "\n", 2)[0], ",") {
		return csvCards(text)
	}
	return nil, fmt.Errorf("the file is neither vCard nor CSV")
}

var reCard = regexp.MustCompile(`(?is)BEGIN:VCARD\r?\n.*?END:VCARD`)

// convertVCards splits a file into cards and converts the 2.1 ones.
func convertVCards(text string) []string {
	var out []string
	for _, c := range reCard.FindAllString(text, -1) {
		out = append(out, convert21(c))
	}
	return out
}

var (
	reVersion = regexp.MustCompile(`(?im)^VERSION:\s*(\d\.\d)`)
	bareTypes = map[string]bool{"CELL": true, "HOME": true, "WORK": true, "VOICE": true, "FAX": true, "PREF": true, "INTERNET": true, "MSG": true, "CAR": true, "PAGER": true, "OTHER": true, "MAIN": true}
	imgTypes  = map[string]bool{"JPEG": true, "PNG": true, "GIF": true}
)

// convert21 turns a vCard 2.1 text into 3.0; other versions pass through unchanged.
func convert21(card string) string {
	card = strings.ReplaceAll(card, "\r\n", "\n")
	m := reVersion.FindStringSubmatch(card)
	if m == nil || m[1] != "2.1" {
		return card
	}
	lines := strings.Split(card, "\n")
	var joined []string
	for i := 0; i < len(lines); i++ {
		l := lines[i]
		for strings.HasSuffix(l, "=") && strings.Contains(strings.ToUpper(l), "QUOTED-PRINTABLE") && i+1 < len(lines) {
			i++
			l = l[:len(l)-1] + lines[i]
		}
		joined = append(joined, l)
	}
	var out []string
	hasFN := false
	var nValue string
	for _, l := range joined {
		if strings.TrimSpace(l) == "" {
			continue
		}
		head, value, ok := strings.Cut(l, ":")
		if !ok {
			out = append(out, l)
			continue
		}
		parts := strings.Split(head, ";")
		name := strings.ToUpper(parts[0])
		if name == "VERSION" {
			out = append(out, "VERSION:3.0")
			continue
		}
		var types []string
		var params []string
		qp := false
		for _, p := range parts[1:] {
			k, v, hasEq := strings.Cut(p, "=")
			ku := strings.ToUpper(k)
			switch {
			case !hasEq && bareTypes[ku]:
				types = append(types, ku)
			case !hasEq && imgTypes[ku]:
				types = append(types, ku)
			case ku == "TYPE":
				types = append(types, strings.ToUpper(v))
			case ku == "CHARSET":
			case ku == "ENCODING" && strings.EqualFold(v, "QUOTED-PRINTABLE"):
				qp = true
			case ku == "ENCODING" && (strings.EqualFold(v, "BASE64") || strings.EqualFold(v, "b")):
				params = append(params, "ENCODING=b")
			case !hasEq && strings.EqualFold(k, "BASE64"):
				params = append(params, "ENCODING=b")
			default:
				params = append(params, p)
			}
		}
		if qp {
			value = escapeText(decodeQP(value))
		}
		if len(types) > 0 {
			params = append(params, "TYPE="+strings.Join(types, ","))
		}
		switch name {
		case "FN":
			hasFN = true
		case "N":
			nValue = value
		}
		h := name
		if len(params) > 0 {
			h += ";" + strings.Join(params, ";")
		}
		out = append(out, h+":"+value)
	}
	if !hasFN {
		given, family := "", ""
		if parts := strings.Split(nValue, ";"); len(parts) >= 2 {
			family, given = parts[0], parts[1]
		}
		fn := strings.TrimSpace(given + " " + family)
		if fn == "" {
			fn = "Unnamed"
		}
		if n := len(out); n > 0 && strings.EqualFold(out[n-1], "END:VCARD") {
			out = append(out[:n-1], "FN:"+fn, out[n-1])
		}
	}
	return strings.Join(out, "\r\n") + "\r\n"
}

func decodeQP(s string) string {
	var b []byte
	for i := 0; i < len(s); i++ {
		if s[i] == '=' && i+2 < len(s)+0 && isHex(s[i+1]) && isHex(s[i+2]) {
			b = append(b, hexVal(s[i+1])<<4|hexVal(s[i+2]))
			i += 2
			continue
		}
		b = append(b, s[i])
	}
	return string(b)
}

func isHex(c byte) bool {
	return c >= '0' && c <= '9' || c >= 'A' && c <= 'F' || c >= 'a' && c <= 'f'
}

func hexVal(c byte) byte {
	switch {
	case c >= 'a':
		return c - 'a' + 10
	case c >= 'A':
		return c - 'A' + 10
	}
	return c - '0'
}

// escapeText escapes a decoded value for a vCard text value, keeping the structure separators of N and ADR intact.
func escapeText(s string) string {
	s = strings.ReplaceAll(s, "\r\n", "\n")
	return strings.ReplaceAll(s, "\n", "\\n")
}

// ---- CSV ------------------------------------------------------------------------------------------------------------------

func csvCards(text string) ([]string, error) {
	r := csv.NewReader(strings.NewReader(text))
	r.FieldsPerRecord = -1
	r.LazyQuotes = true
	rows, err := r.ReadAll()
	if err != nil {
		return nil, fmt.Errorf("the CSV is not readable: %v", err)
	}
	if len(rows) < 2 {
		return nil, nil
	}
	head := rows[0]
	kinds := make([]string, len(head))
	for i, h := range head {
		kinds[i] = classify(strings.ToLower(strings.TrimSpace(h)))
	}
	var out []string
	for _, row := range rows[1:] {
		var fn, given, family, bday string
		var phones, emails, notes []string
		var street, city, post string
		var addr []string
		for i, cell := range row {
			cell = strings.TrimSpace(cell)
			if cell == "" || i >= len(kinds) {
				continue
			}
			switch kinds[i] {
			case "name":
				fn = cell
			case "given":
				given = cell
			case "family":
				family = cell
			case "email":
				emails = append(emails, cell)
			case "phone":
				phones = append(phones, cell)
			case "address":
				addr = append(addr, cell)
			case "street":
				street = cell
			case "city":
				city = cell
			case "post":
				post = cell
			case "birthday":
				bday = cell
			case "notes":
				notes = append(notes, cell)
			default:
				notes = append(notes, head[i]+": "+cell)
			}
		}
		if fn == "" {
			fn = strings.TrimSpace(given + " " + family)
		}
		if fn == "" && len(emails) > 0 {
			fn = emails[0]
		}
		if fn == "" {
			continue
		}
		var b strings.Builder
		b.WriteString("BEGIN:VCARD\r\nVERSION:3.0\r\nFN:" + contentline.Escape(fn) + "\r\n")
		b.WriteString("N:" + contentline.Escape(family) + ";" + contentline.Escape(given) + ";;;\r\n")
		for _, p := range phones {
			b.WriteString("TEL:" + p + "\r\n")
		}
		for _, e := range emails {
			b.WriteString("EMAIL:" + e + "\r\n")
		}
		if street != "" || city != "" || post != "" {
			b.WriteString("ADR:;;" + contentline.Escape(street) + ";" + contentline.Escape(city) + ";;" + contentline.Escape(post) + ";\r\n")
		}
		for _, a := range addr {
			b.WriteString("ADR:;;" + contentline.Escape(a) + ";;;;\r\n")
		}
		if d := normBirthday(bday); d != "" {
			b.WriteString("BDAY:" + d + "\r\n")
		}
		if len(notes) > 0 {
			b.WriteString("NOTE:" + contentline.Escape(strings.Join(notes, "\n")) + "\r\n")
		}
		b.WriteString("END:VCARD\r\n")
		out = append(out, b.String())
	}
	return out, nil
}

func classify(h string) string {
	switch {
	case h == "name" || h == "display name" || h == "full name":
		return "name"
	case h == "given name" || h == "first name":
		return "given"
	case h == "family name" || h == "last name":
		return "family"
	case strings.Contains(h, "e-mail") || strings.Contains(h, "email"):
		if strings.Contains(h, "type") || strings.Contains(h, "label") || strings.Contains(h, "display") {
			return "skip"
		}
		return "email"
	case strings.Contains(h, "phone") || h == "mobile" || h == "mobile phone":
		if strings.Contains(h, "type") || strings.Contains(h, "label") {
			return "skip"
		}
		return "phone"
	case h == "address" || strings.Contains(h, "formatted"):
		return "address"
	case strings.HasSuffix(h, "street"):
		return "street"
	case strings.HasSuffix(h, "city"):
		return "city"
	case strings.HasSuffix(h, "postal code"):
		return "post"
	case h == "birthday":
		return "birthday"
	case h == "notes" || h == "note":
		return "notes"
	}
	return "other"
}

var reISODay = regexp.MustCompile(`^(\d{4})-(\d{2})-(\d{2})`)

func normBirthday(s string) string {
	if m := reISODay.FindStringSubmatch(s); m != nil {
		return m[1] + "-" + m[2] + "-" + m[3]
	}
	return ""
}

// ---- running an import ----------------------------------------------------------------------------------------------------

// RunImport imports the card texts into a book. progress is called after each card.
func (s *Service) RunImport(ctx context.Context, cards []string, o ImportOptions, progress func(done, total int)) (ImportResult, error) {
	res := ImportResult{Failed: []ImportFailure{}}
	region := s.region()
	for i, text := range cards {
		if err := ctx.Err(); err != nil {
			return res, err
		}
		s.importOne(ctx, i, text, o, region, &res)
		if progress != nil {
			progress(i+1, len(cards))
		}
	}
	return res, nil
}

func (s *Service) importOne(ctx context.Context, i int, text string, o ImportOptions, region string, res *ImportResult) {
	fail := func(msg string) { res.Failed = append(res.Failed, ImportFailure{Index: i, Message: msg}) }
	root, err := contentline.Parse(contentline.Normalize([]byte(text)))
	if err != nil {
		fail(err.Error())
		return
	}
	if root.Get("UID") == nil || strings.TrimSpace(root.Get("UID").Value) == "" {
		uid := vcard.NewUUID()
		if v := root.Get("VERSION"); v != nil && strings.TrimSpace(v.Value) == "4.0" {
			root.Set(contentline.NewLine("UID", "urn:uuid:"+uid))
		} else {
			root.Set(contentline.NewLine("UID", uid))
		}
	}
	if err := vcard.Validate(root); err != nil {
		fail(err.Error())
		return
	}
	ix, err := vcard.ReadIndex(root, region)
	if err != nil {
		fail(err.Error())
		return
	}
	if o.OnDuplicate != "add" {
		if hit := s.duplicateIn(ctx, o.Book, ix.Keys); hit != nil {
			if o.OnDuplicate == "merge" {
				if _, err := s.store.Edit(ctx, hit.ID, "", func(existing *contentline.Component) error {
					Merge(existing, root)
					return nil
				}, calstore.PutOptions{Via: "job", Actor: o.User}); err != nil {
					fail(err.Error())
					return
				}
				res.Merged++
				return
			}
			res.Skipped++
			return
		}
	}
	uid := strings.TrimPrefix(vcard.UID(root), "urn:uuid:")
	href := sanitizeHref(uid) + ".vcf"
	opts := calstore.PutOptions{Via: "api", Actor: o.User}
	if o.Folder != "" {
		f := o.Folder
		opts.Folder = &f
	}
	if _, err := s.store.Put(ctx, o.Book, href, root.Bytes(), opts); err != nil {
		fail(err.Error())
		return
	}
	res.Added++
}

func sanitizeHref(s string) string {
	return strings.Map(func(r rune) rune {
		if r == '/' || r == ':' || r == ' ' || r == '\r' || r == '\n' {
			return '-'
		}
		return r
	}, s)
}

// duplicateIn finds a live card of the book that shares a key.
func (s *Service) duplicateIn(ctx context.Context, bookID string, keys []calstore.ContactKey) *calstore.Object {
	for _, k := range keys {
		hits, err := s.store.ByKey(ctx, k.Value)
		if err != nil {
			continue
		}
		for _, h := range hits {
			if h.Collection == bookID {
				if o, err := s.store.ObjectByID(ctx, h.Object); err == nil {
					return o
				}
			}
		}
	}
	return nil
}

// ---- the job --------------------------------------------------------------------------------------------------------------

// importPayload is the payload of a contacts-import job. The file waits on disk: a payload holds 100 kB, a file 20 MiB.
type importPayload struct {
	Path        string          `json:"path"`
	Book        string          `json:"book"`
	Folder      string          `json:"folder"`
	OnDuplicate string          `json:"onDuplicate"`
	Name        string          `json:"name"`
	Total       int             `json:"total"`
	Result      *ImportResult   `json:"result,omitempty"`
	Raw         json.RawMessage `json:"-"`
}

// StartImport spools the file and queues the job; the job id is the one the client follows at /api/jobs/{id}.
func (s *Service) StartImport(ctx context.Context, v visibility.Viewer, name string, data []byte, o ImportOptions, total int) (string, error) {
	m := jobs.Get(s.app)
	if m == nil {
		return "", fmt.Errorf("the job queue is not running")
	}
	dir := filepath.Join(s.app.DataDir(), "imports")
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return "", err
	}
	f, err := os.CreateTemp(dir, "import-*")
	if err != nil {
		return "", err
	}
	if _, err := f.Write(data); err != nil {
		f.Close()
		return "", err
	}
	f.Close()
	payload, _ := json.Marshal(importPayload{Path: f.Name(), Book: o.Book, Folder: o.Folder, OnDuplicate: o.OnDuplicate, Name: name, Total: total})
	id := core.GenerateDefaultRandomId()
	if _, err := m.EnqueueSpec(ctx, jobs.Spec{ID: id, Type: "contacts-import", Target: id, Owner: v.User, Payload: string(payload)}); err != nil {
		return "", err
	}
	return id, nil
}

// RegisterJobs registers the contacts-import job.
func RegisterJobs(m *jobs.Manager, s *Service) {
	m.Register("contacts-import", func(ctx context.Context, j jobs.Job) error {
		var p importPayload
		if err := json.Unmarshal([]byte(j.Payload), &p); err != nil {
			return fmt.Errorf("read import payload: %w", err)
		}
		data, err := os.ReadFile(p.Path)
		if err != nil {
			return fmt.Errorf("read import file: %w", err)
		}
		cards, err := SplitFile(p.Name, data)
		if err != nil {
			return err
		}
		notify := func(state string, done, total int, res *ImportResult) {
			realtime.Publish(s.app, "jobs/"+j.ID, func(viewer *core.Record) (any, bool) {
				if viewer.Id != j.Owner {
					return nil, false
				}
				out := map[string]any{"state": state, "done": done, "total": total}
				if res != nil {
					out["result"] = res
				}
				return out, true
			})
		}
		res, err := s.RunImport(ctx, cards, ImportOptions{Book: p.Book, Folder: p.Folder, OnDuplicate: p.OnDuplicate, User: j.Owner}, func(done, total int) {
			m.SetProgress(j.ID, done, total)
			if done%10 == 0 || done == total {
				notify("running", done, total, nil)
			}
		})
		if err != nil {
			return err
		}
		p.Result, p.Total = &res, len(cards)
		out, _ := json.Marshal(p)
		_, err = s.app.DB().NewQuery("UPDATE jobs SET payload = {:p} WHERE id = {:id}").Bind(dbx.Params{"p": string(out), "id": j.ID}).Execute()
		notify("done", len(cards), len(cards), &res)
		_ = os.Remove(p.Path)
		return err
	}, jobs.Options{Timeout: 30 * time.Minute})
}
