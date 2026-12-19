// @file icsfeed.go
// @description The ICS feed provider: a conditional download of a calendar link (If-None-Match, If-Modified-Since), split by UID into one object per event series, with the feed's own refresh hint and whether it was published with free/busy only.
// Used by: internal/server (wiring), internal/seed.
//
// A 304 costs no download and writes nothing; a 200 whose body hashes to the stored hash writes nothing either (feeds
// without validators). Objects are named by the connectors framework from the remote id, which is the first 32 hex
// characters of sha256(UID), so a UID that leaves the feed is deleted by its absence (PullResult.Full). That is why a
// body must end with END:VCALENDAR: one cut off before it is ErrIncomplete and deletes nothing (an empty calendar where
// events were is caught by the framework, pullpush.go). 401, 403, 404 and 410 are ErrLinkBroken: failed checks that keep
// polling, never a revoked connector. Only events are kept: a feed's VTODOs are skipped (Harbour has no tasks).
package icsfeed

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"strconv"
	"strings"
	"time"

	"harbour/internal/connectors"
	"harbour/internal/contentline"
	"harbour/internal/netguard"
)

// MaxBody is the largest feed Harbour downloads.
const MaxBody = 10 << 20

// Provider is the "ics" provider.
type Provider struct{}

// New returns the provider.
func New() *Provider { return &Provider{} }

// Name is the provider key.
func (*Provider) Name() string { return "ics" }

// Collections: a feed is one read-only calendar.
func (*Provider) Collections(context.Context, *connectors.Conn) ([]connectors.Remote, error) {
	return []connectors.Remote{{ID: "feed", Kind: "calendar", Name: "Calendar", Primary: true}}, nil
}

// Push is never called: a feed is read-only.
func (*Provider) Push(context.Context, *connectors.Conn, connectors.Remote, connectors.PushOp) (string, string, error) {
	return "", "", errors.New("icsfeed: a feed is read-only")
}

// Revoke: a link is forgotten, there is nothing to end at the provider.
func (*Provider) Revoke(context.Context, *connectors.Conn) (connectors.RevokeResult, error) {
	return connectors.NotNeeded, nil
}

// validators are what the next request sends back.
type validators struct {
	ETag         string `json:"etag,omitempty"`
	LastModified string `json:"lastModified,omitempty"`
	Hash         string `json:"hash,omitempty"`
}

// Pull downloads the feed conditionally. The cursor holds the validators and the body hash.
func (p *Provider) Pull(ctx context.Context, c *connectors.Conn, _ connectors.Remote, cursor string) (connectors.PullResult, error) {
	var v validators
	if cursor != "" {
		_ = json.Unmarshal([]byte(cursor), &v) // an unreadable cursor is a first download
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, c.Tokens.URL, nil)
	if err != nil {
		return connectors.PullResult{}, fmt.Errorf("%w: bad link", connectors.ErrNotCalendar)
	}
	req.Header.Set("Accept", "text/calendar, */*;q=0.5")
	req.Header.Set("User-Agent", "Harbour")
	if v.ETag != "" {
		req.Header.Set("If-None-Match", v.ETag)
	}
	if v.LastModified != "" {
		req.Header.Set("If-Modified-Since", v.LastModified)
	}
	resp, err := c.HTTP.Do(req)
	if err != nil {
		return connectors.PullResult{}, fmt.Errorf("%w: download failed", connectors.ErrUnreachable)
	}
	defer resp.Body.Close()
	switch {
	case resp.StatusCode == http.StatusNotModified:
		return connectors.PullResult{NotModified: true, Status: http.StatusNotModified, Cursor: cursor}, nil
	case resp.StatusCode == http.StatusUnauthorized && c.Tokens.Password != "":
		return connectors.PullResult{}, fmt.Errorf("%w: the feed refused its password", connectors.ErrRevoked)
	case resp.StatusCode == http.StatusUnauthorized, resp.StatusCode == http.StatusForbidden, resp.StatusCode == http.StatusNotFound, resp.StatusCode == http.StatusGone:
		// A bot check or a redeploy answers these too: a failed check that keeps the events and keeps polling, never
		// "sign in again" (a link has no sign-in). A day of it says the link no longer works (connectors.fail).
		return connectors.PullResult{Status: resp.StatusCode}, fmt.Errorf("%w (%d)", connectors.ErrLinkBroken, resp.StatusCode)
	case resp.StatusCode == http.StatusTooManyRequests:
		return connectors.PullResult{}, &connectors.RateLimitedError{After: retryAfter(resp)}
	case resp.StatusCode >= 500:
		return connectors.PullResult{}, fmt.Errorf("%w: status %d", connectors.ErrUnreachable, resp.StatusCode)
	case resp.StatusCode != http.StatusOK:
		return connectors.PullResult{}, fmt.Errorf("%w: status %d", connectors.ErrNotCalendar, resp.StatusCode)
	}
	if resp.ContentLength > MaxBody {
		return connectors.PullResult{}, connectors.ErrTooLarge
	}
	body, err := netguard.ReadLimited(resp.Body, MaxBody)
	if errors.Is(err, netguard.ErrTooLarge) {
		return connectors.PullResult{}, connectors.ErrTooLarge
	}
	if err != nil {
		return connectors.PullResult{}, fmt.Errorf("%w: download interrupted", connectors.ErrUnreachable)
	}
	sum := sha256.Sum256(body)
	next := validators{ETag: resp.Header.Get("ETag"), LastModified: resp.Header.Get("Last-Modified"), Hash: hex.EncodeToString(sum[:])}
	nextCursor, _ := json.Marshal(next)
	if v.Hash == next.Hash {
		return connectors.PullResult{NotModified: true, Status: http.StatusOK, Cursor: string(nextCursor)}, nil
	}
	changes, info, err := Split(body)
	if err != nil {
		return connectors.PullResult{}, err
	}
	return connectors.PullResult{Changes: changes, Cursor: string(nextCursor), Full: true, Status: http.StatusOK, Feed: info}, nil
}

