//go:build nightly

// @file nightly_test.go
// @description The nightly index test: 50,000 messages from the IMAP fake are indexed within five minutes with the Go heap staying under 256 MiB. Run with `go test -tags nightly -run Nightly -timeout 20m ./internal/mail/`.
package mail

import (
	"context"
	"fmt"
	"os"
	"runtime"
	"strconv"
	"sync/atomic"
	"testing"
	"time"

	goimap "github.com/emersion/go-imap/v2"

	"harbour/internal/mailsrc"
	"harbour/internal/mailsrc/imap"
	"harbour/internal/mailsrc/imap/imapfake"
	"harbour/internal/testutil"
)

func TestNightlyIndexOf50000Messages(t *testing.T) {
	total := 50_000
	if n, err := strconv.Atoi(os.Getenv("HARBOUR_NIGHTLY_N")); err == nil && n > 0 {
		total = n // a smaller run to look for slow spots
	}
	fake := imapfake.New(t, "jelle@mail.test", testPassword)
	for i := 0; i < total; i++ {
		fake.Append("INBOX", rawMail(mailSpec{
			from: fmt.Sprintf("sender%d@x.test", i%500), subject: fmt.Sprintf("Message number %d", i), id: fmt.Sprintf("n%d@x.test", i),
			date: time.Now().Add(-time.Duration(i) * time.Minute), body: "A short body.",
		}), goimap.FlagSeen)
	}
	app := testutil.NewApp(t)
	testutil.CreateHousehold(t, app)
	testutil.CreateAdmin(t, app, "jelle@example.com")
	svc := New(app, Deps{Config: Config{Poll: time.Hour}, Cards: MapCards{}, Dial: mailsrc.Dialers{
		IMAP: func(ctx context.Context, a mailsrc.Account) (mailsrc.Source, error) {
			return imap.Open(ctx, a, imap.Options{TLSConfig: fake.TLSConfig})
		},
	}})
	h := &harness{t: t, app: app, svc: svc}
	h.acc = h.addAccount("", "jelle@mail.test", testPassword)
	h.acc.Set("imapHost", fake.Host)
	h.acc.Set("imapPort", fake.Port)
	h.acc.Set("imapSecurity", "none")
	h.acc.Set("lan", true)
	h.acc.Set("state", "indexing")
	if err := app.Save(h.acc); err != nil {
		t.Fatal(err)
	}

	var peak atomic.Uint64
	stop := make(chan struct{})
	go func() {
		var m runtime.MemStats
		for {
			select {
			case <-stop:
				return
			case <-time.After(250 * time.Millisecond):
				runtime.ReadMemStats(&m)
				if m.HeapAlloc > peak.Load() {
					peak.Store(m.HeapAlloc)
				}
			}
		}
	}()
	start := time.Now()
	h.start()
	h.eventually(5*time.Minute, "50,000 messages indexed", func() bool { return h.count("mail_messages") == total })
	took := time.Since(start)
	close(stop)
	t.Logf("indexed %d messages in %s, heap peak %d MiB", total, took, peak.Load()>>20)
	if took > 5*time.Minute {
		t.Errorf("indexing took %s, budget 5 minutes", took)
	}
	if peak.Load() > 256<<20 {
		t.Errorf("heap peaked at %d MiB, budget 256 MiB", peak.Load()>>20)
	}
}
