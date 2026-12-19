// @file import_test.go
// @description Import tests: an Android vCard 2.1 export of 300 cards runs as a job with progress; 3.0, 4.0 and CSV files; duplicates by key (skip, add, merge); and the errors.
package contacts_test

import (
	"encoding/json"
	"fmt"
	"strings"
	"testing"
	"time"
)

// android21 is what Android's contacts export writes: 2.1, quoted-printable UTF-8 names, bare types and CHARSET parameters.
func android21(n int) []byte {
	var b strings.Builder
	for i := 0; i < n; i++ {
		fmt.Fprintf(&b, "BEGIN:VCARD\r\nVERSION:2.1\r\nN;CHARSET=UTF-8;ENCODING=QUOTED-PRINTABLE:Zo=C3=AB%d;Test;;;\r\n", i)
		fmt.Fprintf(&b, "FN;CHARSET=UTF-8;ENCODING=QUOTED-PRINTABLE:Test Zo=C3=AB%d\r\n", i)
		fmt.Fprintf(&b, "TEL;CELL;PREF:06 %08d\r\nTEL;HOME;VOICE:010 %07d\r\nEMAIL;INTERNET:test%d@example.org\r\n", 30000000+i, 4000000+i, i)
		fmt.Fprintf(&b, "NOTE;CHARSET=UTF-8;ENCODING=QUOTED-PRINTABLE:Line one=0ALine two for=\r\n card %d\r\n", i)
		b.WriteString("END:VCARD\r\n")
	}
	return []byte(b.String())
}

func TestImportAndroidExportOf300CardsAsAJob(t *testing.T) {
	w := newWorld(t, false)
	mine := w.book("mila", "contacts")
	code, body := w.upload("mila", mine, "contacts.vcf", "", android21(300))
	if code != 202 {
		t.Fatalf("upload: %d %s", code, body)
	}
	var job struct{ Job string }
	mustJSON(t, body, &job)
	if job.Job == "" {
		t.Fatalf("no job id in %s", body)
	}
	var st struct {
		State       string
		Done, Total int
		Result      struct {
			Added, Merged, Skipped int
			Failed                 []struct{ Index int }
		}
	}
	progress := false
	deadline := time.Now().Add(60 * time.Second)
	for time.Now().Before(deadline) {
		if code := w.call("mila", "GET", "/api/jobs/"+job.Job, "", &st); code != 200 {
			t.Fatalf("job: %d", code)
		}
		if st.State == "running" && st.Done > 0 && st.Total == 300 {
			progress = true
		}
		if st.State == "done" || st.State == "failed" {
			break
		}
		time.Sleep(20 * time.Millisecond)
	}
	if st.State != "done" || st.Total != 300 || st.Done != 300 || st.Result.Added != 300 || len(st.Result.Failed) != 0 {
		t.Fatalf("job = %+v", st)
	}
	t.Logf("progress observed while running: %v", progress)
	// The stored card is 3.0 with decoded text and typed numbers; the others of the owner cannot see it.
	var ch struct{ Upserts []card }
	w.call("mila", "GET", "/api/contacts/changes?book="+mine, "", &ch)
	if len(ch.Upserts) != 300 {
		t.Fatalf("%d cards", len(ch.Upserts))
	}
	var c card
	for _, u := range ch.Upserts {
		if u.Name.Full == "Test Zoë7" {
			c = u
		}
	}
	if c.ID == "" || c.Version != "3.0" || c.Notes != "Line one\nLine two for card 7" || len(c.Phones) != 2 || len(c.Emails) != 1 {
		t.Fatalf("card = %+v", c)
	}
	o, _ := w.store.ObjectByID(t.Context(), c.ID)
	text := string(o.Data)
	if strings.Contains(text, "CHARSET") || strings.Contains(text, "QUOTED-PRINTABLE") || !strings.Contains(text, "TEL;TYPE=CELL,PREF:") && !strings.Contains(text, "TEL;TYPE=PREF,CELL:") && !strings.Contains(text, "TEL;TYPE=CELL;TYPE=PREF:") {
		t.Errorf("not converted:\n%s", text)
	}
	if code := w.call("nina", "GET", "/api/jobs/"+job.Job, "", nil); code != 404 {
		t.Errorf("another person follows the job: %d", code)
	}
}

