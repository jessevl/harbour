// @file family_matrix_test.go
// @description The rows of the visibility matrix for the family API: the status of dishes, settings and the settings topic per viewer. Today's endpoint is gone; its engine is checked through GET /api/home (share_matrix_test.go).
// Used by: TestVisibilityMatrix (visibility_matrix_test.go), through `exits`; TestFamilyMatrix below checks what the object rows cannot.
package server

import (
	"net/http"
	"testing"
	"time"

	"ganigeorgiev.com/pocketbase/pocketbase/apis"
	"ganigeorgiev.com/pocketbase/pocketbase/tools/subscriptions"

	"harbour/internal/testutil"
)

func init() {
	none := func(*mObject) bool { return false }
	for _, name := range []string{"GET /api/family/dishes", "GET /api/family/settings", "PATCH /api/family/settings", "REALTIME family/settings"} {
		exits[name] = exitRunner{carries: none}
	}
}

// TestFamilyMatrix checks the rows of the exits that carry no matrix objects, and that Today's endpoint is gone.
func TestFamilyMatrix(t *testing.T) {
	pinClock(t)
	w := newMatrixWorld(t)

	// Status rows: dishes for adults and kids; the settings for adults.
	type row struct{ method, url, body string }
	rows := []struct {
		row
		want [5]int // jelle, mila, nina, tim, anonymous
	}{
		// Today has no route of its own.
		{row{"GET", "/api/family/today?date=2026-11-10", ""}, [5]int{404, 404, 404, 404, 404}},
		{row{"GET", "/api/family/dishes?q=a", ""}, [5]int{200, 200, 200, 200, 401}},
		{row{"GET", "/api/family/settings", ""}, [5]int{200, 200, 403, 403, 401}},
		{row{"PATCH", "/api/family/settings", `{}`}, [5]int{200, 200, 403, 403, 401}},
	}
	for _, r := range rows {
		for i, viewer := range viewerNames {
			rec := w.srv.Do(testutil.Request{Method: r.method, URL: r.url, Token: w.tokens[viewer], Body: r.body})
			if rec.Code != r.want[i] {
				t.Errorf("%s %s as %s: %d, want %d", r.method, r.url, viewer, rec.Code, r.want[i])
			}
		}
	}

	// REALTIME family/settings reaches the adults only.
	clients := map[string]subscriptions.Client{}
	for _, name := range viewerNames[:4] {
		c := subscriptions.NewDefaultClient()
		c.Set(apis.RealtimeClientAuthKey, w.people[name])
		c.Subscribe("family/settings")
		w.app.SubscriptionsBroker().Register(c)
		t.Cleanup(func() { w.app.SubscriptionsBroker().Unregister(c.Id()) })
		clients[name] = c
	}
	if rec := w.srv.Do(testutil.Request{Method: http.MethodPatch, URL: "/api/family/settings", Token: w.tokens["jelle"], Body: `{"dinnerTime": "18:45"}`}); rec.Code != 200 {
		t.Fatalf("patch: %d %s", rec.Code, rec.Body.String())
	}
	for name, c := range clients {
		got := false
		select {
		case m := <-c.Channel():
			got = m.Name == "family/settings"
		case <-time.After(1500 * time.Millisecond):
		}
		wantIt := name == "jelle" || name == "mila"
		if got != wantIt {
			t.Errorf("REALTIME family/settings as %s: delivered %v, want %v", name, got, wantIt)
		}
	}
	time.Sleep(600 * time.Millisecond) // the matrix world's writes announce themselves after a short delay
}
