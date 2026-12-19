// @file sessions.go
// @description A person's push subscriptions end with their sessions: when the server renews their token key (Sign out everywhere, a password change, an e-mail change), every row of theirs in `push_subscriptions` is deleted, so no browser that was signed in as them keeps getting their notices.
// Used by: internal/server (wiring).
//
// A token key renewal makes every token the person had invalid, on every device. A subscription is a browser that
// was signed in as them; with the session gone nobody there is that person any more (a shared iPad, a lost phone),
// so their care asks and "New mail" notices (with sender and subject when they chose that) must stop reaching it.
// The device that changed the password subscribes itself again with its choices (frontend sync/browserPush.ts).
// The hook is on the users record, not in household's routes, so every way the key changes is covered and
// household does not depend on push.
package push

import (
	"fmt"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// RegisterHooks deletes a person's push subscriptions when their token key changes.
func RegisterHooks(app core.App) {
	app.OnRecordAfterUpdateSuccess("users").BindFunc(func(e *core.RecordEvent) error {
		if e.Record.TokenKey() != e.Record.Original().TokenKey() {
			if err := removeSubscriptionsOf(e.App, e.Record.Id); err != nil {
				e.App.Logger().Error("push: removing the subscriptions of a person whose sessions ended failed", "error", err.Error())
			}
		}
		return e.Next()
	})
}

// removeSubscriptionsOf deletes every push subscription of the person.
func removeSubscriptionsOf(app core.App, userID string) error {
	if _, err := app.DB().NewQuery("DELETE FROM push_subscriptions WHERE `user` = {:u}").Bind(dbx.Params{"u": userID}).Execute(); err != nil {
		return fmt.Errorf("delete push subscriptions of %s: %w", userID, err)
	}
	return nil
}
