// @file graph.go
// @description Calling Microsoft Graph: bearer token per request (refreshed once on a 401), the Prefer header that asks for UTC, response caps, and the mapping of Graph's statuses to the framework's errors (429 with Retry-After, 5xx unreachable, 410 cursor expired, 412 precondition, 401 revoked, any other 4xx a refusal of the one object).
// Used by: provider.go, pull.go, push.go.
package msgraph

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"strings"

	"harbour/internal/connectors"
	"harbour/internal/netguard"
)

// maxPage caps one Graph answer (connectors.md, Limits).
const maxPage = 25 << 20

type graphReply struct {
	Status int
	Header http.Header
	Body   []byte
}

// graphURL accepts a path under /v1.0 or a link Graph gave (nextLink, deltaLink), and refuses any other host.
func graphURL(ref string) (string, error) {
	if strings.HasPrefix(ref, "/") {
		return graphBase + ref, nil
	}
	u, err := url.Parse(ref)
	if err != nil || u.Scheme != "https" || !strings.EqualFold(u.Hostname(), "graph.microsoft.com") {
		return "", fmt.Errorf("%w: a link that is not Graph's", connectors.ErrCursorExpired)
	}
	return ref, nil
}

// call sends one request. A body is JSON. Statuses that are not 2xx are errors, except those in allow.
func (p *Provider) call(ctx context.Context, c *connectors.Conn, method, ref string, hdr map[string]string, body any, allow ...int) (*graphReply, error) {
	full, err := graphURL(ref)
	if err != nil {
		return nil, err
	}
	var payload []byte
	if body != nil {
		if payload, err = json.Marshal(body); err != nil {
			return nil, fmt.Errorf("encode request: %w", err)
		}
	}
	for attempt := 0; ; attempt++ {
		tok, err := p.AccessToken(ctx, c, resGraph)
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
			return nil, fmt.Errorf("%w: Microsoft did not answer", connectors.ErrUnreachable)
		}
		raw, rerr := netguard.ReadLimited(resp.Body, maxPage)
		resp.Body.Close()
		if rerr != nil {
			return nil, fmt.Errorf("%w: the answer was cut off or too large", connectors.ErrUnreachable)
		}
		rep := &graphReply{Status: resp.StatusCode, Header: resp.Header, Body: raw}
		if resp.StatusCode == http.StatusUnauthorized {
			if attempt == 0 { // revoked or expired early: redeem the refresh token once more
				delete(c.Tokens.Access, resGraph)
				c.Tokens.MarkDirty()
				continue
			}
			return nil, fmt.Errorf("%w: Microsoft refused the access token", connectors.ErrRevoked)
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

// errorCode is Graph's error.code, which is safe to show; the message is not kept.
func errorCode(b []byte) string {
	var e struct {
		Error struct {
			Code string `json:"code"`
		} `json:"error"`
	}
	_ = json.Unmarshal(b, &e)
	return e.Error.Code
}

func statusError(r *graphReply) error {
	code := errorCode(r.Body)
	switch {
	case r.Status == http.StatusTooManyRequests:
		return &connectors.RateLimitedError{After: retryAfter(r.Header)}
	case r.Status >= 500:
		return fmt.Errorf("%w: Graph status %d", connectors.ErrUnreachable, r.Status)
	case r.Status == http.StatusGone:
		return fmt.Errorf("%w: %s", connectors.ErrCursorExpired, code)
	case r.Status == http.StatusPreconditionFailed:
		return connectors.ErrPreconditionRemote
	case r.Status == http.StatusNotFound:
		return fmt.Errorf("%w: %s", errNotFound, code)
	}
	if err := connectors.Refused(r.Status, code); err != nil {
		return err // a lasting refusal of this one object (ErrorAccessDenied on a calendar shared read-only)
	}
	return fmt.Errorf("microsoft graph answered %d %s", r.Status, code)
}

// getJSON GETs a path or link and decodes the answer.
func (p *Provider) getJSON(ctx context.Context, c *connectors.Conn, ref string, hdr map[string]string, into any) error {
	rep, err := p.call(ctx, c, http.MethodGet, ref, hdr, nil)
	if err != nil {
		return err
	}
	if err := json.Unmarshal(rep.Body, into); err != nil {
		return fmt.Errorf("microsoft graph sent something that is not JSON")
	}
	return nil
}