func retryAfter(resp *http.Response) time.Duration {
	if s, err := strconv.Atoi(resp.Header.Get("Retry-After")); err == nil && s > 0 {
		return time.Duration(s) * time.Second
	}
	return time.Hour
}

// Split cuts a feed into one VCALENDAR per UID (its events and the VTIMEZONEs they use) and reads what the feed says
// about itself. A body that is not a calendar is ErrNotCalendar. contentline.Parse takes at most 1 MiB and 10,000 lines,
// and a feed may be ten times that, so the feed is cut into its top-level components by line first and each is parsed alone.
func Split(body []byte) ([]connectors.Change, *connectors.FeedInfo, error) {
	header, blocks, ok, complete := cut(body)
	if !ok {
		return nil, nil, connectors.ErrNotCalendar
	}
	if !complete {
		// Cut off mid-download (or mid-write at the publisher): what is missing would read as deleted.
		return nil, nil, fmt.Errorf("%w: the feed ends before END:VCALENDAR", connectors.ErrIncomplete)
	}
	root, err := contentline.Parse([]byte("BEGIN:VCALENDAR\r\n" + header + "END:VCALENDAR\r\n"))
	if err != nil {
		return nil, nil, connectors.ErrNotCalendar
	}
	zones := map[string]*contentline.Component{}
	groups := map[string][]*contentline.Component{}
	var order []string
	allBusy, events := true, 0
	for _, b := range blocks {
		if b.name != "VTIMEZONE" && b.name != "VEVENT" {
			continue // VTODO, VJOURNAL, VFREEBUSY: Harbour keeps events only
		}
		ch, err := contentline.Parse([]byte(b.text))
		if err != nil {
			continue // one unreadable component does not spoil the feed
		}
		switch ch.Name {
		case "VTIMEZONE":
			if l := ch.Get("TZID"); l != nil {
				zones[l.Value] = ch
			}
		case "VEVENT":
			l := ch.Get("UID")
			if l == nil || strings.TrimSpace(l.Value) == "" {
				continue
			}
			uid := l.Value
			if _, ok := groups[uid]; !ok {
				order = append(order, uid)
			}
			groups[uid] = append(groups[uid], ch)
			events++
			if s := ch.Get("SUMMARY"); s == nil || !isBusyWord(s.Text()) {
				allBusy = false
			}
		}
	}
	prod := "-//Harbour//ICS feed//EN"
	if l := root.Get("PRODID"); l != nil && l.Value != "" {
		prod = l.Value
	}
	changes := make([]connectors.Change, 0, len(order))
	for _, uid := range order {
		obj := contentline.NewComponent("VCALENDAR")
		obj.Add(contentline.NewLine("VERSION", "2.0"))
		obj.Add(contentline.NewLine("PRODID", prod))
		for _, tz := range usedZones(groups[uid], zones) {
			obj.AddChild(tz.Clone())
		}
		for _, ev := range groups[uid] {
			obj.AddChild(ev.Clone())
		}
		sum := sha256.Sum256([]byte(uid))
		id := hex.EncodeToString(sum[:16])
		data := obj.Bytes()
		vsum := sha256.Sum256(data)
		changes = append(changes, connectors.Change{RemoteID: id, Version: hex.EncodeToString(vsum[:8]), Data: data})
	}
	info := &connectors.FeedInfo{Details: "all", SuggestedEvery: suggested(root)}
	if events > 0 && allBusy {
		info.Details = "busy"
	}
	return changes, info, nil
}

