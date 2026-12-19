// @file migrations_test.go
// @description Schema tests: every collection, field and index exists after a fresh migration, each migration can run twice, and the household rules hold in the schema.
package migrations_test

import (
	"sort"
	"testing"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"

	"harbour/internal/testutil"
	"harbour/migrations"
)

// wantFields lists the fields each collection must have (system fields such as id are implied).
var wantFields = map[string][]string{
	"users":       {"name", "initial", "hue", "role", "admin", "owner", "birthDate", "schoolGroup", "theme", "preferences", "timezone"},
	"household":   {"name", "timeZone", "publicUrl", "careHours", "dinnerTime", "settings", "created", "updated"},
	"invitations": {"person", "tokenHash", "expiresAt", "usedAt", "invitedBy", "created", "updated"},
	"jobs":        {"owner", "type", "target", "payload", "state", "attempts", "runAfter", "error"},
}

var wantIndexes = map[string][]string{
	"users":       {"idx_users_email", "idx_users_owner"},
	"invitations": {"idx_invitations_token", "idx_invitations_person"},
	"jobs":        {"idx_jobs_claim", "idx_jobs_pending_unique"},
}

func TestFreshDatabaseHasEveryCollectionFieldAndIndex(t *testing.T) {
	app := testutil.NewApp(t)

	for name, fields := range wantFields {
		col, err := app.FindCollectionByNameOrId(name)
		if err != nil {
			t.Errorf("collection %s missing: %v", name, err)
			continue
		}
		for _, f := range fields {
			if col.Fields.GetByName(f) == nil {
				t.Errorf("%s.%s missing", name, f)
			}
		}
	}
	for table, names := range wantIndexes {
		have := sqliteNames(t, app, "index", table)
		for _, idx := range names {
			if !have[idx] {
				t.Errorf("index %s on %s missing", idx, table)
			}
		}
	}
	var n int
	if err := app.DB().NewQuery("SELECT COUNT(*) FROM sqlite_master WHERE name = 'rate_limits'").Row(&n); err != nil || n != 1 {
		t.Errorf("table rate_limits missing (%v)", err)
	}
}

func TestPeopleMayHaveNoEmailAndHuesAreTheTen(t *testing.T) {
	app := testutil.NewApp(t)
	users, _ := app.FindCollectionByNameOrId("users")

	if f := users.Fields.GetByName(core.FieldNameEmail).(*core.EmailField); f.Required {
		t.Error("kids and helpers have no e-mail: users.email must not be required")
	}
	hue := users.Fields.GetByName("hue").(*core.SelectField)
	if len(hue.Values) != 10 {
		t.Errorf("%d hues, want ten", len(hue.Values))
	}
	for _, v := range hue.Values {
		if v == "coral" {
			t.Error("coral is never a person's color")
		}
	}
	if role := users.Fields.GetByName("role").(*core.SelectField); len(role.Values) != 2 {
		t.Errorf("roles = %v", role.Values)
	}

	// Two people without an e-mail must both save, and one e-mail is one person whatever its case.
	testutil.CreatePerson(t, app, testutil.Person{Name: "Nina", Role: "kid"})
	testutil.CreatePerson(t, app, testutil.Person{Name: "Tim", Role: "kid"})
	testutil.CreateAdult(t, app, "same@example.com")
	dup := core.NewRecord(users)
	dup.Set("name", "Twin")
	dup.Set("role", "adult")
	dup.Set("hue", "red")
	dup.SetEmail("SAME@example.com")
	dup.SetPassword(testutil.Password)
	if err := app.Save(dup); err == nil {
		t.Error("an e-mail address that differs only in case must be refused")
	}
}

func TestClientsCannotWriteUsersOrReachTheHouseholdCollections(t *testing.T) {
	app := testutil.NewApp(t)
	users, _ := app.FindCollectionByNameOrId("users")
	if users.CreateRule != nil || users.UpdateRule != nil || users.DeleteRule != nil {
		t.Error("users must be written only by the household endpoints")
	}
	for _, name := range []string{"household", "invitations", "jobs"} {
		col, _ := app.FindCollectionByNameOrId(name)
		if col.ListRule != nil || col.ViewRule != nil || col.CreateRule != nil || col.UpdateRule != nil || col.DeleteRule != nil {
			t.Errorf("%s must have no client rules", name)
		}
	}
}

