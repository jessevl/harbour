# Push

`push` tells a person something on their devices: by web push to each subscription that chose that kind of notice, and for care (only) by e-mail when no device took it. Care's notices (asks, answers, check-ins, away) are listed in [care.md](care.md#notifications); new mail and event reminders are below.

## Subscriptions

A subscription is one browser's endpoint of one person. It carries what the device chose to be told:

| Field | Meaning |
| --- | --- |
| `kinds` | A list of `care`, `mail`, `reminder`. A new subscription has `["care"]`; rows from before the choice had it too |
| `mailAccounts` | Ids of the mail accounts the device is told about; empty means every account the person reads |
| `preview` | `true` shows sender and subject in a mail notice; `false` says only "New mail in <account>". `true` by default |
| `label` | A name such as "iPhone · Safari" |

| Request | Who | Answer |
| --- | --- | --- |
| `GET /api/push/key` | Any member | `{"publicKey": "<base64url P-256>"}` |
| `GET /api/push/subscriptions` | The caller | Their subscriptions: `id`, `endpoint`, `label`, `lastUsedAt`, `kinds`, `mailAccounts`, `preview` |
| `POST /api/push/subscriptions` `{"endpoint", "keys": {"p256dh", "auth"}, "label"}` | Adults (a kid has no device) | `201 {"id"}`. The same endpoint replaces its row; the choices stay unless the device changes hands, when they start from the defaults |
| `PATCH /api/push/subscriptions/{id}` `{"kinds"?, "mailAccounts"?, "preview"?, "label"?}` | Its person only (others get `404`) | `200` the subscription. An unknown kind is `400` |
| `DELETE /api/push/subscriptions/{id}` | Its person | `204` |

Endpoints must be `https` and pass `netguard`. A subscription the push service answers `404` or `410` is deleted.

**Subscriptions end with the sessions.** When the server renews a person's token key (`POST /api/account/sign-out-everywhere`, `POST /api/account/password`, an e-mail change), every token they had stops working and every one of their subscriptions is deleted, so no browser that was signed in as them keeps getting their notices. The web app does its part on the device:

- **Sign out** deletes this browser's row (`DELETE /api/push/subscriptions/{id}`, found by its endpoint) while the token still works, then unsubscribes the browser at the push service. Without a connection only the unsubscribe happens; the push service then answers `410` to the next send and the row is deleted.
- **Sign out everywhere**, a session that has ended (the session-expired prompt's Sign in) and a different person signing in on the device only unsubscribe the browser.
- **A password change** removes the rows at the server; the browser that made it subscribes again with the same endpoint and then sends its label, `kinds`, `mailAccounts` and `preview` back (`POST`, then `PATCH`), so it keeps its notices.

## What is sent

**Web push** is VAPID (RFC 8292) with `aes128gcm` payloads (RFC 8291). The key pair is made on first start; the private key is sealed with `secrets`. The payload is fixed, at most 3 KiB:

```json
{"title": "", "body": "", "url": "", "tag": "", "kind": "ask|answer|checkin|away|mail|reminder", "actions": [{"action": "", "title": "", "url": ""}]}
```

The service worker shows it; a click focuses or opens `url`, or the chosen action's `url`. A payload over the limit loses its body. Push is an exit of the visibility matrix: each kind declares `visibility.Exit("PUSH <kind>")`, built from text the caller already redacted for the recipient.

A notice goes to a subscription when the subscription's `kinds` hold the notice's group (`care` for ask, answer, checkin and away; `mail`; `reminder`) and, for mail, `mailAccounts` is empty or names the account. Notices of `mail` and `reminder` never fall back to e-mail.

## New mail

A message newly stored in an Inbox-role folder is told when all of these hold:

- the folder had synced before (a first index tells nothing);
- the message is under 2 hours old and unread;
- it is not from one of the account's own addresses;
- its thread is not muted, not snoozed (a thread that just woke from snooze is not told either), and its chip is not Updates;
- no rule files it away from the Inbox.

It goes to the people who can read the thread: the owner of a personal account, every adult for the Home mailbox. A kid never gets a mail notice.

**One notice per person and account per 60 seconds**, tag `mail-<account id>`, so a newer one replaces the older on the device:

| Mail | `title` | `url` |
| --- | --- | --- |
| One | `<Sender>: <Subject>` (`New mail in <account>` on a device with `preview` off) | `/mail/inbox/<thread>` |
| More than one in the window | `3 new mails in <account>` | `/mail/inbox` |

The first mail of a window is sent at once; mail that arrives in the rest of the window is folded into one notice with the count, sent when the window ends.

## Event reminders

The `calendar-reminders` job runs every minute. For each person with a subscription that chose `reminder` it reads the calendar as that person from now to 8 days ahead and sends the alarms that fell in the last 2 minutes. Before sending, it inserts a row in `push_reminders` (`user`, `object`, `instance`, `at`, `sentAt`; unique on the first four), so a reminder rings once however often the job runs; an event that moved has a new alarm time and rings again at it. Rows older than 30 days are purged daily.

Who hears it: a person sees the event at Everything, and either is one of its lanes (the people it is for; an event for nobody belongs to the calendar’s owner), or the event is a Family-calendar event for nobody and the person is an adult. A kid hears only events that are theirs. A cancelled event does not ring.

| Field | Value |
| --- | --- |
| `kind` | `reminder` (exit `PUSH reminder`) |
| `title` | the event’s summary |
| `body` | `14:30 · <place>` (`All day` for an all-day event; the place is left out when there is none) |
| `url` | `/calendar?date=<day>&event=<object>` |
| `tag` | `rem-<object>[/<recurrence id>]` |

## Fake mode

A fake push service answers for the host `push.fake.harbour.test` (subscriptions with real P-256 keys, the VAPID header checked, payloads decrypted and recorded). These control it for the e2e suite (any signed-in person):

- `POST /api/fake/push/subscriptions` makes a subscription (`endpoint`, `p256dh`, `auth`);
- `GET /api/fake/push/received?endpoint=` lists what it holds (`title`, `body`, `url`, `tag`, `kind`);
- `POST /api/fake/push/gone?endpoint=` makes the endpoint answer `410`;
- `POST /api/fake/mail/deliver` `{"to", "from", "fromName", "subject", "body", "html"?, "ics"?, "method"?, "inReplyTo"?}` (an adult) delivers a new message to the Inbox of one of the fake household's mailboxes (`204`; `404` for an unknown mailbox). `html` adds an HTML alternative, `ics` an iMIP calendar part (`method` defaults to `REQUEST`), `inReplyTo` (a Message-ID without brackets) puts it in that thread. The sync worker picks it up as a real arrival;
- `GET /api/fake/mail/outbox` (an adult) lists what the fake mailboxes have sent: `[{"box", "from", "rcpt": [], "raw"}]`. Neither route exists without `HARBOUR_FAKE=1`.