type block struct{ name, text string }

// cut separates the lines of the calendar itself (its header) from its top-level components. ok is false when the body
// has no BEGIN:VCALENDAR; complete is true when END:VCALENDAR closes it with no component left open. What follows the
// first END:VCALENDAR is not read.
func cut(body []byte) (header string, blocks []block, ok, complete bool) {
	lines := strings.Split(strings.ReplaceAll(string(body), "\r\n", "\n"), "\n")
	var h strings.Builder
	var cur []string
	depth, name := 0, ""
	for _, line := range lines {
		up := strings.ToUpper(strings.TrimSpace(line))
		folded := strings.HasPrefix(line, " ") || strings.HasPrefix(line, "\t")
		if depth == 0 {
			switch {
			case up == "BEGIN:VCALENDAR":
				ok = true
			case up == "END:VCALENDAR" && ok && !folded:
				return h.String(), blocks, ok, true
			case up == "END:VCALENDAR" || (up == "" && !folded):
			case strings.HasPrefix(up, "BEGIN:") && !folded:
				depth, name, cur = 1, strings.TrimPrefix(up, "BEGIN:"), []string{line}
			case ok:
				h.WriteString(line + "\r\n")
			}
			continue
		}
		cur = append(cur, line)
		if folded {
			continue
		}
		switch {
		case strings.HasPrefix(up, "BEGIN:"):
			depth++
		case strings.HasPrefix(up, "END:"):
			depth--
			if depth == 0 {
				blocks = append(blocks, block{name: name, text: strings.Join(cur, "\r\n") + "\r\n"})
			}
		}
	}
	return h.String(), blocks, ok, false
}

func isBusyWord(s string) bool {
	switch strings.ToLower(strings.TrimSpace(s)) {
	case "busy", "bezet":
		return true
	}
	return false
}

// usedZones returns the VTIMEZONEs the events refer to, in order of first use.
func usedZones(events []*contentline.Component, zones map[string]*contentline.Component) []*contentline.Component {
	var out []*contentline.Component
	seen := map[string]bool{}
	for _, ev := range events {
		for _, l := range ev.Lines {
			if tz, ok := l.Param("TZID"); ok && !seen[tz] && zones[tz] != nil {
				seen[tz] = true
				out = append(out, zones[tz])
			}
		}
	}
	return out
}

// suggested reads X-PUBLISHED-TTL or REFRESH-INTERVAL and rounds it to the nearest choice of the page.
func suggested(root *contentline.Component) string {
	for _, name := range []string{"X-PUBLISHED-TTL", "REFRESH-INTERVAL"} {
		if l := root.Get(name); l != nil {
			if d, ok := parseDuration(strings.TrimSpace(l.Value)); ok {
				return nearest(d)
			}
		}
	}
	return ""
}

var choices = []struct {
	name string
	d    time.Duration
}{{"5m", 5 * time.Minute}, {"15m", 15 * time.Minute}, {"30m", 30 * time.Minute}, {"1h", time.Hour}, {"3h", 3 * time.Hour}, {"1d", 24 * time.Hour}}

func nearest(d time.Duration) string {
	best, diff := choices[0].name, time.Duration(1<<62)
	for _, c := range choices {
		x := d - c.d
		if x < 0 {
			x = -x
		}
		if x < diff {
			best, diff = c.name, x
		}
	}
	return best
}

// parseDuration reads an iCalendar duration: P[n]W, P[n]D and T[n]H[n]M[n]S.
func parseDuration(s string) (time.Duration, bool) {
	s = strings.TrimPrefix(strings.ToUpper(s), "+")
	if !strings.HasPrefix(s, "P") {
		return 0, false
	}
	s = s[1:]
	var total time.Duration
	inTime, num := false, ""
	for _, c := range s {
		switch {
		case c >= '0' && c <= '9':
			num += string(c)
		case c == 'T':
			inTime = true
		default:
			n, err := strconv.Atoi(num)
			if err != nil {
				return 0, false
			}
			num = ""
			switch {
			case c == 'W':
				total += time.Duration(n) * 7 * 24 * time.Hour
			case c == 'D':
				total += time.Duration(n) * 24 * time.Hour
			case c == 'H' && inTime:
				total += time.Duration(n) * time.Hour
			case c == 'M' && inTime:
				total += time.Duration(n) * time.Minute
			case c == 'S' && inTime:
				total += time.Duration(n) * time.Second
			default:
				return 0, false
			}
		}
	}
	return total, total > 0 && num == ""
}