func TestOnlyOnePendingJobPerTypeAndTarget(t *testing.T) {
	app := testutil.NewApp(t)
	jobs, _ := app.FindCollectionByNameOrId("jobs")
	save := func() error {
		r := core.NewRecord(jobs)
		r.Set("type", "x")
		r.Set("target", "t")
		r.Set("state", "pending")
		return app.Save(r)
	}
	if err := save(); err != nil {
		t.Fatal(err)
	}
	if err := save(); err == nil {
		t.Error("a second pending job with the same type and target must be refused")
	}
}

// Running every migration a second time must change neither the schema nor the data.
func TestMigrationsAreIdempotent(t *testing.T) {
	app := testutil.NewApp(t)
	before := schemaSnapshot(t, app)

	testutil.CreateHousehold(t, app)
	testutil.CreateAdmin(t, app, "keep@example.com")

	res, err := app.DB().NewQuery("DELETE FROM _migrations WHERE file LIKE '00%.go'").Execute()
	if err != nil {
		t.Fatal(err)
	}
	if n, _ := res.RowsAffected(); n != 3 {
		t.Fatalf("expected the three Harbour migrations to be recorded as applied, %d rows removed", n)
	}
	if err := app.RunAllMigrations(); err != nil {
		t.Fatalf("second run failed: %v", err)
	}
	if after := schemaSnapshot(t, app); !equal(before, after) {
		t.Fatalf("schema changed on re-run:\nbefore: %v\nafter:  %v", before, after)
	}
	if _, err := app.FindAuthRecordByEmail("users", "keep@example.com"); err != nil {
		t.Fatalf("data lost on re-run: %v", err)
	}
}

// Each exported Run function is safe to call on its own, twice in a row.
func TestEachMigrationRunsTwice(t *testing.T) {
	app := testutil.NewApp(t)
	before := schemaSnapshot(t, app)
	for name, run := range map[string]func(core.App) error{
		"household": migrations.RunHousehold, "jobs": migrations.RunJobs, "rate_limits": migrations.RunRateLimits,
	} {
		for i := 0; i < 2; i++ {
			if err := run(app); err != nil {
				t.Fatalf("%s, run %d: %v", name, i+1, err)
			}
		}
	}
	if after := schemaSnapshot(t, app); !equal(before, after) {
		t.Fatalf("schema changed:\nbefore: %v\nafter:  %v", before, after)
	}
}

// sqliteNames returns the names of sqlite_master objects of kind on table.
func sqliteNames(t testing.TB, app core.App, kind, table string) map[string]bool {
	t.Helper()
	var rows []struct {
		Name string `db:"name"`
	}
	err := app.DB().NewQuery("SELECT name FROM sqlite_master WHERE type = {:k} AND tbl_name = {:t}").
		Bind(dbx.Params{"k": kind, "t": table}).All(&rows)
	if err != nil {
		t.Fatal(err)
	}
	out := map[string]bool{}
	for _, r := range rows {
		out[r.Name] = true
	}
	return out
}

// schemaSnapshot is every table, index, trigger and view definition, sorted.
func schemaSnapshot(t testing.TB, app core.App) []string {
	t.Helper()
	var rows []struct {
		SQL string `db:"sql"`
	}
	if err := app.DB().NewQuery("SELECT COALESCE(sql, name) AS sql FROM sqlite_master WHERE name NOT LIKE '\\_%' ESCAPE '\\' AND name NOT LIKE 'sqlite_%'").All(&rows); err != nil {
		t.Fatal(err)
	}
	out := make([]string, len(rows))
	for i, r := range rows {
		out[i] = r.SQL
	}
	sort.Strings(out)
	return out
}

func equal(a, b []string) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}
