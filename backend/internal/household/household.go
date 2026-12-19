// @file household.go
// @description The household row and its people: roles, hues, the person shape of docs/api/household.md, and the functions that create them.
// Used by: internal/server (config, routes), internal/seed, internal/jobs, every handler through Require.
//
// One household per server. People are PocketBase `users` records; a person without an e-mail address cannot
// sign in and has a random password nobody knows. The functions here take a core.App, so callers can run them inside a
// transaction (Setup does).
package household

import (
	"database/sql"
	"errors"
	"fmt"
	"net/mail"
	"slices"
	"sort"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	validation "ganigeorgiev.com/pocketbase/ozzo-validation/v4"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
	"ganigeorgiev.com/pocketbase/pocketbase/tools/router"

	"harbour/migrations"

	// The IANA zone database travels with the binary, so time zones validate on images without one.
	_ "time/tzdata"
)

// Role is what a person is in the household: an adult signs in (an admin, or a member when the admin flag is off),
// a kid is a profile that never signs in.
type Role string

// The two roles. Only adults can be admins and only adults can sign in.
const (
	RoleAdult Role = "adult"
	RoleKid   Role = "kid"
)

func (r Role) valid() bool { return slices.Contains(migrations.PersonRoles, string(r)) }

// MinPasswordLength is the shortest password setup and invitations accept.
const MinPasswordLength = 10

// hueOrder is the order new people get a color in: the first person is blue, then the rest of the palette follows.
var hueOrder = func() []string {
	i := slices.Index(migrations.Hues, "blue")
	return append(slices.Clone(migrations.Hues[i:]), migrations.Hues[:i]...)
}()

// NextHue returns the first hue in hueOrder that fewer people use than any before it: the first untaken one, and once
// all ten are taken, the one that has been shared least.
func NextHue(used map[string]int) string {
	best := hueOrder[0]
	for _, h := range hueOrder {
		if used[h] < used[best] {
			best = h
		}
	}
	return best
}

// Person is the shape of a person in the API.
type Person struct {
	ID      string `json:"id"`
	Name    string `json:"name"`
	Initial string `json:"initial"`
	Hue     string `json:"hue"`
	Role    Role   `json:"role"`
	Admin   bool   `json:"admin"`
	// Owner is the first admin (owner.go), who stays an adult admin and cannot be removed.
	Owner       bool   `json:"owner"`
	Email       string `json:"email"`
	HasSignIn   bool   `json:"hasSignIn"`
	BirthDate   string `json:"birthDate"`
	SchoolGroup string `json:"schoolGroup"`
	// QuickActions is the person's own choice of row actions (quickactions.go), only in their own entry and only once
	// they have chosen; without it the app shows its defaults.
	QuickActions *QuickActions `json:"quickActions,omitempty"`

	rec *core.Record
}

// Record is the person's `users` record.
func (p *Person) Record() *core.Record { return p.rec }

// personView shapes a record for a viewer. The e-mail address is shown to adults and to the person themself.
func personView(rec, viewer *core.Record) Person {
	p := Person{
		ID: rec.Id, Name: rec.GetString("name"), Initial: rec.GetString("initial"), Hue: rec.GetString("hue"),
		Role: Role(rec.GetString("role")), Admin: rec.GetBool("admin"), Owner: rec.GetBool("owner"), HasSignIn: rec.Email() != "",
		BirthDate: rec.GetString("birthDate"), SchoolGroup: rec.GetString("schoolGroup"), rec: rec,
	}
	if viewer != nil && (viewer.Id == rec.Id || viewer.GetString("role") == string(RoleAdult)) {
		p.Email = rec.Email()
	}
	if viewer != nil && viewer.Id == rec.Id {
		p.QuickActions = storedQuickActions(rec.GetString("quickActions"))
	}
	return p
}

// View is the shape of GET /api/household.
type View struct {
	ID       string `json:"id"`
	Name     string `json:"name"`
	TimeZone string `json:"timeZone"`
	// WeekStart is the household's first day of the week, "monday" or "sunday" (weekstart.go).
	WeekStart string   `json:"weekStart"`
	People    []Person `json:"people"`
}

// BuildView shapes the household and its (already sorted) people for a viewer.
func BuildView(h *core.Record, people []*core.Record, viewer *core.Record) View {
	v := View{ID: h.Id, Name: h.GetString("name"), TimeZone: h.GetString("timeZone"), WeekStart: WeekStartName(WeekStart(h)), People: make([]Person, 0, len(people))}
	for _, rec := range people {
		v.People = append(v.People, personView(rec, viewer))
	}
	return v
}

// ErrNoHousehold means the first run has not happened yet.
var ErrNoHousehold = errors.New("household: not set up")

