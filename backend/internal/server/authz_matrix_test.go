// @file authz_matrix_test.go
// @description The endpoint authorization matrix: every route of the assembled router against anonymous, kid, adult and admin callers (a kid has no sign-in, so its token is minted: what a stale one would do). A route with no row in the table fails the test, so a new endpoint cannot ship without a decision.
// Used by: make check (go test ./internal/server).
//
// Each route has one policy (below). The test builds a household with an admin, an adult, a kid and a person
// without a sign-in, then calls the route as each of them with valid ids in the path. "Allowed" means the answer is not
// 401 or 403 (a 400 for the empty body is fine: authorization comes first); "denied" means 401 for no credentials and
// 403 for a signed-in caller, or 404 where the route hides the existence of the item. A superuser is not a person: it
// is refused by every route that needs one. There are no workspaces yet.
package server

import (
	"fmt"
	"net/http"
	"sort"
	"strings"
	"testing"

	"ganigeorgiev.com/pocketbase/pocketbase/core"
	"ganigeorgiev.com/pocketbase/pocketbase/tests"
	"ganigeorgiev.com/pocketbase/pocketbase/tools/router"

	"harbour/internal/config"
	"harbour/internal/testutil"
)

type policy int

const (
	// public: anybody, signed in or not (health, config, first run, invitations, sign-in flows, the app shell).
	public policy = iota
	// closed: the feature is not enabled on the users collection, so every caller is refused (OAuth2, one-time passwords and the password reset by mail, which answers 404).
	closed
	// authed: PocketBase's own routes for any signed-in account (a person or a superuser); anonymous gets 401.
	authed
	// user: any signed-in person, whatever the role. The handler may narrow it by what it finds (a job is its owner's).
	user
	// admin: an adult with the admin flag.
	admin
	// selfOrAdmin: an admin, or a person acting on themself with a limited set of fields. The matrix calls it for
	// somebody else, so only an admin gets through; the household tests cover the own-record case.
	selfOrAdmin
	// superuser: PocketBase's admin API; no person, whatever the role, gets in.
	superuser
	// rules: PocketBase's record API; the collection's access rules decide (migrations tests and household tests cover them).
	rules
	// deviceAuth: CalDAV and CardDAV (internal/dav) sign in with HTTP Basic and a device password, so a PocketBase token is refused with 401 whoever carries it.
	deviceAuth
	// adultOnly: an adult (admin or not). Kids get 403, anonymous 401, a superuser 403 (the family settings).
	adultOnly
	// adultOrKid: adults and kids. (Today and dish suggestions; the household's own members only).
	adultOrKid
	// adultAuthed: a signed-in adult (a token refresh): a kid never signs in, so a kid's token gets 403, anonymous 401. Not tried with a superuser.
	adultAuthed
)

func (p policy) String() string {
	return [...]string{"public", "closed", "authed", "user", "admin", "selfOrAdmin", "superuser", "rules", "deviceAuth", "adultOnly", "adultOrKid", "adultAuthed"}[p]
}

