// @file wire.go
// @description The JMAP wire: building a request out of method calls, sending it, decoding the answers and mapping HTTP and method errors to the mailsrc errors.
// Used by: every other file of this package.
//
// Only what Harbour uses of RFC 8620 is here. Result references ("#ids") are used where one call feeds the next in the
// same request, so a sync is one round trip.
package jmap

import (
	"bytes"
	"context"
	"crypto/tls"
	"crypto/x509"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"

	"harbour/internal/mailsrc"
	"harbour/internal/netguard"
)

const (
	capCore       = "urn:ietf:params:jmap:core"
	capMail       = "urn:ietf:params:jmap:mail"
	capSubmission = "urn:ietf:params:jmap:submission"

	maxAPIResponse = 64 << 20
	maxDownload    = 128 << 20
)

// MethodError is a JMAP method-level error ({"type": ...}) in an answer.
type MethodError struct {
	Method, Type, Description string
}

func (e *MethodError) Error() string {
	if e.Description != "" {
		return fmt.Sprintf("jmap %s: %s: %s", e.Method, e.Type, e.Description)
	}
	return fmt.Sprintf("jmap %s: %s", e.Method, e.Type)
}

// Is makes errors.Is(err, mailsrc.ErrProtocol) hold, so Reason says "protocol".
func (e *MethodError) Is(target error) bool { return target == mailsrc.ErrProtocol }

// call is one method call of a request.
type call struct {
	name string
	args map[string]any
	id   string
}

func (c call) MarshalJSON() ([]byte, error) { return json.Marshal([]any{c.name, c.args, c.id}) }

// batch collects the calls of one request.
type batch struct {
	using []string
	calls []call
}

func newBatch(using ...string) *batch { return &batch{using: append([]string{capCore}, using...)} }

// add appends a call and returns its call id.
func (b *batch) add(name string, args map[string]any) string {
	id := fmt.Sprintf("c%d", len(b.calls)+1)
	b.calls = append(b.calls, call{name: name, args: args, id: id})
	return id
}

// ref makes the value of a "#key" argument: the result of an earlier call of the same request.
func ref(callID, name, path string) map[string]string {
	return map[string]string{"resultOf": callID, "name": name, "path": path}
}

type rawCall struct {
	Name string
	Args json.RawMessage
	ID   string
}

func (r *rawCall) UnmarshalJSON(b []byte) error {
	var parts []json.RawMessage
	if err := json.Unmarshal(b, &parts); err != nil || len(parts) != 3 {
		return fmt.Errorf("a method response is not [name, arguments, id]")
	}
	if err := json.Unmarshal(parts[0], &r.Name); err != nil {
		return err
	}
	r.Args = parts[1]
	return json.Unmarshal(parts[2], &r.ID)
}

// answers are the method responses of one request.
type answers []rawCall

// decode unmarshals the answer to call id into dst, or returns its *MethodError.
func (a answers) decode(id string, dst any) error {
	for _, r := range a {
		if r.ID != id {
			continue
		}
		if r.Name == "error" {
			var e struct{ Type, Description string }
			_ = json.Unmarshal(r.Args, &e)
			return &MethodError{Method: id, Type: e.Type, Description: e.Description}
		}
		if dst == nil {
			return nil
		}
		if err := json.Unmarshal(r.Args, dst); err != nil {
			return fmt.Errorf("%w: decode %s: %v", mailsrc.ErrProtocol, r.Name, err)
		}
		return nil
	}
	return fmt.Errorf("%w: no answer to call %s", mailsrc.ErrProtocol, id)
}

