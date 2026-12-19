// @file api.go
// @description Calling Google's JSON APIs: a bearer token per request (refreshed once on a 401), response caps, and the mapping of Google's statuses to the framework's errors (429 and the rate-limit 403 with Retry-After, 5xx unreachable, 410 and EXPIRED_SYNC_TOKEN cursor expired, 412 and the People etag mismatch precondition, 401 revoked, any other 4xx a refusal of the one object).
// Used by: provider.go, calendar.go, people.go, flow.go.
package google

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"strings"

	"harbour/internal/connectors"
	"harbour/internal/netguard"
)

// maxPage caps one Google answer (connectors.md, Limits).
const maxPage = 25 << 20

var errNotFound = errors.New("google: not found")

type reply struct {
	Status int
	Header http.Header
	Body   []byte
}

// api is the beginning of a Google API address; a link the caller builds is checked against the two hosts.
func apiURL(base, path string, q url.Values) (string, error) {
	u := base + path
	if len(q) > 0 {
		u += "?" + q.Encode()
	}
	pu, err := url.Parse(u)
	if err != nil || pu.Scheme != "https" || (pu.Hostname() != "www.googleapis.com" && pu.Hostname() != "people.googleapis.com") {
		return "", fmt.Errorf("google: an address that is not Google's API")
	}
	return u, nil
}

// call sends one request. A body is JSON. Statuses that are not 2xx are errors, except those in allow.
func (p *Provider) call(ctx context.Context, c *connectors.Conn, method, full string, hdr map[string]string, body any, allow ...int) (*reply, error) {
	var payload []byte
	if body != nil {
		var err error
		if payload, err = json.Marshal(body); err != nil {
			return nil, fmt.Errorf("encode request: %w", err)
		}
	}
	for attempt := 0; ; attempt++ {
		tok, err := p.AccessToken(ctx, c, resGoogle)
		if err != nil {
			return nil, err
		}
		req, err := http.NewRequestWithContext(ctx, method, full, bytes.NewReader(payload))
		if err != nil {
			return nil, err
		}
		req.Header.Set("Authorization", "Bearer "+tok)
		req.Header.Set("Accept", "application/json")
		if body != nil {
			req.Header.Set("Content-Type", "application/json")
		}
		for k, v := range hdr {
			req.Header.Set(k, v)
		}
		resp, err := c.HTTP.Do(req)
		if err != nil {
			return nil, fmt.Errorf("%w: Google did not answer", connectors.ErrUnreachable)
		}
		raw, rerr := netguard.ReadLimited(resp.Body, maxPage)
		resp.Body.Close()
		if rerr != nil {
			return nil, fmt.Errorf("%w: the answer was cut off or too large", connectors.ErrUnreachable)
		}
		rep := &reply{Status: resp.StatusCode, Header: resp.Header, Body: raw}
		if resp.StatusCode == http.StatusUnauthorized {
			if attempt == 0 { // the token was ended early: redeem the refresh token once more
				delete(c.Tokens.Access, resGoogle)
				c.Tokens.MarkDirty()
				continue
			}
			return nil, fmt.Errorf("%w: Google refused the access token", connectors.ErrRevoked)
		}
		if resp.StatusCode/100 == 2 {
			return rep, nil
		}
		for _, s := range allow {
			if s == resp.StatusCode {
				return rep, nil
			}
		}
		return nil, statusError(rep)
	}
}

// errorInfo reads Google's error: its status text and the reasons it lists. The message is not kept.
func errorInfo(b []byte) (status string, reasons string) {
	var e struct {
		Error struct {
			Status string `json:"status"`
			Errors []struct {
				Reason string `json:"reason"`
			} `json:"errors"`
			Details []struct {
				Reason string `json:"reason"`
			} `json:"details"`
		} `json:"error"`
	}
	_ = json.Unmarshal(b, &e)
	var rs []string
	for _, x := range e.Error.Errors {
		rs = append(rs, x.Reason)
	}
	for _, x := range e.Error.Details {
		rs = append(rs, x.Reason)
	}
	return e.Error.Status, strings.Join(rs, ",")
}

func statusError(r *reply) error {
	status, reasons := errorInfo(r.Body)
	switch {
	case r.Status == http.StatusTooManyRequests, r.Status == http.StatusForbidden && strings.Contains(strings.ToLower(reasons), "ratelimit"):
		return &connectors.RateLimitedError{After: retryAfter(r.Header)}
	case r.Status >= 500:
		return fmt.Errorf("%w: Google status %d", connectors.ErrUnreachable, r.Status)
	case r.Status == http.StatusGone, strings.Contains(reasons, "EXPIRED_SYNC_TOKEN"):
		return fmt.Errorf("%w: %s", connectors.ErrCursorExpired, reasons)
	case r.Status == http.StatusPreconditionFailed, r.Status == http.StatusBadRequest && status == "FAILED_PRECONDITION":
		return connectors.ErrPreconditionRemote
	case r.Status == http.StatusNotFound:
		return fmt.Errorf("%w: %s", errNotFound, reasons)
	}
	if err := connectors.Refused(r.Status, reasons); err != nil {
		return err // a lasting refusal of this one object (forbiddenForNonOrganizer, a read-only calendar)
	}
	return fmt.Errorf("google answered %d %s", r.Status, reasons)
}

// getJSON GETs an address and decodes the answer.
func (p *Provider) getJSON(ctx context.Context, c *connectors.Conn, full string, into any) error {
	rep, err := p.call(ctx, c, http.MethodGet, full, nil, nil)
	if err != nil {
		return err
	}
	if err := json.Unmarshal(rep.Body, into); err != nil {
		return fmt.Errorf("google sent something that is not JSON")
	}
	return nil
}