// matrix is the decision for every route. Add a row when a route is added; the test names the missing ones.
var matrix = map[routeKey]policy{
	// The app shell and probes.
	"/":                    public,
	"GET /{path...}":       public,
	"GET /_/extensions.js": superuser, // the admin UI is off unless HARBOUR_ALLOW_ADMIN_UI is set: 404 for everyone
	"GET /api/config":      public,
	"GET /api/health":      public,
	"GET /api/suite/apps":  user,
	"GET /api/suite/info":  public, // managed or not, and Yard's address
	// Yard's account contract. The matrix server is standalone, where all of these answer 404 (as if absent); the
	// managed answers (the push key, the id token) are tested in suite_accounts_test.go.
	"POST /api/suite/signin":         closed,
	"GET /api/suite/roles":           closed,
	"GET /api/suite/people":          closed,
	"PUT /api/suite/people/{sub}":    closed,
	"DELETE /api/suite/people/{sub}": closed,
	"GET /api/suite/dbadmin":         closed,
	"PUT /api/suite/dbadmin":         closed,
	"DELETE /api/suite/dbadmin":      closed,
	"GET /api/suite/config":          closed,
	"PUT /api/suite/config":          closed,
	"GET /api/oauth2-redirect":       public,
	"POST /api/oauth2-redirect":      public,
	"GET /api/realtime":              public, // the stream opens anonymously; custom topics reach signed-in people only (internal/realtime tests)
	"POST /api/realtime":             public,

	// First run, the household, people and invitations (internal/household).
	"GET /api/setup":                             public, // {"needsSetup"}
	"POST /api/setup":                            public, // 409 once a household exists
	"GET /api/household":                         user,
	"PATCH /api/household":                       admin,
	"POST /api/household/people":                 admin,
	"PATCH /api/household/people/{id}":           selfOrAdmin,
	"DELETE /api/household/people/{id}":          admin,
	"POST /api/household/people/{id}/invitation": admin,
	"GET /api/invitations/{token}":               public, // the token is the credential
	"POST /api/invitations/{token}/accept":       public,
	"POST /api/setup/claim":                      public, // 404 without HARBOUR_SETUP_TOKEN; the token header is the credential
	"GET /api/claim/{token}":                     public, // the one-hour link is the credential
	"POST /api/claim/{token}/accept":             public,
	"GET /api/jobs/{id}":                         user, // the job's owner and admins; others get 404 (internal/jobs tests)

	// Calendar and contacts (internal/calendar, internal/contacts): any signed-in person; the handler narrows by role and visibility.
	"DELETE /api/calendar/collections/{id}":     user,
	"DELETE /api/calendar/events/{id}":          user,
	"DELETE /api/contacts/cards/{id}":           user,
	"DELETE /api/contacts/folders/{id}":         user,
	"GET /api/calendar/birthdays":               user,
	"GET /api/calendar/collections":             user,
	"GET /api/calendar/free":                    user,
	"POST /api/calendar/objects/{id}/duplicate": user,
	"POST /api/calendar/import/preview":         user,
	"POST /api/calendar/import":                 user,
	"POST /api/calendar/import/undo":            user,
	"GET /api/calendar/objects/{id}":            user,
	"GET /api/calendar/range":                   user,
	// Compass: anyone signed in reads whether the AI features are on; admins set it up.
	"GET /api/compass":                      user,
	"PATCH /api/compass":                    admin,
	"POST /api/compass/test":                admin,
	"GET /api/calendar/search":              user,
	"GET /api/calendar/status":              user,
	"GET /api/contacts/books":               user,
	"GET /api/contacts/cards/{id}":          user,
	"GET /api/contacts/cards/{id}/photo":    user,
	"GET /api/contacts/cards/{id}/with-us":  user,
	"GET /api/contacts/changes":             user,
	"GET /api/contacts/coming-up":           user,
	"GET /api/contacts/duplicates":          user,
	"GET /api/contacts/export":              user,
	"GET /api/contacts/me/card":             user,
	"PATCH /api/calendar/collections/{id}":  user,
	"PATCH /api/calendar/events/{id}":       user,
	"PATCH /api/contacts/cards/{id}":        user,
	"PATCH /api/contacts/folders/{id}":      user,
	"POST /api/calendar/collections":        user,
	"POST /api/calendar/events":             user,
	"POST /api/contacts/cards":              user,
	"POST /api/contacts/cards/{id}/move":    user,
	"POST /api/contacts/duplicates/dismiss": user,
	"POST /api/contacts/folders":            user,
	"POST /api/contacts/homes":              user,
	"POST /api/contacts/import":             user,
	"POST /api/contacts/merge":              user,
	"POST /api/contacts/parse":              user,

	// Recently deleted: any signed-in person; the handler narrows to events of calendars the caller may write, at Everything (others get 404).
	"GET /api/calendar/deleted": user, "POST /api/calendar/deleted/{id}/restore": user, "DELETE /api/calendar/deleted/{id}": user,
	"POST /api/calendar/events/{id}/restore": user,

	// Family space (internal/family): the dish suggestions for adults and kids, the settings for adults.
	"GET /api/family/dishes":     adultOrKid,
	"GET /api/family/settings":   adultOnly,
	"PATCH /api/family/settings": adultOnly,

	// The family home page (internal/family) is for adults and kids; a published calendar's address is public: the token decides, and an unknown token is a 404.
	"GET /api/home":                              adultOrKid,
	"GET /api/feed/{token}/calendar.ics":         public,
	"GET /api/calendar/collections/{id}/feed":    adultOrKid,
	"PUT /api/calendar/collections/{id}/feed":    adultOrKid,
	"DELETE /api/calendar/collections/{id}/feed": adultOrKid,

	// Mail accounts and address discovery (internal/mail): adults only; kids have no mail. The handler narrows by account (a personal account is its owner only, the Home mailbox every adult) and by admin for `home` and `lan`.
	"POST /api/mail/discover":                adultOnly,
	"GET /api/mail/accounts":                 adultOnly,
	"POST /api/mail/accounts":                adultOnly,
	"PATCH /api/mail/accounts/{id}":          adultOnly,
	"DELETE /api/mail/accounts/{id}":         adultOnly,
	"POST /api/mail/accounts/{id}/sync":      adultOnly,
	"GET /api/mail/accounts/{id}/identities": adultOnly,

	// Mail index (internal/mail): folders, trays, threads and their actions, search, rules, the cache and unknown senders. Adults only; the handler narrows to the account's people (404 otherwise), and the cache is for admins.
	"GET /api/mail/folders":                 adultOnly,
	"POST /api/mail/folders":                adultOnly,
	"PATCH /api/mail/folders/{id}":          adultOnly,
	"DELETE /api/mail/folders/{id}":         adultOnly,
	"GET /api/mail/folders/{id}/threads":    adultOnly,
	"POST /api/mail/folders/{id}/read-all":  adultOnly,
	"POST /api/mail/folders/{id}/empty":     adultOnly,
	"GET /api/mail/boxes/{box}":             adultOnly,
	"GET /api/mail/threads/{id}":            adultOnly,
	"POST /api/mail/threads/{id}/archive":   adultOnly,
	"POST /api/mail/threads/{id}/unarchive": adultOnly,
	"POST /api/mail/threads/{id}/move":      adultOnly,
	"POST /api/mail/threads/{id}/chip":      adultOnly,
	"POST /api/mail/threads/{id}/flags":     adultOnly,
	"POST /api/mail/threads/{id}/mute":      adultOnly,
	"POST /api/mail/threads/{id}/snooze":    adultOnly,
	"POST /api/mail/threads/bulk":           adultOnly,
	"GET /api/mail/reminders":               adultOnly,
	"POST /api/mail/reminders":              adultOnly,
	"DELETE /api/mail/reminders/{id}":       adultOnly,
	"POST /api/mail/threads/{id}/home":      adultOnly,
	"POST /api/mail/threads/{id}/home/undo": adultOnly,
	"POST /api/mail/threads/{id}/drift":     adultOnly,
	"POST /api/mail/findings/{id}/accept":   adultOnly,
	"POST /api/mail/findings/{id}/dismiss":  adultOnly,
	"POST /api/mail/findings/{id}/undo":     adultOnly,
	"POST /api/mail/findings/{id}/drift":    adultOnly,
	"GET /api/me/drift":                     adultOnly,
	"PUT /api/me/drift":                     adultOnly,
	"POST /api/mail/messages/flags":         adultOnly,
	"POST /api/mail/messages/move":          adultOnly,
	"POST /api/mail/messages/trash":         adultOnly,
	"GET /api/mail/search":                  adultOnly,
	"GET /api/mail/rules":                   adultOnly,
	"POST /api/mail/rules":                  adultOnly,
	"POST /api/mail/rules/order":            adultOnly,
	"PATCH /api/mail/rules/{id}":            adultOnly,
	"DELETE /api/mail/rules/{id}":           adultOnly,
	"POST /api/mail/rules/{id}/apply":       adultOnly,
	"POST /api/mail/threads/{id}/block":     adultOnly,
	"GET /api/mail/searches":                adultOnly,
	"POST /api/mail/searches":               adultOnly,
	"DELETE /api/mail/searches/{id}":        adultOnly,
	"GET /api/mail/replies":                 adultOnly,
	"POST /api/mail/replies":                adultOnly,
	"PATCH /api/mail/replies/{id}":          adultOnly,
	"DELETE /api/mail/replies/{id}":         adultOnly,
	"GET /api/mail/cache":                   admin,
	"DELETE /api/mail/cache":                admin,
	"GET /api/mail/senders/unknown":         adultOnly,
	// Reading (internal/mail): the body and attachments of a message are for adults who may read its conversation (404 otherwise); an allowance for a sender is the caller's own. The image proxy needs no sign-in: its signed, one-hour token is the credential and a forged one gets a blank PNG.
	"GET /api/mail/messages/{id}/body":               adultOnly,
	"GET /api/mail/messages/{id}/attachments/{part}": adultOnly,
	"POST /api/mail/messages/{id}/unsubscribe":       adultOnly,
	"PUT /api/mail/senders/{address}":                adultOnly,
	"GET /api/mail/img/{token}":                      public,
	"GET /api/mail/measure.js":                       public,
	// Sender logos: adults only, and only for an organisation that writes to one of the caller's accounts (404 otherwise).
	"GET /api/mail/logo/{domain}": adultOnly,
	// Compose (internal/mail): adults only; a draft and an outbox row are their writer's (another adult gets 404), recipients, From and free times are the caller's own view. The calendar's invitations route is for adults and narrows to events the caller may change.
	"POST /api/mail/drafts": adultOnly, "GET /api/mail/drafts": adultOnly, "GET /api/mail/drafts/{id}": adultOnly, "PUT /api/mail/drafts/{id}": adultOnly, "DELETE /api/mail/drafts/{id}": adultOnly, "PUT /api/mail/drafts/{id}/remind": adultOnly,
	"POST /api/mail/drafts/{id}/attachments": adultOnly, "GET /api/mail/drafts/{id}/attachments/{attachment}": adultOnly, "DELETE /api/mail/drafts/{id}/attachments/{attachment}": adultOnly,
	"POST /api/mail/drafts/{id}/send": adultOnly,
	"GET /api/mail/from":              adultOnly, "GET /api/mail/recipients": adultOnly, "GET /api/mail/free": adultOnly,
	"GET /api/mail/outbox": adultOnly, "DELETE /api/mail/outbox/{id}": adultOnly, "POST /api/mail/outbox/{id}/retry": adultOnly, "PATCH /api/mail/outbox/{id}": adultOnly,
	"POST /api/calendar/events/{id}/invitations": adultOnly,

	// Connectors (internal/connectors): adults only; the handler narrows to the owner (another adult sees the short form of a connector; an admin may also Disconnect) and to admins for the apps. The buoy's list and the onboarding progress are for any signed-in person.
	"GET /api/connectors": adultOnly, "GET /api/connectors/{id}": adultOnly, "PATCH /api/connectors/{id}": adultOnly, "DELETE /api/connectors/{id}": adultOnly,
	"POST /api/connectors/{id}/sync": adultOnly, "POST /api/connectors/{id}/move": adultOnly, "GET /api/connectors/{id}/history": adultOnly,
	"GET /api/connectors/apps": adultOnly, "PUT /api/connectors/apps": admin,
	"POST /api/connect/microsoft": adultOnly,
	// Google, iCloud and CalDAV sign-ins are for adults; the Google return address needs no sign-in (the flow's state is the proof).
	"POST /api/connect/google": adultOnly, "POST /api/connect/icloud": adultOnly, "POST /api/connect/caldav": adultOnly, "GET /api/connect/google/return": public,
	"POST /api/connect/ics": adultOnly, "GET /api/connect/flows/{id}": adultOnly, "DELETE /api/connect/flows/{id}": adultOnly,
	"GET /api/sources/status":    user,
	"PUT /api/me/onboarding":     user,
	"POST /api/account/password": user, "POST /api/account/sign-out-everywhere": user,
	// Signed-in browsers (internal/sessions): the caller's own sessions; another person's is a 404.
	"GET /api/account/sessions": user, "DELETE /api/account/sessions/{id}": user, "POST /api/account/sign-out": user,
	// Backups (internal/backup): admins list and make them; download links, removal and the schedule are the owner's (the matrix's admin is the owner; internal/backup tests refuse another admin). The download needs no sign-in: its one-time token is the credential.
	"GET /api/server/backups": admin, "POST /api/server/backups": admin, "DELETE /api/server/backups/{key}": admin,
	"POST /api/server/backups/{key}/link": admin, "PUT /api/server/backups/schedule": admin,
	"GET /api/server/backup-files/{token}": public,

	// Care (internal/care): places, the plan, the week, asks, sick days and helpers. Adults write; kids read the week, the day and the places (redacted to their own care); contacts have no sign-in. The answers by e-mailed link need no sign-in: the token is the credential.
	"GET /api/care/contacts": adultOrKid,
	"GET /api/care/settings": adultOnly, "PUT /api/care/settings": adultOnly,
	"GET /api/care/places": adultOrKid, "POST /api/care/places": adultOnly, "PATCH /api/care/places/{id}": adultOnly, "DELETE /api/care/places/{id}": adultOnly, "GET /api/care/places/{id}/closed": adultOnly,
	"POST /api/care/closures": adultOnly, "DELETE /api/care/closures/{id}": adultOnly,
	"GET /api/care/plan": adultOnly, "POST /api/care/rules": adultOnly, "PATCH /api/care/rules/{id}": adultOnly, "DELETE /api/care/rules/{id}": adultOnly,
	"PATCH /api/care/series/{series}": adultOnly, "PUT /api/care/series/{series}": adultOnly, "DELETE /api/care/series/{series}": adultOnly, "POST /api/care/preview": adultOnly,
	"GET /api/care/week": adultOrKid, "GET /api/care/day": adultOrKid,
	"POST /api/care/overrides": adultOnly, "DELETE /api/care/overrides/{id}": adultOnly, "POST /api/care/swap": adultOnly,
	"PATCH /api/care/handoffs": adultOnly, "POST /api/care/handoffs": adultOnly, "DELETE /api/care/handoffs/{id}": adultOnly,
	"POST /api/care/handoffs/done": adultOnly, "DELETE /api/care/handoffs/done": adultOnly,
	"GET /api/care/sick": adultOnly, "POST /api/care/sick": adultOnly,
	"POST /api/care/away": adultOnly, "DELETE /api/care/away/{id}": adultOnly,
	"GET /api/care/asks": adultOnly, "POST /api/care/asks": adultOnly, "DELETE /api/care/asks/{id}": adultOnly,
	"GET /api/care/answers/{token}": public, "POST /api/care/answers/{token}": public,

	// Push (internal/push): the key and a person's own subscriptions; only adults have notifications: a kid has no device.
	"GET /api/push/key": adultOnly, "GET /api/push/subscriptions": adultOnly, "POST /api/push/subscriptions": adultOnly, "PATCH /api/push/subscriptions/{id}": adultOnly, "DELETE /api/push/subscriptions/{id}": adultOnly,

	// Device passwords and visibility rules (internal/devices, internal/visibility): per person, so any signed-in person is let in and the handler narrows by owner.
	"GET /api/devices":                     user,
	"POST /api/devices":                    adultOnly,
	"PATCH /api/devices/{id}":              user, // the owner, or an admin; others get 404
	"DELETE /api/devices/{id}":             user,
	"GET /api/household/devices":           admin,
	"GET /api/devices/setup/{token}":       public, // the one-time token is the credential
	"GET /api/visibility/collections/{id}": user,   // the owner (an adult for the family space); others get 404 or 403
	"PUT /api/visibility/collections/{id}": user,
	"GET /api/visibility/defaults":         user,
	"PUT /api/visibility/defaults":         user,
	"GET /api/visibility/preview":          user,

	// CalDAV and CardDAV (internal/dav): HTTP Basic with a device password. OPTIONS and the well-known redirects need no credentials.
	"PROPFIND /{$}":                   deviceAuth,
	"OPTIONS /dav/{path...}":          public,
	"OPTIONS /.well-known/caldav":     public,
	"OPTIONS /.well-known/carddav":    public,
	"GET /dav/{path...}":              deviceAuth,
	"GET /.well-known/caldav":         public,
	"GET /.well-known/carddav":        public,
	"HEAD /dav/{path...}":             deviceAuth,
	"HEAD /.well-known/caldav":        public,
	"HEAD /.well-known/carddav":       public,
	"PUT /dav/{path...}":              deviceAuth,
	"PUT /.well-known/caldav":         public,
	"PUT /.well-known/carddav":        public,
	"DELETE /dav/{path...}":           deviceAuth,
	"DELETE /.well-known/caldav":      public,
	"DELETE /.well-known/carddav":     public,
	"PROPFIND /dav/{path...}":         deviceAuth,
	"PROPFIND /.well-known/caldav":    public,
	"PROPFIND /.well-known/carddav":   public,
	"PROPPATCH /dav/{path...}":        deviceAuth,
	"PROPPATCH /.well-known/caldav":   public,
	"PROPPATCH /.well-known/carddav":  public,
	"REPORT /dav/{path...}":           deviceAuth,
	"REPORT /.well-known/caldav":      public,
	"REPORT /.well-known/carddav":     public,
	"MKCALENDAR /dav/{path...}":       deviceAuth,
	"MKCALENDAR /.well-known/caldav":  public,
	"MKCALENDAR /.well-known/carddav": public,
	"MKCOL /dav/{path...}":            deviceAuth,
	"MKCOL /.well-known/caldav":       public,
	"MKCOL /.well-known/carddav":      public,
	"MOVE /dav/{path...}":             deviceAuth,
	"MOVE /.well-known/caldav":        public,
	"MOVE /.well-known/carddav":       public,
	"COPY /dav/{path...}":             deviceAuth,
	"COPY /.well-known/caldav":        public,
	"COPY /.well-known/carddav":       public,
	"LOCK /dav/{path...}":             deviceAuth,
	"LOCK /.well-known/caldav":        public,
	"LOCK /.well-known/carddav":       public,
	"UNLOCK /dav/{path...}":           deviceAuth,
	"UNLOCK /.well-known/caldav":      public,
	"UNLOCK /.well-known/carddav":     public,
	"POST /dav/{path...}":             deviceAuth,
	"POST /.well-known/caldav":        public,
	"POST /.well-known/carddav":       public,

	// Sign-in flows of PocketBase's auth collections.
	"GET /api/collections/{collection}/auth-methods":            public,
	"POST /api/collections/{collection}/auth-with-oauth2":       closed,
	"POST /api/collections/{collection}/auth-with-otp":          closed,
	"POST /api/collections/{collection}/auth-with-password":     public,
	"POST /api/collections/{collection}/confirm-email-change":   public,
	"POST /api/collections/{collection}/confirm-password-reset": closed,
	"POST /api/collections/{collection}/confirm-verification":   public,
	"POST /api/collections/{collection}/request-otp":            closed,
	"POST /api/collections/{collection}/request-password-reset": closed,
	"POST /api/collections/{collection}/request-verification":   public,
	"POST /api/collections/{collection}/auth-refresh":           adultAuthed,
	"POST /api/collections/{collection}/request-email-change":   authed,

	// PocketBase's record API: the collection rules decide.
	"GET /api/collections/{collection}/records":         rules,
	"GET /api/collections/{collection}/records/{id}":    rules,
	"POST /api/collections/{collection}/records":        rules,
	"PATCH /api/collections/{collection}/records/{id}":  rules,
	"DELETE /api/collections/{collection}/records/{id}": rules,
	"POST /api/batch":       rules,
	"POST /api/files/token": authed, // a short-lived token for protected file URLs
	"GET /api/files/{collection}/{recordId}/{filename}": rules,

	// PocketBase's admin API.
	"DELETE /api/backups/{key}":                           superuser,
	"GET /api/backups":                                    superuser,
	"GET /api/backups/{key}":                              superuser,
	"POST /api/backups":                                   superuser,
	"POST /api/backups/upload":                            superuser,
	"POST /api/backups/{key}/restore":                     superuser,
	"DELETE /api/collections/{collection}":                superuser,
	"DELETE /api/collections/{collection}/truncate":       superuser,
	"GET /api/collections":                                superuser,
	"GET /api/collections/meta/oauth2-providers":          superuser,
	"GET /api/collections/meta/scaffolds":                 superuser,
	"GET /api/collections/{collection}":                   superuser,
	"PATCH /api/collections/{collection}":                 superuser,
	"POST /api/collections":                               superuser,
	"POST /api/collections/meta/dry-run-view":             superuser,
	"POST /api/collections/{collection}/impersonate/{id}": superuser,
	"PUT /api/collections/import":                         superuser,
	"GET /api/crons":                                      superuser,
	"POST /api/crons/{id}":                                superuser,
	"DELETE /api/logs":                                    superuser,
	"GET /api/logs":                                       superuser,
	"GET /api/logs/stats":                                 superuser,
	"GET /api/logs/{id}":                                  superuser,
	"GET /api/settings":                                   superuser,
	"PATCH /api/settings":                                 superuser,
	"POST /api/settings/apple/generate-client-secret":     superuser,
	"POST /api/settings/test/email":                       superuser,
	"POST /api/settings/test/s3":                          superuser,
	"POST /api/sql":                                       superuser,
}

