// @file synctrouble.go
// @description How a sync worker lives with trouble that is not the whole account's: a folder that fails (recorded, skipped with a backoff of its own, named in the account's `error` while its state stays `ok`), a fetch-ahead that stops (a cache write on a full disk), and an IDLE or push connection that closes (opened again quietly, then the Inbox synced from where it stood). It also tells errors of the connection from errors of one folder.
// Used by: worker.go (session, syncAll, syncInbox, run).
//
// Nothing here is stored: a restarted worker starts with a clean slate and finds the same trouble again on its first
// sync. Only the Inbox, the sign-in and the connection can make the account `failing`.
package mail

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net"
	"sort"
	"strings"
	"time"

	"ganigeorgiev.com/pocketbase/pocketbase/core"

	"harbour/internal/mailsrc"
)

// folderBackoffStart is how long a failed folder rests before it is tried again; it doubles to folderBackoffMax while
// the folder keeps failing. Tests shorten it.
var folderBackoffStart = time.Minute

const folderBackoffMax = time.Hour

// watchSteady is how long a watch must have run for its closing to count as everyday (the counter of failed reopenings
// starts again); watchAttempts is how many reopenings in a row may fail before the account is failing. Tests shorten
// watchSteady.
var watchSteady = 2 * time.Minute

const watchAttempts = 5

// errWatchGaveUp ends a session whose watch could not be opened again; it is not a connection drop to ride out quietly.
var errWatchGaveUp = errors.New("waiting for new mail keeps failing")

// folderTrouble is a folder that failed: what it is called, why, how often in a row, and when it is tried again.
type folderTrouble struct {
	name  string
	err   string
	fails int
	until time.Time
}

// resting reports whether a failed folder waits out its backoff.
func (w *worker) resting(folderID string) bool {
	t := w.troubles[folderID]
	return t != nil && time.Now().Before(t.until)
}

// folderFailed records a folder's failure and doubles its rest.
func (w *worker) folderFailed(fr *core.Record, err error) {
	t := w.troubles[fr.Id]
	if t == nil {
		t = &folderTrouble{}
		w.troubles[fr.Id] = t
	}
	t.name = fr.GetString("name")
	if t.name == "" {
		t.name = fr.GetString("path")
	}
	t.err = err.Error()
	t.fails++
	rest := folderBackoffStart
	for i := 1; i < t.fails && rest < folderBackoffMax; i++ {
		rest *= 2
	}
	t.until = time.Now().Add(min(rest, folderBackoffMax))
}

// folderSynced clears a folder's trouble.
func (w *worker) folderSynced(folderID string) { delete(w.troubles, folderID) }

// forgetTroubles drops the trouble of folders that are no longer indexed (deleted, or a person stopped indexing them).
func (w *worker) forgetTroubles(indexed []*core.Record) {
	keep := make(map[string]bool, len(indexed))
	for _, fr := range indexed {
		keep[fr.Id] = true
	}
	for id := range w.troubles {
		if !keep[id] {
			delete(w.troubles, id)
		}
	}
}

// troubleWords is the account's `error` while its state is `ok`: which folders could not be read and why, and why the
// last fetch-ahead stopped. "" when nothing failed.
func (w *worker) troubleWords() string {
	var parts []string
	if len(w.troubles) > 0 {
		ts := make([]*folderTrouble, 0, len(w.troubles))
		for _, t := range w.troubles {
			ts = append(ts, t)
		}
		sort.Slice(ts, func(i, j int) bool { return ts[i].name < ts[j].name })
		names := make([]string, len(ts))
		for i, t := range ts {
			names[i] = "“" + t.name + "”"
		}
		them := "it"
		if len(ts) > 1 {
			them = "them"
		}
		parts = append(parts, fmt.Sprintf("%s could not be read (%s). The other folders are up to date; Harbour tries %s again by itself.",
			joinNames(names), ts[0].err, them))
	}
	if w.aheadErr != "" {
		parts = append(parts, fmt.Sprintf("Recent mail could not be read ahead (%s).", w.aheadErr))
	}
	return clip(strings.Join(parts, " "), 500)
}

// joinNames joins "A", "A and B", "A, B and C".
func joinNames(names []string) string {
	if len(names) < 2 {
		return strings.Join(names, "")
	}
	return strings.Join(names[:len(names)-1], ", ") + " and " + names[len(names)-1]
}

// fetchAheadNoted runs fetchAhead and keeps an error that is not the session's as aheadErr instead of ending the sync.
func (w *worker) fetchAheadNoted(ctx context.Context, src mailsrc.Source, acct *core.Record, cenv *classifyEnv) error {
	err := w.fetchAhead(ctx, src, acct, cenv)
	switch {
	case err == nil:
		w.aheadErr = ""
	case ctx.Err() != nil || sessionWide(err):
		return err
	default:
		w.aheadErr = err.Error()
	}
	return nil
}

// sessionWide reports whether an error is the account's or the connection's rather than one folder's.
func sessionWide(err error) bool {
	return errors.Is(err, mailsrc.ErrAuth) || errors.Is(err, mailsrc.ErrTLS) || connectionLost(err)
}

// connectionLost reports whether an error says the connection to the provider is gone or not answering.
func connectionLost(err error) bool {
	var ne net.Error
	return errors.Is(err, mailsrc.ErrConnect) || errors.Is(err, mailsrc.ErrTimeout) || errors.Is(err, context.DeadlineExceeded) ||
		errors.Is(err, io.EOF) || errors.Is(err, io.ErrUnexpectedEOF) || errors.Is(err, net.ErrClosed) || errors.As(err, &ne)
}

// watchInbox keeps the Inbox watched. A watch the server or the network closes is opened again after a short pause
// (doubling from backoffStart to a minute), and changed is called so that the Inbox is synced from where it stood: mail
// may have arrived while nobody was watching. It returns when ctx ends, when watching is not offered (ErrNoWatch), on a
// refused sign-in, or with errWatchGaveUp once watchAttempts reopenings in a row closed before watchSteady.
func (w *worker) watchInbox(ctx context.Context, src mailsrc.Source, f mailsrc.Folder, changed func()) error {
	delay, fails := backoffStart, 0
	for {
		started := time.Now()
		err := src.Watch(ctx, f, changed)
		switch {
		case ctx.Err() != nil:
			return nil
		case errors.Is(err, mailsrc.ErrNoWatch), errors.Is(err, mailsrc.ErrAuth):
			return err
		case err == nil:
			err = fmt.Errorf("%w: watching ended", mailsrc.ErrProtocol)
		}
		if time.Since(started) >= watchSteady {
			delay, fails = backoffStart, 0
		}
		if fails++; fails >= watchAttempts {
			return fmt.Errorf("%w: %w", errWatchGaveUp, err)
		}
		select {
		case <-ctx.Done():
			return nil
		case <-time.After(delay):
		}
		delay = min(delay*2, time.Minute)
		changed()
	}
}

// boolRank orders false before true.
func boolRank(b bool) int {
	if b {
		return 1
	}
	return 0
}
