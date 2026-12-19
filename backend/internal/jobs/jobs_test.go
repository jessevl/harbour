// @file jobs_test.go
// @description Tests Harbour's binding of the kit's job queue: the owner reaches a handler as Job.Owner, and the status
// route is for the owner and admins. The queue itself is tested in the kit (frameer/go/jobs).
package jobs

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"ganigeorgiev.com/pocketbase/pocketbase/core"
	"ganigeorgiev.com/pocketbase/pocketbase/tests"

	"harbour/internal/testutil"
)

func TestOwnerReachesTheHandler(t *testing.T) {
	app := testutil.NewApp(t)
	m := New(app, 1)
	m.PollInterval = 20 * time.Millisecond
	got := make(chan Job, 1)
	m.Register("export", func(_ context.Context, j Job) error { got <- j; return nil }, Options{})
	if _, err := m.EnqueueSpec(context.Background(), Spec{Type: "export", Target: "t1", Owner: "u1", Payload: `{"a":1}`}); err != nil {
		t.Fatal(err)
	}
	if err := m.Start(context.Background()); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(m.Stop)
	select {
	case j := <-got:
		if j.Type != "export" || j.Target != "t1" || j.Owner != "u1" || j.Payload != `{"a":1}` || j.Attempt != 1 {
			t.Errorf("handler saw %+v", j)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("the job did not run")
	}
	if Get(app) == nil {
		t.Error("Get must find the manager")
	}
}

func TestStatusRouteIsForTheOwnerAndAdmins(t *testing.T) {
	s := testutil.NewServer(t, func(app *tests.TestApp) {
		app.OnServe().BindFunc(func(se *core.ServeEvent) error { RegisterRoutes(se.Router); return se.Next() })
	})
	testutil.CreateHousehold(t, s.App)
	admin := testutil.CreateAdmin(t, s.App, "admin@example.com")
	owner := testutil.CreateAdult(t, s.App, "owner@example.com")
	other := testutil.CreateKid(t, s.App, "other@example.com")

	m := New(s.App, 1)
	if _, err := m.EnqueueSpec(context.Background(), Spec{Type: "export", Target: "t1", Owner: owner.Id, Payload: `{"total":4,"result":{"ids":["a"]}}`}); err != nil {
		t.Fatal(err)
	}
	var id string
	_ = s.App.DB().NewQuery("SELECT id FROM jobs WHERE target = 't1'").Row(&id)
	m.SetProgress(id, 2, 4)

	get := func(who *core.Record) *httptest.ResponseRecorder {
		tok := ""
		if who != nil {
			tok = testutil.Token(t, who)
		}
		return s.Get("/api/jobs/"+id, tok)
	}
	if rec := get(nil); rec.Code != http.StatusUnauthorized {
		t.Errorf("anonymous: %d", rec.Code)
	}
	if rec := get(other); rec.Code != http.StatusNotFound {
		t.Errorf("a stranger must get 404, got %d", rec.Code)
	}
	for name, who := range map[string]*core.Record{"owner": owner, "admin": admin} {
		rec := get(who)
		if rec.Code != http.StatusOK {
			t.Fatalf("%s: %d %s", name, rec.Code, rec.Body)
		}
		var st Status
		if err := json.Unmarshal(rec.Body.Bytes(), &st); err != nil {
			t.Fatal(err)
		}
		if st.Type != "export" || st.State != "pending" || st.Done != 2 || st.Total != 4 || string(st.Result) != `{"ids":["a"]}` {
			t.Errorf("%s sees %+v", name, st)
		}
	}
	if rec := s.Get("/api/jobs/nothere00000000", testutil.Token(t, admin)); rec.Code != http.StatusNotFound {
		t.Errorf("unknown job: %d", rec.Code)
	}
}