func policyOf(k routeKey) (policy, bool) {
	p, ok := matrix[k]
	return p, ok
}

// authzWorld is the fixture one request runs against.
type authzWorld struct {
	s                         *testutil.Server
	household                 *core.Record
	admin, adult, kid, target *core.Record
	tokens                    map[string]string
	job                       string
}

func (w *authzWorld) callAs(method, url, who, body string) (int, string) {
	rec := w.s.Do(testutil.Request{Method: method, URL: url, Token: w.tokens[who], Body: body})
	return rec.Code, rec.Body.String()
}

// reset recreates the fixtures a previous (allowed, possibly destructive) request may have removed.
func (w *authzWorld) reset(t *testing.T) {
	t.Helper()
	// A route may end the caller's sessions (sign out everywhere renews the token key): everybody gets a token that is valid now.
	for name, u := range map[string]*core.Record{"admin": w.admin, "adult": w.adult, "kid": w.kid} {
		if fresh, err := w.s.App.FindRecordById("users", u.Id); err == nil {
			w.tokens[name] = testutil.Token(t, fresh)
		}
	}
	if _, err := w.s.App.FindRecordById("users", w.target.Id); err != nil {
		w.target = testutil.CreatePerson(t, w.s.App, testutil.Person{Name: fmt.Sprintf("Pip %d", counter()), Role: "kid"})
	}
	if w.household.Id != "" {
		if _, err := w.s.App.FindRecordById("household", w.household.Id); err != nil {
			w.household = testutil.CreateHousehold(t, w.s.App)
		}
	}
}