// Get returns the household row, or ErrNoHousehold.
func Get(app core.App) (*core.Record, error) {
	h, err := app.FindFirstRecordByFilter("household", "id != ''")
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrNoHousehold
	}
	if err != nil {
		return nil, fmt.Errorf("find household: %w", err)
	}
	return h, nil
}

// NeedsSetup reports whether no household exists yet.
func NeedsSetup(app core.App) (bool, error) {
	if _, err := Get(app); err != nil {
		if errors.Is(err, ErrNoHousehold) {
			return true, nil
		}
		return false, err
	}
	return false, nil
}

// People returns everyone in the household: adults first, then kids by birth date (oldest first, unknown last); ties
// keep the order people were added in.
func People(app core.App) ([]*core.Record, error) {
	var recs []*core.Record
	// rowid keeps "the order they were added in" exact; created has millisecond resolution only.
	if err := app.RecordQuery("users").OrderBy("`users`.`rowid` ASC").All(&recs); err != nil {
		return nil, fmt.Errorf("list people: %w", err)
	}
	rank := func(r *core.Record) int {
		switch Role(r.GetString("role")) {
		case RoleAdult:
			return 0
		case RoleKid:
			return 1
		}
		return 2
	}
	sort.SliceStable(recs, func(i, j int) bool {
		a, b := recs[i], recs[j]
		if ra, rb := rank(a), rank(b); ra != rb {
			return ra < rb
		}
		if rank(a) == 1 {
			da, db := a.GetString("birthDate"), b.GetString("birthDate")
			if (da == "") != (db == "") {
				return da != ""
			}
			return da < db
		}
		return false
	})
	return recs, nil
}

// Load reads the household and its people for a viewer.
func Load(app core.App, viewer *core.Record) (View, error) {
	h, err := Get(app)
	if err != nil {
		return View{}, err
	}
	people, err := People(app)
	if err != nil {
		return View{}, err
	}
	return BuildView(h, people, viewer), nil
}

// NewPerson describes a person to add. Empty Hue and Initial are filled in; empty Email means no sign-in.
type NewPerson struct {
	Name        string
	Initial     string
	Hue         string
	Role        Role
	Admin       bool
	BirthDate   string
	SchoolGroup string
	Email       string
	Password    string
	// YardSub links the person to Yard's person (set only by the suite push and sign-in). Such a person is never
	// made the owner by being first: only Owner does that.
	YardSub string
	Owner   bool
	// OfferOnboarding marks an adult who gets a sign-in here as not having started onboarding (offerOnboarding).
	OfferOnboarding bool
}

// AddPerson validates and saves a person. Validation problems come back as *router.ApiError (400), so a handler can
// return them as they are.
func AddPerson(app core.App, in NewPerson) (*core.Record, error) {
	in.Name = strings.TrimSpace(in.Name)
	if err := checkName(in.Name); err != nil {
		return nil, err
	}
	if !in.Role.valid() {
		return nil, fieldError("role", "Role must be adult or kid.")
	}
	if in.Admin && in.Role != RoleAdult {
		return nil, fieldError("role", "Only adults can be admins.")
	}
	if in.Role == RoleKid && in.Email != "" {
		return nil, fieldError("email", "A kid does not sign in.")
	}
	if in.Hue != "" && !slices.Contains(migrations.Hues, in.Hue) {
		return nil, fieldError("hue", "Unknown hue.")
	}
	if err := checkBirthDate(in.BirthDate); err != nil {
		return nil, err
	}
	initial, err := cleanInitial(in.Initial, in.Name)
	if err != nil {
		return nil, err
	}
	if in.Hue == "" {
		used, err := hueCounts(app)
		if err != nil {
			return nil, err
		}
		in.Hue = NextHue(used)
	}

	users, err := app.FindCollectionByNameOrId("users")
	if err != nil {
		return nil, fmt.Errorf("find users collection: %w", err)
	}
	rec := core.NewRecord(users)
	rec.Set("name", in.Name)
	rec.Set("initial", initial)
	rec.Set("hue", in.Hue)
	rec.Set("role", string(in.Role))
	rec.Set("admin", in.Admin)
	rec.Set("birthDate", in.BirthDate)
	rec.Set("schoolGroup", strings.TrimSpace(in.SchoolGroup))
	if in.Email != "" {
		rec.SetEmail(in.Email)
		rec.SetPassword(in.Password)
		rec.SetVerified(true)
	} else {
		rec.SetRandomPassword()
	}
	if in.YardSub != "" {
		rec.Set("yardSub", in.YardSub)
	}
	rec.Set("owner", in.Owner)
	if in.OfferOnboarding {
		offerOnboarding(rec)
	}
	if err := app.Save(rec); err != nil {
		return nil, saveError("add person", err)
	}
	return rec, nil
}

