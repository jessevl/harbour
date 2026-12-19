// @file realtime.go
// @description Publishes custom topics (such as "household") to the clients subscribed to them through PocketBase's subscriptions broker.
// Used by: internal/household (topic "household"); later calendar, lists and mail changes.
//
// Clients subscribe with POST /api/realtime like to any PocketBase topic. What a client receives can depend on who it
// is, so the caller passes a builder that gets the signed-in person of each subscriber and returns that person's
// message, or false to skip them. Anonymous connections never receive a custom topic.
package realtime

import (
	"encoding/json"
	"log"

	"ganigeorgiev.com/pocketbase/pocketbase/apis"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
	"ganigeorgiev.com/pocketbase/pocketbase/tools/routine"
	"ganigeorgiev.com/pocketbase/pocketbase/tools/subscriptions"
)

// TopicHousehold announces that the household or one of its people changed.
const TopicHousehold = "household"

// Builder returns the data one signed-in person receives, or false to send them nothing.
type Builder func(viewer *core.Record) (data any, ok bool)

// Publish sends topic to every connected client that subscribed to it. The builder runs once per client, so a message
// can differ by viewer (an e-mail address only adults see, say). It never blocks on a slow connection.
func Publish(app core.App, topic string, build Builder) {
	clients := app.SubscriptionsBroker().Clients()
	if len(clients) == 0 {
		return
	}
	prefix := topic + "?" // "?" ends the topic before any subscription options
	for _, client := range clients {
		subs := client.Subscriptions(prefix)
		if len(subs) == 0 {
			continue
		}
		viewer, _ := client.Get(apis.RealtimeClientAuthKey).(*core.Record)
		if viewer == nil || viewer.Collection().Name != "users" {
			continue
		}
		data, ok := build(viewer)
		if !ok {
			continue
		}
		payload, err := json.Marshal(data)
		if err != nil {
			log.Printf("[realtime] encode %s: %v", topic, err)
			continue
		}
		for name := range subs {
			msg := subscriptions.Message{Name: name, Data: payload}
			// Send blocks until the connection takes the message; a slow client must not hold up the others.
			routine.FireAndForget(func() { client.Send(msg) })
		}
	}
}