var seq int

func counter() int { seq++; return seq }

// fill replaces the path parameters with ids that exist, so a refusal comes from authorization and not from a missing row.
func (w *authzWorld) fill(k routeKey) string {
	_, path, _ := strings.Cut(string(k), " ")
	if path == "" {
		path = string(k)
	}
	pick := func(param string) string {
		switch param {
		case "collection":
			if strings.Contains(path, "/auth") || strings.Contains(path, "request-") || strings.Contains(path, "confirm-") || strings.Contains(path, "impersonate") {
				return "users"
			}
			return "household"
		case "id":
			switch {
			case strings.HasPrefix(path, "/api/household/people/"):
				return w.target.Id
			case strings.HasPrefix(path, "/api/jobs/"):
				return w.job
			case strings.HasPrefix(path, "/api/collections/") && strings.Contains(path, "/records/"):
				return w.household.Id
			}
			return "unknownid0000000"
		}
		return "x"
	}
	path = strings.ReplaceAll(path, "{$}", "")
	out := path
	for {
		i := strings.Index(out, "{")
		if i < 0 {
			break
		}
		j := strings.Index(out[i:], "}") + i
		name := strings.TrimSuffix(out[i+1:j], "...")
		out = out[:i] + pick(name) + out[j+1:]
	}
	return out
}