// hueCounts counts how many people use each hue.
func hueCounts(app core.App) (map[string]int, error) {
	var rows []struct {
		Hue string `db:"hue"`
		N   int    `db:"n"`
	}
	if err := app.DB().NewQuery("SELECT hue, COUNT(*) AS n FROM users GROUP BY hue").All(&rows); err != nil {
		return nil, fmt.Errorf("count hues: %w", err)
	}
	used := map[string]int{}
	for _, r := range rows {
		used[r.Hue] = r.N
	}
	return used, nil
}

// adminCount is how many people are admins.
func adminCount(app core.App) (int, error) {
	var n int
	if err := app.DB().NewQuery("SELECT COUNT(*) FROM users WHERE admin = 1").Row(&n); err != nil {
		return 0, fmt.Errorf("count admins: %w", err)
	}
	return n, nil
}

// CreateHousehold saves the one household row.
func CreateHousehold(app core.App, name, timeZone string) (*core.Record, error) {
	name = strings.TrimSpace(name)
	if err := checkName(name); err != nil {
		return nil, err
	}
	if err := checkTimeZone(timeZone); err != nil {
		return nil, err
	}
	col, err := app.FindCollectionByNameOrId("household")
	if err != nil {
		return nil, fmt.Errorf("find household collection: %w", err)
	}
	h := core.NewRecord(col)
	h.Set("name", name)
	h.Set("timeZone", timeZone)
	if err := app.Save(h); err != nil {
		return nil, saveError("create household", err)
	}
	return h, nil
}

// --- validation ---

// The checks below name their field (data.<field>, as PocketBase names a field it refuses) so a form can mark it; the key is the body's own (name, timeZone, email, password…).

// saveError turns a PocketBase validation failure into a 400 and leaves anything else as a wrapped error.
func saveError(what string, err error) error {
	var verrs validation.Errors
	if errors.As(err, &verrs) {
		return router.NewBadRequestError("Invalid values: "+err.Error(), verrs)
	}
	return fmt.Errorf("%s: %w", what, err)
}

func checkName(name string) error {
	if n := utf8.RuneCountInString(name); n < 1 || n > 100 {
		return fieldError("name", "Name is required (up to 100 characters).")
	}
	return nil
}

func checkTimeZone(zone string) error {
	if zone == "" || zone == "Local" {
		return fieldError("timeZone", "timeZone must be an IANA time zone such as Europe/Amsterdam.")
	}
	if _, err := time.LoadLocation(zone); err != nil {
		return fieldError("timeZone", "timeZone must be an IANA time zone such as Europe/Amsterdam.")
	}
	return nil
}

func checkBirthDate(s string) error {
	if s == "" {
		return nil
	}
	if _, err := time.Parse("2006-01-02", s); err != nil {
		return fieldError("birthDate", "birthDate must be YYYY-MM-DD.")
	}
	return nil
}

// defaultInitial is the first letter of the name, upper case.
func defaultInitial(name string) string {
	r, _ := utf8.DecodeRuneInString(strings.TrimSpace(name))
	if r == utf8.RuneError {
		return ""
	}
	return string(unicode.ToUpper(r))
}

// cleanInitial returns the initial to store: the one given (trimmed, up to four letters) or the name's first letter.
func cleanInitial(initial, name string) (string, error) {
	initial = strings.TrimSpace(initial)
	if initial == "" {
		return defaultInitial(name), nil
	}
	if utf8.RuneCountInString(initial) > 4 {
		return "", fieldError("initial", "Initial can be at most four characters.")
	}
	return initial, nil
}

// checkEmail accepts a plain address ("a@b.org"), not "Name <a@b.org>".
func checkEmail(email string) error {
	addr, err := mail.ParseAddress(email)
	if err != nil || addr.Address != email {
		return fieldError("email", "Enter a valid e-mail address.")
	}
	return nil
}

func checkPassword(password string) error {
	if utf8.RuneCountInString(password) < MinPasswordLength {
		return fieldError("password", fmt.Sprintf("The password needs at least %d characters.", MinPasswordLength))
	}
	if len(password) > 71 {
		return fieldError("password", "The password can be at most 71 bytes long.")
	}
	return nil
}

// recordByID finds a person, or answers 404.
func recordByID(app core.App, id string) (*core.Record, error) {
	rec, err := app.FindRecordById("users", id)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, router.NewNotFoundError("Person not found.", nil)
	}
	if err != nil {
		return nil, fmt.Errorf("find person %s: %w", id, err)
	}
	return rec, nil
}

// findByEmail finds a person by e-mail address, ignoring case.
func findByEmail(app core.App, email string) (*core.Record, error) {
	rec, err := app.FindAuthRecordByEmail("users", email)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("find person by e-mail: %w", err)
	}
	return rec, nil
}

// DefaultInitial is the initial a person gets from their name (the suite push keeps it in step with a renamed person).
func DefaultInitial(name string) string { return defaultInitial(name) }
