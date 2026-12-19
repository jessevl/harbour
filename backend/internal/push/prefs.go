// @file prefs.go
// @description What a device chooses to be told: the notification groups (care, mail, reminder), the match of a notice with a subscription, and PATCH /api/push/subscriptions/{id} (kinds, mail accounts, preview, label) by the subscription's own person.
// Used by: send.go (Notify filters by wants), routes.go.
package push

import (
	"encoding/json"
	"fmt"
	"net/http"
	"slices"
	"strings"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
	"ganigeorgiev.com/pocketbase/pocketbase/tools/router"
)

// The groups a subscription can turn on. Care covers the kinds ask, answer, checkin and away.
const (
	GroupCare     = "care"
	GroupMail     = "mail"
	GroupReminder = "reminder"
)

// Group is the group a notification kind belongs to.
func Group(kind string) string {
	switch kind {
	case "mail":
		return GroupMail
	case "reminder":
		return GroupReminder
	}
	return GroupCare
}

// wants reports whether the subscription chose the group and, for mail, the account (an empty list means all).
func (sub Subscription) wants(group, account string) bool {
	if !slices.Contains(sub.Kinds, group) {
		return false
	}
	return group != GroupMail || account == "" || len(sub.Accounts) == 0 || slices.Contains(sub.Accounts, account)
}

type patchBody struct {
	Kinds        *[]string `json:"kinds"`
	MailAccounts *[]string `json:"mailAccounts"`
	Preview      *bool     `json:"preview"`
	Label        *string   `json:"label"`
}

func (s *Service) patchSubscription(e *core.RequestEvent) error {
	if _, err := member(e); err != nil {
		return err
	}
	sub, err := s.subscriptionByID(e.Request.PathValue("id"))
	if err != nil || sub.User != e.Auth.Id {
		return router.NewNotFoundError("That subscription does not exist.", nil)
	}
	var b patchBody
	if err := e.BindBody(&b); err != nil {
		return router.NewBadRequestError("The change must be JSON.", nil)
	}
	if b.Kinds != nil {
		for _, k := range *b.Kinds {
			if k != GroupCare && k != GroupMail && k != GroupReminder {
				return router.NewBadRequestError("Unknown kind.", map[string]any{"kinds": "unknown kind " + k})
			}
		}
		sub.Kinds = dedupe(*b.Kinds)
	}
	if b.MailAccounts != nil {
		if len(*b.MailAccounts) > 50 {
			return router.NewBadRequestError("Too many accounts.", map[string]any{"mailAccounts": "at most 50"})
		}
		sub.Accounts = dedupe(*b.MailAccounts)
	}
	if b.Preview != nil {
		sub.Preview = *b.Preview
	}
	if b.Label != nil {
		sub.Label = strings.TrimSpace(*b.Label)
		if len(sub.Label) > 200 {
			sub.Label = sub.Label[:200]
		}
	}
	kinds, _ := json.Marshal(sub.Kinds)
	accounts, _ := json.Marshal(sub.Accounts)
	_, err = s.app.DB().NewQuery("UPDATE push_subscriptions SET kinds = {:k}, mailAccounts = {:m}, preview = {:p}, label = {:l}, updated = {:now} WHERE id = {:id}").
		Bind(dbx.Params{"k": string(kinds), "m": string(accounts), "p": sub.Preview, "l": sub.Label, "now": s.opts.Now().UTC().Format("2006-01-02 15:04:05.000Z"), "id": sub.ID}).Execute()
	if err != nil {
		return err
	}
	return e.JSON(http.StatusOK, sub)
}

func dedupe(in []string) []string {
	out := make([]string, 0, len(in))
	for _, v := range in {
		if !slices.Contains(out, v) {
			out = append(out, v)
		}
	}
	return out
}

// UsersWith lists the people with a subscription that chose the group (the reminders job reads the calendar only
// for these). A row from before migration 038a has no kinds and chose care.
func (s *Service) UsersWith(group string) ([]string, error) {
	var ids []string
	err := s.app.DB().NewQuery("SELECT DISTINCT `user` FROM push_subscriptions WHERE kinds LIKE {:like}").
		Bind(dbx.Params{"like": `%"` + group + `"%`}).Column(&ids)
	if err != nil {
		return nil, fmt.Errorf("list people with %s subscriptions: %w", group, err)
	}
	return ids, nil
}