func (w *authzWorld) body(method string) string {
	if method == http.MethodGet || method == http.MethodHead {
		return ""
	}
	return `{}`
}

// status classes
func isRefused(code int) bool { return code == http.StatusUnauthorized || code == http.StatusForbidden }

func TestEveryRouteHasAnAuthorizationDecision(t *testing.T) {
	var r *router.Router[*core.RequestEvent]
	_ = newTestServerWith(t, config.Config{}, func(app *tests.TestApp) { captureRouter(app, &r) })
	routes := listRoutes(r)
	seen := map[routeKey]bool{}
	var missing []string
	for _, k := range routes {
		seen[k] = true
		if _, ok := policyOf(k); !ok {
			missing = append(missing, string(k))
		}
	}
	if len(missing) > 0 {
		t.Errorf("routes without a row in the authorization matrix (add them to authz_matrix_test.go):\n  %s", strings.Join(missing, "\n  "))
	}
	var stale []string
	for k := range matrix {
		if !seen[k] {
			stale = append(stale, string(k))
		}
	}
	sort.Strings(stale)
	if len(stale) > 0 {
		t.Errorf("rows for routes that no longer exist:\n  %s", strings.Join(stale, "\n  "))
	}
}

func TestAuthorizationMatrix(t *testing.T) {
	var r *router.Router[*core.RequestEvent]
	s := newTestServerWith(t, config.Config{}, func(app *tests.TestApp) { captureRouter(app, &r) })
	w := &authzWorld{s: s, tokens: map[string]string{}}
	w.household = testutil.CreateHousehold(t, s.App)
	w.admin = testutil.CreateAdmin(t, s.App, "admin@example.com")
	w.adult = testutil.CreateAdult(t, s.App, "adult@example.com")
	w.kid = testutil.CreateKid(t, s.App, "kid@example.com")
	w.target = testutil.CreatePerson(t, s.App, testutil.Person{Name: "Pip", Role: "kid"})
	for name, u := range map[string]*core.Record{"admin": w.admin, "adult": w.adult, "kid": w.kid} {
		w.tokens[name] = testutil.Token(t, u)
	}
	w.tokens["superuser"] = testutil.Token(t, newSuperuser(t, s.App))
	w.tokens["anonymous"] = ""
	// A job that belongs to the adult: the owner and admins follow it, the others do not.
	jobs, _ := s.App.FindCollectionByNameOrId("jobs")
	job := core.NewRecord(jobs)
	job.Set("type", "matrix")
	job.Set("target", "t")
	job.Set("state", "pending")
	job.Set("owner", w.adult.Id)
	if err := s.App.Save(job); err != nil {
		t.Fatal(err)
	}
	w.job = job.Id

	for _, k := range listRoutes(r) {
		p, ok := policyOf(k)
		if !ok {
			continue // reported by TestEveryRouteHasAnAuthorizationDecision
		}
		method, _, _ := strings.Cut(string(k), " ")
		if method == string(k) || method == "" {
			method = http.MethodGet
		}
		if k == "GET /api/realtime" {
			continue // a server-sent event stream never ends; its topics are authorized in internal/realtime
		}
		t.Run(string(k), func(t *testing.T) {
			// Callers from the least to the most privileged, so a destructive route runs as the admin last.
			viewers := []string{"anonymous", "kid", "adult", "admin"}
			if p == user || p == admin || p == selfOrAdmin || p == adultOnly || p == adultOrKid {
				viewers = append([]string{"superuser"}, viewers...) // a superuser is not a person
			}
			for _, who := range viewers {
				w.reset(t)
				url := w.fill(k)
				code, body := w.callAs(method, url, who, w.body(method))
				if msg := judge(p, who, code, body); msg != "" {
					t.Errorf("%s %s as %s: %d (%s) %s", method, url, who, code, msg, truncate(body))
				}
			}
		})
	}
}