// do sends a request to the API URL.
func (s *Source) do(ctx context.Context, b *batch) (answers, error) {
	body, err := json.Marshal(map[string]any{"using": b.using, "methodCalls": b.calls})
	if err != nil {
		return nil, fmt.Errorf("encode request: %w", err)
	}
	raw, err := s.send(ctx, http.MethodPost, s.sess.APIURL, "application/json", body, maxAPIResponse)
	if err != nil {
		return nil, err
	}
	var resp struct {
		MethodResponses []rawCall `json:"methodResponses"`
		Type            string    `json:"type"`
		Detail          string    `json:"detail"`
	}
	if err := json.Unmarshal(raw, &resp); err != nil {
		return nil, fmt.Errorf("%w: the API answered something that is not JMAP", mailsrc.ErrProtocol)
	}
	if resp.Type != "" && resp.MethodResponses == nil {
		return nil, fmt.Errorf("%w: %s: %s", mailsrc.ErrProtocol, resp.Type, resp.Detail)
	}
	return resp.MethodResponses, nil
}

// authorize sets the credentials. They are never logged and never part of an error.
func (s *Source) authorize(ctx context.Context, req *http.Request) error {
	if s.acc.Token != nil {
		tok, err := s.acc.Token(ctx)
		if err != nil {
			return fmt.Errorf("%w: %v", mailsrc.ErrAuth, err)
		}
		req.Header.Set("Authorization", "Bearer "+tok)
		return nil
	}
	user := s.acc.Username
	if user == "" {
		user = s.acc.Address
	}
	req.SetBasicAuth(user, s.acc.Password)
	return nil
}

// send makes one authorised HTTP call and returns the body of a 2xx answer.
func (s *Source) send(ctx context.Context, method, url, ctype string, body []byte, limit int64) ([]byte, error) {
	return s.sendWith(ctx, s.hc, method, url, ctype, body, limit)
}

func (s *Source) sendWith(ctx context.Context, hc *http.Client, method, url, ctype string, body []byte, limit int64) ([]byte, error) {
	var rd io.Reader
	if body != nil {
		rd = bytes.NewReader(body)
	}
	req, err := http.NewRequestWithContext(ctx, method, url, rd)
	if err != nil {
		return nil, fmt.Errorf("%w: bad address %q", mailsrc.ErrProtocol, url)
	}
	if ctype != "" {
		req.Header.Set("Content-Type", ctype)
	}
	req.Header.Set("Accept", "application/json, */*;q=0.5")
	if err := s.authorize(ctx, req); err != nil {
		return nil, err
	}
	resp, err := hc.Do(req)
	if err != nil {
		return nil, transportError(ctx, err)
	}
	defer resp.Body.Close()
	switch {
	case resp.StatusCode == http.StatusUnauthorized || resp.StatusCode == http.StatusForbidden:
		return nil, fmt.Errorf("%w: the server answered %d", mailsrc.ErrAuth, resp.StatusCode)
	case resp.StatusCode < 200 || resp.StatusCode > 299:
		detail, _ := netguard.ReadLimited(resp.Body, 2048)
		return nil, fmt.Errorf("%w: the server answered %d %s", mailsrc.ErrProtocol, resp.StatusCode, strings.TrimSpace(printable(detail)))
	}
	data, err := netguard.ReadLimited(resp.Body, limit)
	if err != nil {
		if ctx.Err() != nil {
			return nil, ctx.Err()
		}
		return nil, fmt.Errorf("%w: %v", mailsrc.ErrProtocol, err)
	}
	return data, nil
}

func printable(b []byte) string {
	return strings.Map(func(r rune) rune {
		if r < ' ' || r == 0x7f {
			return ' '
		}
		return r
	}, string(b))
}

// transportError maps a failed HTTP call to the mailsrc errors.
func transportError(ctx context.Context, err error) error {
	if ctx.Err() != nil {
		return ctx.Err()
	}
	var (
		cve *tls.CertificateVerificationError
		ua  x509.UnknownAuthorityError
		he  x509.HostnameError
		ci  x509.CertificateInvalidError
		rh  tls.RecordHeaderError
	)
	if errors.As(err, &cve) || errors.As(err, &ua) || errors.As(err, &he) || errors.As(err, &ci) || errors.As(err, &rh) {
		return fmt.Errorf("%w: %v", mailsrc.ErrTLS, err)
	}
	return mailsrc.DialError(err)
}