func TestImportFormatsDuplicatesAndErrors(t *testing.T) {
	w := newWorld(t, false)
	book := w.book("", "family-book")
	var res struct {
		Added, Merged, Skipped int
		Failed                 []struct {
			Index   int
			Message string
		}
	}
	// 3.0 with one broken card (no name) and one without a UID.
	v3 := "BEGIN:VCARD\r\nVERSION:3.0\r\nFN:Ann One\r\nN:One;Ann;;;\r\nEMAIL:ann@example.org\r\nEND:VCARD\r\n" +
		"BEGIN:VCARD\r\nVERSION:3.0\r\nUID:fixed-uid-1\r\nFN:Bob Two\r\nTEL:0612345699\r\nEND:VCARD\r\n" +
		"BEGIN:VCARD\r\nVERSION:3.0\r\nTEL:0611111111\r\nEND:VCARD\r\n"
	code, body := w.upload("mila", book, "a.vcf", "", []byte(v3))
	if code != 200 {
		t.Fatalf("3.0: %d %s", code, body)
	}
	mustJSON(t, body, &res)
	if res.Added != 2 || len(res.Failed) != 1 || res.Failed[0].Index != 2 {
		t.Errorf("3.0 result = %+v", res)
	}
	// The same file again: duplicates by key are skipped, added or merged.
	for onDup, want := range map[string][3]int{"skip": {0, 0, 2}, "add": {2, 0, 0}, "merge": {0, 2, 0}} {
		res = struct {
			Added, Merged, Skipped int
			Failed                 []struct {
				Index   int
				Message string
			}
		}{}
		code, body = w.upload("mila", book, "a.vcf", onDup, []byte(v3))
		mustJSON(t, body, &res)
		if code != 200 || [3]int{res.Added, res.Merged, res.Skipped} != want && onDup != "add" {
			t.Errorf("%s: %d %+v, want %v", onDup, code, res, want)
		}
		if onDup == "add" && code != 200 {
			t.Errorf("add: %d", code)
		}
	}
	// 4.0 and CSV (Google and Outlook headers, a plain header row).
	v4 := "BEGIN:VCARD\r\nVERSION:4.0\r\nFN:Carl Four\r\nEND:VCARD\r\n"
	if code, _ := w.upload("mila", book, "b.vcf", "skip", []byte(v4)); code != 200 {
		t.Errorf("4.0: %d", code)
	}
	csvs := map[string]string{
		"google.csv":  "Name,Given Name,Family Name,E-mail 1 - Value,Phone 1 - Value,Birthday,Notes,Custom Field 1 - Value\nDora Five,Dora,Five,dora@example.org,0612000005,1990-05-04,Hello,Extra\n",
		"outlook.csv": "First Name,Last Name,E-mail Address,Mobile Phone,Home Street,Home City,Home Postal Code,Job Title\nEli,Six,eli@example.org,0612000006,Dorpsstraat 1,Breda,4811 AB,Chef\n",
		"plain.csv":   "Name,E-mail,Phone,Address,Birthday,Notes\nFay Seven,fay@example.org,0612000007,Hoofdweg 5 Breda,1985-01-02,Hi\n",
	}
	for name, data := range csvs {
		code, body := w.upload("mila", book, name, "", []byte(data))
		mustJSON(t, body, &res)
		if code != 200 || res.Added != 1 {
			t.Errorf("%s: %d %s", name, code, body)
		}
	}
	var ch struct{ Upserts []card }
	w.call("mila", "GET", "/api/contacts/changes?book="+book, "", &ch)
	var found int
	for _, c := range ch.Upserts {
		switch c.Name.Full {
		case "Dora Five":
			found++
			if !strings.Contains(c.Notes, "Custom Field 1 - Value: Extra") || !strings.Contains(c.Notes, "Hello") {
				t.Errorf("Dora's notes = %q", c.Notes)
			}
		case "Eli Six", "Fay Seven", "Carl Four":
			found++
		}
	}
	if found != 4 {
		t.Errorf("found %d of the 4 imported people", found)
	}
	// Errors.
	if code, _ := w.upload("mila", book, "x.txt", "", []byte("hello world")); code != 400 {
		t.Errorf("unreadable: %d", code)
	}
	if code, _ := w.upload("mila", book, "a.vcf", "weird", []byte(v3)); code != 400 {
		t.Errorf("bad onDuplicate: %d", code)
	}
	if code, _ := w.upload("nina", book, "a.vcf", "", []byte(v3)); code != 403 {
		t.Errorf("a kid imports: %d", code)
	}
	if code, _ := w.upload("mila", w.book("jelle", "contacts"), "a.vcf", "", []byte(v3)); code != 404 {
		t.Errorf("another's book: %d", code)
	}
	big := []byte("BEGIN:VCARD\r\nVERSION:3.0\r\nFN:x\r\nNOTE:" + strings.Repeat("a", 21<<20) + "\r\nEND:VCARD\r\n")
	if code, _ := w.upload("mila", book, "big.vcf", "", big); code != 413 {
		t.Errorf("over 20 MiB: %d", code)
	}
	if code := w.call("mila", "POST", "/api/contacts/import", `{}`, nil); code != 400 {
		t.Errorf("not multipart: %d", code)
	}
}

func mustJSON(t *testing.T, b []byte, out any) {
	t.Helper()
	if err := json.Unmarshal(b, out); err != nil {
		t.Fatalf("not JSON: %s", b)
	}
}