// judge says what is wrong with an answer, or "" when it is as the policy demands.
func judge(p policy, who string, code int, body string) string {
	refused := isRefused(code)
	switch p {
	case public:
		if refused || code >= 500 {
			return "a public route refused or failed"
		}
	case deviceAuth:
		if code != http.StatusUnauthorized {
			return "a DAV route must answer 401 to anything but a device password"
		}
	case closed:
		if code < 400 {
			return "a disabled feature answered"
		}
		if code >= 500 {
			return "failed"
		}
	case rules:
		if who == "anonymous" && code < 300 && code != http.StatusNoContent && !strings.Contains(body, `"items":[]`) {
			return "anonymous got through the collection rules"
		}
		if code >= 500 {
			return "failed"
		}
	case authed:
		if who == "anonymous" && code != http.StatusUnauthorized {
			return "anonymous must get 401"
		}
		if who != "anonymous" && refused {
			return "a signed-in account was refused"
		}
	case user:
		switch {
		case who == "anonymous" && code != http.StatusUnauthorized:
			return "anonymous must get 401"
		case who == "superuser" && code != http.StatusForbidden:
			return "a superuser is not a person: must get 403"
		case who != "anonymous" && who != "superuser" && refused:
			return "a signed-in person was refused"
		}
	case adultOnly, adultOrKid, adultAuthed:
		allowed := map[string]bool{"adult": true, "admin": true, "kid": p == adultOrKid}
		switch {
		case who == "anonymous":
			if code != http.StatusUnauthorized {
				return "anonymous must get 401"
			}
		case allowed[who]:
			if refused {
				return "a member who may do this was refused"
			}
		default: // kid on an adults-only route, superuser
			if code != http.StatusForbidden {
				return "must be refused with 403"
			}
		}
	case superuser:
		if !refused && code != http.StatusNotFound {
			return "a non-superuser got through"
		}
	case admin, selfOrAdmin:
		switch {
		case who == "anonymous":
			if code != http.StatusUnauthorized {
				return "anonymous must get 401"
			}
		case who == "admin":
			if refused {
				return "an admin was refused"
			}
		default: // kid, adult without the admin flag, and a superuser
			if code != http.StatusForbidden {
				return "must be refused with 403"
			}
		}
	}
	if code >= 500 {
		return "failed"
	}
	return ""
}

func truncate(s string) string {
	if len(s) > 160 {
		return s[:160]
	}
	return s
}
