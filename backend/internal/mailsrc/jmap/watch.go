// @file watch.go
// @description Watch: push over the session's EventSource (RFC 8620 §7.3): Email and Mailbox StateChange events call the callback; the stream is reopened when it breaks.
// Used by: jmap.go (Source), internal/mail's workers.
package jmap

import (
	"bufio"
	"context"
	"fmt"
	"net/http"
	"net/url"
	"strings"
	"time"

	"harbour/internal/mailsrc"
	"harbour/internal/netguard"
)

const (
	pingSeconds = 60
	// idleLimit is how long a stream may be silent: the server pings every pingSeconds, so a longer silence is a dead connection.
	idleLimit = 2*pingSeconds*time.Second + 30*time.Second
)

// Watch blocks until ctx ends, calling changed when the mailbox changes. Without an EventSource URL it returns ErrNoWatch.
func (s *Source) Watch(ctx context.Context, _ mailsrc.Folder, changed func()) error {
	if s.sess.EventSourceURL == "" {
		return mailsrc.ErrNoWatch
	}
	u, err := s.eventURL()
	if err != nil {
		return err
	}
	// A stream has no total time limit, so it gets a client of its own.
	var hosts []string
	if s.acc.LAN {
		hosts = s.acc.Hosts()
	}
	hc := netguard.NewClient(netguard.Options{Timeout: 24 * time.Hour, AllowHosts: hosts})
	if base, ok := s.hc.Transport.(*http.Transport); ok && base.TLSClientConfig != nil {
		if tr, ok := hc.Transport.(*http.Transport); ok {
			tr.TLSClientConfig = base.TLSClientConfig.Clone()
		}
	}
	defer hc.CloseIdleConnections()
	failures := 0
	for ctx.Err() == nil {
		start := time.Now()
		err := s.stream(ctx, hc, u, changed)
		if ctx.Err() != nil {
			return nil
		}
		if time.Since(start) > 30*time.Second {
			failures = 0
		} else if failures++; failures >= 5 {
			return fmt.Errorf("watch: %w", err)
		}
		// Changes may have been missed while the stream was down.
		changed()
		select {
		case <-ctx.Done():
			return nil
		case <-time.After(time.Duration(failures) * 500 * time.Millisecond):
		}
	}
	return nil
}

func (s *Source) eventURL() (string, error) {
	u, err := url.Parse(strings.NewReplacer("{types}", "Email,Mailbox", "{closeafter}", "no", "{ping}", fmt.Sprint(pingSeconds)).Replace(s.sess.EventSourceURL))
	if err != nil {
		return "", fmt.Errorf("%w: bad event source address", mailsrc.ErrProtocol)
	}
	q := u.Query()
	if q.Get("types") == "" {
		q.Set("types", "Email,Mailbox")
	}
	if q.Get("closeafter") == "" {
		q.Set("closeafter", "no")
	}
	if q.Get("ping") == "" {
		q.Set("ping", fmt.Sprint(pingSeconds))
	}
	u.RawQuery = q.Encode()
	return u.String(), nil
}

// stream reads one connection until it ends.
func (s *Source) stream(ctx context.Context, hc *http.Client, u string, changed func()) error {
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, u, nil)
	if err != nil {
		return err
	}
	req.Header.Set("Accept", "text/event-stream")
	if err := s.authorize(ctx, req); err != nil {
		return err
	}
	resp, err := hc.Do(req)
	if err != nil {
		return transportError(ctx, err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("%w: the event source answered %d", mailsrc.ErrProtocol, resp.StatusCode)
	}
	idle := time.AfterFunc(idleLimit, cancel)
	defer idle.Stop()
	sc := bufio.NewScanner(resp.Body)
	sc.Buffer(make([]byte, 0, 4096), 1<<20)
	event := ""
	for sc.Scan() {
		idle.Reset(idleLimit)
		line := sc.Text()
		switch {
		case strings.HasPrefix(line, "event:"):
			event = strings.TrimSpace(strings.TrimPrefix(line, "event:"))
		case line == "":
			if event == "state" {
				changed()
			}
			event = ""
		}
	}
	return sc.Err()
}
