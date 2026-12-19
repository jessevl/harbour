// @file compress_test.go
// @description Tests of the compression middleware: API JSON is gzipped and decodes to the same bytes, small answers, the realtime stream, DAV objects and binary routes are not, and DAV REPORT and PROPFIND are.
// Used by: go test.
package server

import (
	"compress/gzip"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"ganigeorgiev.com/pocketbase/pocketbase/core"
	"ganigeorgiev.com/pocketbase/pocketbase/tools/router"
)

func compressMux(t *testing.T, routes ...string) http.Handler {
	t.Helper()
	r := router.NewRouter(func(w http.ResponseWriter, req *http.Request) (*core.RequestEvent, router.EventCleanupFunc) {
		e := new(core.RequestEvent)
		e.Response, e.Request = w, req
		return e, nil
	})
	r.Bind(compressMiddleware())
	big := strings.Repeat(`{"title":"Football practice","where":"The field"},`, 100)
	for _, p := range routes {
		for _, m := range []string{"GET", "REPORT", "PROPFIND"} {
			r.Route(m, p, func(e *core.RequestEvent) error {
				e.Response.Header().Set("Content-Type", "application/json")
				if strings.HasSuffix(e.Request.URL.Path, "/small") {
					return e.String(200, "{}")
				}
				return e.String(200, big)
			})
		}
	}
	mux, err := r.BuildMux()
	if err != nil {
		t.Fatal(err)
	}
	return mux
}

func call(mux http.Handler, method, path string, gz bool) *httptest.ResponseRecorder {
	req := httptest.NewRequest(method, path, nil)
	if gz {
		req.Header.Set("Accept-Encoding", "gzip, deflate")
	}
	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, req)
	return rec
}

func TestAPIAnswersAreGzipped(t *testing.T) {
	mux := compressMux(t, "/api/calendar/range", "/api/small", "/api/realtime", "/api/mail/img/{t}", "/api/mail/messages/{id}/attachments/{p}", "/api/contacts/cards/{id}/photo", "/dav/{p...}")
	plain := call(mux, "GET", "/api/calendar/range", false)
	if plain.Header().Get("Content-Encoding") != "" {
		t.Fatal("compressed for a client that did not ask")
	}
	rec := call(mux, "GET", "/api/calendar/range", true)
	if rec.Header().Get("Content-Encoding") != "gzip" || !strings.Contains(rec.Header().Get("Vary"), "Accept-Encoding") {
		t.Fatalf("headers %v", rec.Header())
	}
	zr, err := gzip.NewReader(rec.Body)
	if err != nil {
		t.Fatal(err)
	}
	got, _ := io.ReadAll(zr)
	if string(got) != plain.Body.String() {
		t.Error("the decoded body differs")
	}
	if rec.Body.Len() >= plain.Body.Len()/4 {
		t.Errorf("gzip %d bytes of %d", rec.Body.Len(), plain.Body.Len())
	}

	for _, p := range []string{"/api/small", "/api/realtime", "/api/mail/img/abc", "/api/mail/messages/m1/attachments/2", "/api/contacts/cards/c1/photo", "/dav/u/x/a.ics"} {
		if enc := call(mux, "GET", p, true).Header().Get("Content-Encoding"); enc != "" {
			t.Errorf("GET %s is encoded as %q", p, enc)
		}
	}
	for _, m := range []string{"REPORT", "PROPFIND"} {
		if enc := call(mux, m, "/dav/u/x/", true).Header().Get("Content-Encoding"); enc != "gzip" {
			t.Errorf("%s is encoded as %q", m, enc)
		}
	}
}
