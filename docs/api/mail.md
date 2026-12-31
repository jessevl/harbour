# Mail

Implemented in `backend/internal/mail` (accounts, the sync workers, the index, threads, the Inbox and its Updates, folders, rules, the mail cache, reading, search, findings and their actions), over `backend/internal/mailsrc/imap`, `mailsrc/jmap` and `mailsrc/smtp` (the protocols, each with a fake), `backend/internal/discover` (finding an address's settings), `backend/internal/extract` (findings) and `backend/internal/sanitize` (mail HTML). Writing and sending are in [compose.md](compose.md).

Every endpoint needs a signed-in household member and starts with `household.Require`; the image proxy alone takes a signed token instead. Times and errors follow [calendars.md](calendars.md). Errors use PocketBase's shape (`{"status", "message", "data"}`).

## The rule this API keeps

The provider is the source of truth. Harbour keeps:

- **the index**: per message its account, folder, UID, Message-ID, thread, from, to, subject, a 200-character snippet, date, flags, size, whether it is under Updates (its chip, from the rules), and its findings;
- **the mail cache**: whole messages, sealed with the household key, capped (`HARBOUR_MAIL_CACHE_GB`, 2 by default), least recently used dropped first, never authoritative;
- **the outbox**: sealed messages waiting for Undo or Send later ([compose.md](compose.md)).

Every endpoint here keeps working after the cache is deleted: a body that is not cached is fetched from the provider into the cache first. No answer carries a message body except `GET /api/mail/messages/{id}/body` and the attachment download. Realtime messages never carry bodies.

## Who sees which mail

Mail is not per-viewer: it belongs to the people of its account.

| Account | Who reads and acts on it |
| --- | --- |
| A personal account (`owner` set) | Its owner only |
| The Home mailbox (`owner` empty) | Every adult |

Kids have no mail: every route here answers them `403`, and no mail ever reaches them over realtime, search or Today. The visibility matrix has a row for every route, with a personal message, a Home mailbox message and a second personal message.

## Accounts

```json
{"id": "acc0000000000j1", "address": "jelle@example.org", "name": "Jelle", "owner": "j3ll30000000000", "home": false,
 "protocol": "imap", "auth": "password",
 "imap": {"host": "imap.example.org", "port": 993, "security": "tls"}, "smtp": {"host": "smtp.example.org", "port": 465, "security": "tls"},
 "jmap": null, "username": "jelle@example.org", "sentCopy": "append", "signature": "Jelle", "signatureHtml": "<p><strong>Jelle</strong></p>",
 "aliases": [{"address": "shop@example.org", "name": "The shop", "signature": "Shop team", "signatureHtml": "<p><strong>Shop team</strong></p>"}],
 "state": "ok", "error": "", "lastSyncAt": "2026-11-09T08:12:03Z", "progress": null, "lan": false}
```

| Field | Meaning |
| --- | --- |
| `home` | True for the Home mailbox: `owner` is `""` and every adult uses it |
| `protocol` | `imap` (IMAP for reading, SMTP for sending) or `jmap` (both) |
| `auth` | `password`, or `xoauth2` for a Microsoft account: no password is stored, the account carries its `connector` and asks it for an Outlook token before every IMAP and SMTP sign-in; a refused token makes the account `reconnect`, Disconnect of the connector makes it `disconnected` |
| `security` | `tls` (implicit), `starttls`, or `none` (only with `lan`) |
| `sentCopy` | `append`: Harbour appends a sent message to Sent; `auto`: the provider does it (Outlook.com, Office 365, iCloud and every JMAP account) |
| `state` | `indexing` (the first index), `ok`, `syncing`, `failing` (`error` says why; the sync dot turns coral), `reconnect` (the password or token was refused), `disconnected` (its connector was disconnected; the worker stops and the index stays until the account is deleted). `failing` comes from the Inbox, the sign-in or the connection: a closed IDLE or push connection, or a connection that closes after a good sync, is opened again without a change of state, and is `failing` only when opening it again fails. A worker that stopped unexpectedly says so in `error` (`failing`) and starts again by itself |
| `error` | Why the account is `failing`; or, with `ok`, what is left out: the folders that could not be read (each is skipped and tried again by itself, from a minute to an hour apart, while the other folders and the Inbox's watch go on) and why the last fetch-ahead stopped. Empty when nothing is wrong |
| `progress` | During `indexing`: `{"done": 4200, "total": 18311}` |
| `lan` | The admin allowed this account's hosts on the local network (`netguard`), so a mail server at home works |

The password is never returned; it is sealed in the row and is opened only to sign in.

### Finding an address's settings

`POST /api/mail/discover` `{"address": "jelle@example.org"}` (adults) → `200`:

```json
{"address": "jelle@example.org", "protocol": "jmap", "source": "well-known",
 "jmap": {"url": "https://api.example.org/jmap/session"},
 "imap": {"host": "imap.example.org", "port": 993, "security": "tls"}, "smtp": {"host": "smtp.example.org", "port": 465, "security": "tls"},
 "username": "jelle@example.org", "provider": "", "note": ""}
```

When the address also has a calendar and contacts server, the answer carries `"dav": {"caldav": "https://dav.example.org/", "carddav": "https://dav.example.org/"}` (left out when none was found; either address may be empty). After the mail search, on its own 10 second budget, `discover` looks at a known provider (iCloud, Fastmail), then at the SRV records `_caldavs._tcp` and `_carddavs._tcp` and at `https://<domain>/.well-known/caldav` and `carddav` (RFC 6764); the address a well-known path redirects to is the server. The mail answer does not depend on it. `POST /api/connect/caldav` ([connectors.md](connectors.md#connecting)) starts from these addresses.

The first that answers wins, in this order:

1. a known provider by domain or MX host (`discover/providers.go`: Outlook.com and Office 365, iCloud, Fastmail, Stalwart's defaults, KPN, Ziggo, XS4ALL, and the rest of the list there);
2. JMAP's `https://<domain>/.well-known/jmap`;
3. Thunderbird autoconfig: `https://autoconfig.<domain>/mail/config-v1.1.xml?emailaddress=…`, then `https://<domain>/.well-known/autoconfig/mail/config-v1.1.xml`, then Mozilla's ISPDB (`https://autoconfig.thunderbird.net/v1.1/<domain>`);
4. RFC 6186 and RFC 8314 SRV records: `_jmap._tcp`, `_imaps._tcp`, `_imap._tcp`, `_submissions._tcp`, `_submission._tcp`;
5. the MX host's domain, tried through 1 and 3 again;
6. a guess: `imap.<domain>` 993 and `smtp.<domain>` 465, marked `source` `guess`.

- Every HTTP request goes through `netguard`, with a 5 s budget per step and 15 s in all; DNS uses the system resolver. The answer also carries `sentCopy` (`auto` for providers that file sent mail themselves, else empty). Step 2 asks `.well-known/jmap` and takes a `401` with a challenge, or a `200` session, as a JMAP server; the address it ends at (after redirects) is the session URL.
- Gmail and Google Workspace addresses (by domain or MX) answer `422` with the message `"Gmail comes later. Google calendars and contacts can be connected now."`. An address that is not an address answers `400` (`data.fields.address`).
- `404` when nothing answers and the domain has no MX: the app then offers the server fields ("server details only as a last resort").

### Adding an account

`POST /api/mail/accounts` (adults; `home: true` needs an admin):

```json
{"address": "jelle@example.org", "name": "Jelle", "password": "app-password", "home": false,
 "protocol": "imap", "imap": {"host": "…", "port": 993, "security": "tls"}, "smtp": {"host": "…", "port": 465, "security": "tls"},
 "jmap": null, "username": "jelle@example.org"}
```

- **Settings** left out are taken from `discover` for the address; `404` and the Gmail `422` come from there too. When discovery prefers JMAP the account is a JMAP account (Fastmail); only where the server has no JMAP client (the `HARBOUR_FAKE=1` mailboxes) are the IMAP and SMTP settings it also found used. `lan: true` (admins only, `403` otherwise) is part of this request, because a mail server on the local network cannot be signed in to without it.
- **Sign-in is tested before anything is saved:** IMAP `LOGIN` (or `AUTHENTICATE PLAIN`) and `LIST`, SMTP `EHLO` and `AUTH PLAIN` (or `LOGIN`) without sending, or the JMAP session with Basic auth and then a `Mailbox/get`. A failure answers `422` with `{"data": {"step": "imap" | "smtp" | "jmap", "reason": "auth" | "tls" | "connect" | "timeout" | "protocol", "detail": "…"}}`; the password is not kept and is removed from `detail`. IMAP and SMTP connections go through `netguard.Dialer`: a server on a private address answers `connect` (its detail says an admin can allow it), and a connection without encryption (`security` `none`) answers `tls` unless `lan` is set. Fields that are not valid answer `400` with `data.fields`. A JMAP account answers with step `jmap`: a wrong password is `auth`, an `http://` address without `lan` is `tls`, a private address without `lan` is `connect`, an address that is not a JMAP session or a server error is `protocol`.
- **On success:** `201` with the account in state `indexing`. Its folders are listed and their roles read (`SPECIAL-USE` or JMAP roles, else by name in English and Dutch: "Archive"/"Archief", "Sent"/"Verzonden", "Drafts"/"Concepten", "Trash"/"Prullenbak", "Junk"/"Spam"/"Ongewenst"). The Inbox, Sent and Archive are indexed; other folders when the person picks them.
- **A second account with the same address** for the same person answers `409`. The Home mailbox is one more owner: the same address may be both a person's own account and the Home mailbox, but not twice either.
- **Kids** get `403` (a kid has no mail).

| Request | Who | Answer |
| --- | --- | --- |
| `GET /api/mail/accounts` | Adults | A JSON array: the caller's accounts, then the Home mailbox |
| `PATCH /api/mail/accounts/{id}` `{"name"?, "signature"?, "signatureHtml"?, "aliases"?, "password"?, "imap"?, "smtp"?, "jmap"?, "username"?, "sentCopy"?}` | The owner; any adult for the Home mailbox | `200`. A new password or server is tested first, as on create; a `reconnect` account goes back to `syncing`. A change of host, port, security or JMAP `url` needs `password` in the same body (`400` on `password` otherwise), so the stored password is never sent to a new server; it also turns `lan` off unless an admin sends it again. A server sent back unchanged needs no password. `signature` is plain text of at most 2,000 letters (`400` beyond that); an empty one removes it. A rich signature: `signatureHtml` is the compose set's HTML (api/compose.md, "The formatted body") with at most one more thing, pictures as `data:image/png|jpeg|gif|webp;base64,…` URIs (each up to 200 KB decoded and a picture by its bytes, else `400` on `signature`); the server reduces it to the compose set, keeps `signature` as its plain text (up to 2,000 letters) and the HTML beside it (`signatureHtml`, up to 400,000 characters). Sending only `signature` sets a plain signature and clears the rich one. `aliases` replaces the list of extra addresses the person sends from: each `{address, name?, signature?, signatureHtml?}` (an empty `name` or signature means the account's; `signatureHtml` is a rich signature as for the account, reduced to the compose set with its picture a data URI, and `signature` is then its plain text; a plain `signature` alone is up to 2,000 letters), at most 20, addresses lower-cased, each a valid address that is neither the account's own nor a duplicate (`400` on `aliases`). An alias is not tested: only the provider accepting the first mail proves it may be used. The account always answers `signatureHtml`: a plain signature reads as paragraphs of its text. |
| `PATCH /api/mail/accounts/{id}` `{"lan": true}` | Admins | `200`. Allows the account's hosts to resolve to private addresses (`netguard`) |
| `GET /api/mail/accounts/{id}/identities` | As `PATCH` | `200`, `[{"address", "name"}]`: the addresses the provider itself lets a JMAP account send from (its Identities, without the account's own address and without wildcards), read live and kept 10 minutes; `[]` for IMAP and for a provider that cannot be reached |
| `POST /api/mail/accounts/{id}/sync` | As `PATCH` | `202`, no body. The worker syncs now |
| `DELETE /api/mail/accounts/{id}` `{"address"}` | As `PATCH` | `204` when `address` matches. Another address answers `400`. The index, cache entries, drafts and waiting outbox rows of the account go; nothing changes at the provider. `409` while a message of it is being sent |

### Folders

`GET /api/mail/folders?account=<id>` → `[{"id", "account", "path": "INBOX/School", "name": "School", "role": "inbox" | "archive" | "sent" | "drafts" | "trash" | "junk" | "", "indexed": true, "count": 31, "parent": "<id>" | ""}]`, every folder the provider lists, by path. `count` is the number of messages in the index for that folder (the pane shows it as plain text; the chips have no counts). The sidebar's "Folders of *account*" lists them.

| Request | Answer |
| --- | --- |
| `POST /api/mail/folders` `{"account", "name", "parent"?}` | `201` with the folder. Created at the provider first (IMAP `CREATE`, JMAP `Mailbox/set` create), then indexed |
| `PATCH /api/mail/folders/{id}` `{"name"}` | `200`. Renamed at the provider first (IMAP `RENAME`, JMAP `Mailbox/set` update of `name`); the folder keeps its id, its index and its subfolders (their paths follow). A folder with a role (Inbox, Sent, Drafts, Archive, Trash, Spam) answers `400` |
| `PATCH /api/mail/folders/{id}` `{"indexed": true}` | `200`. Indexing a folder starts its last 12 months; un-indexing drops its rows and cache entries |
| `POST /api/mail/folders/{id}/read-all` | `200` `{"marked": 12}`. Sets `Seen` / `$seen` at the provider on **every** unread message of the folder, the ones the index does not hold included (IMAP `UID SEARCH UNSEEN` and one `STORE`, JMAP `Email/query` with `notKeyword: $seen` in pages of 500 and `Email/set`), then on the index rows (`marked` is how many it changed) and the threads' unread marks, which are announced as usual. Any folder. Only the account's people: a personal account is its owner's, the Home mailbox every adult's; anyone else's account is `404`, a kid `403`. It needs no cache |
| `POST /api/mail/folders/{id}/empty` `{"confirm": true}` | `200` `{"removed": 31}`. Deletes **everything** in the account's Trash or Spam at the provider **for good** (IMAP `Deleted` and `UID EXPUNGE`, JMAP `Email/set` destroy in pages of 500), the mail the index does not hold included, then drops the folder's rows and cache entries. `removed` is what the provider reported. Any other folder answers `400` on `folder`; a body without `confirm: true` answers `400` on `confirm` and deletes nothing (the app asks first, with the number of mails). Same people as read-all. A provider that refuses answers `502` with its words, and whatever it deleted before refusing stays deleted |
| `DELETE /api/mail/folders/{id}` | `204`. Deleted at the provider first, with the mail in it (IMAP `DELETE`, JMAP `Mailbox/set` destroy with `onDestroyRemoveEmails`); its rows and cache entries go. A folder with a role answers `400`, a folder with subfolders `409` (delete those first) |

The Inbox, Sent, Archive, Spam and Trash are indexed from the start; other folders when a person picks them or makes them in Harbour. IMAP (Outlook included), JMAP and the fake mailboxes all create, rename and delete folders; a provider that refuses answers `502` with its words.

## The Inbox and the other boxes

The sidebar's **All accounts** lists Inbox, Snoozed, Drafts, Scheduled, Sent, Archive, Spam and Trash, each combining every account the caller reads, the Home mailbox included. Drafts and Scheduled are compose's lists ([compose.md](compose.md)); the others are boxes:

`GET /api/mail/boxes/{box}?chip=inbox|updates|all&account=<id>&before=<cursor>&limit=50`, `box` one of `inbox`, `snoozed`, `sent`, `archive`, `spam`, `trash`:

```json
{"box": "inbox", "chip": "inbox", "threads": [{"…": "thread rows"}], "next": "<cursor>",
 "updates": {"count": 8, "unread": 3, "threads": [{"…": "the three newest thread rows under Updates"}]}}
```

- **`inbox`** lists the threads with a message in an account's Inbox. **`chip`** (only for `inbox`; `all` by default): `inbox` is the Inbox the app shows, every Inbox thread not under Updates; `updates` the threads under Updates; `all` every Inbox thread. The retired `family` is read as `inbox`; anything else answers `400`.
- **`sent`, `archive`, `spam`, `trash`** list the threads with a message in a folder of that role (`spam` is the role `junk`). `chip` is ignored.
- **`inbox` with `chip=inbox`, the first page** (no `before`) also carries **`updates`** when anything is under Updates: `count` (the threads under Updates), `unread` (those of them that are unread) and `threads` (the three newest, as rows), under the same `account`. The app's Updates row at the top of the Inbox is drawn from it.
- **`inbox`, the first page** (no `before`) also carries **`backFromSnooze`**: the threads that woke in the last 24 hours, newest first, under the same `chip` and `account`. They are left out of `threads` and of the later pages, so a thread shows once.
- **`inbox`, the first page** also carries **`noReply`**: the threads whose reminder ("Remind me if no reply") found no reply in the last 7 days, newest mark first, under the same `chip` and `account`; each thread has `noReply: true`. They are left out of `threads` and of the later pages. `backFromSnooze` follows it in the app's list.
- **`snoozed`** lists the threads with a message in an account's snooze folder (the role `snoozed`): those Harbour holds a wake time for first, soonest first, then the ones another app put there, newest first. At most 200 threads, so `next` is empty; `chip` is ignored.
- **`account`** narrows to one account; without it every account the caller reads is merged by date. An unknown `box` answers `404`.
- **Order:** newest first, by `lastDate`. The app groups the rows under Today, This week and Earlier. `next` is an opaque cursor (`<lastDate>~<id>`) to pass as `before`; a bad one answers `400`.

`GET /api/mail/folders/{id}/threads?before=&limit=50` lists the threads with a message in one folder, in the same shape (without `box` and `chip`).

### Inbox and Updates

A thread's chip is `updates` or none (`""`: in the Inbox). A thread that had the retired `family` chip reads as none. The newest incoming message decides it; the person's own messages never change it. The first that applies wins:

1. **A move by hand** (`POST /api/mail/threads/{id}/chip`) holds until a newer message arrives in the thread.
2. **Muted:** a muted thread is `updates`.
3. **The rules**, in their order (Rules, below), the built-in one among them: the first enabled rule that matches and says Updates or Inbox decides it.
4. Otherwise none: the thread is in the Inbox.

The built-in rule takes automated mail, but not automated mail that asks something of the reader, which stays in the Inbox. That is mail with an invitation or a cancellation, from a sender that only sends bills (`billing`, `invoice`, `factuur`, `payments` and the like), or whose subject (English or Dutch) is about money to pay, a deadline or reminder, something to confirm or sign, a code or the safety of an account, or an appointment. A newsletter address, a subject that sells ("20% off", "korting") and an automatic reply never count as asking. Only the sender, the subject and the calendar method are read (`WantsReader`), so this costs no fetch.

There is no other classification: what puts a thread under Updates is a rule. A change to the rules sorts the Inbox again (the `mail-rechip` job, one per account), so turning off the built-in Updates rule puts automated mail back in the Inbox.

The thread row:

```json
{"id": "thr0000000000a1", "account": "acc0000000000j1", "subject": "Sports day on Friday 13 November",
 "who": "De Rozenhoek school", "participants": [{"name": "De Rozenhoek school", "address": "info@rozenhoek.example", "me": false, "card": "urn:uuid:…", "hue": "teal", "org": "rozenhoek.example", "photo": ""}],
 "count": 1, "unread": true, "lastDate": "2026-11-09T08:12:00+01:00", "snippet": "Dear parents, on Friday the whole of group 5 goes to the sports park…",
 "chip": "", "chipManual": false, "inbox": true, "folders": ["inbox"], "hasAttachments": false,
 "findings": {"offered": 3, "accepted": 0, "kinds": ["event"], "line": "3 found: an event"},
 "muted": false, "draft": false, "flagged": false, "home": false, "snoozedUntil": "", "woke": false}
```

- **`who`:** the participants as the thread shows them: names of others first, "you" for the caller's own messages, in order of first message, at most three and then "+N" ("Koos, you, Mila"). Others are first names, except a sender on their own, who keeps the whole name ("De Rozenhoek school"). The server writes it and the web app shows it as it is.
- **`chip`** (`updates` or `""`) and **`chipManual`** (moved by hand); **`inbox`:** a message of the thread is in the Inbox. **`snoozedUntil`:** when Harbour wakes the thread (ISO, in the household's offset), empty when it is not waiting or the time has come; **`woke`:** it woke in the last 24 hours.
- **`unread`:** any incoming message without `\Seen`. **`flagged`:** any message with `\Flagged` (the star).
- **`findings`** is the thread's findings summary for the thread view; rows show no badges for it.
- **Participants** (here and in a thread's messages' `from`, `to` and `cc`): **`hue`** is a household member's own hue (also on their mail accounts' addresses), the caller's own hue on the caller's addresses, and for anyone else a stable hue from the household's hues (never coral, not gray): one per registrable domain for an organisation, one per address for a person (a personal mail provider, the household's own domain, or a Family-book card that is a person). It is `null` only for a participant without an address. **`org`** is the organisation's registrable domain (`news@mail.bol.com` → `bol.com`), the one to ask a logo for, and `""` for a person. **`photo`** is the path of the picture on the sender's Family-book card (`/api/contacts/cards/{id}/photo`) when the card holds its own picture, else `""`.

## Threads

A thread groups messages by the provider's thread id where there is one (JMAP `threadId`), else by JWZ threading on `Message-ID`, `In-Reply-To` and `References`, with the subject (without `Re:`, `Fwd:`, `Antw:`, `Doorst:` and the like) joining messages that have no references, within 30 days. Sent messages are indexed too, so the caller's replies sit in their threads. Threads never cross accounts.

`GET /api/mail/threads/{id}`:

```json
{"thread": {"…": "the thread row"},
 "messages": [{"id": "msg0000000000a1", "messageId": "<…@bakker.example>", "from": {"name": "Koos Bakker", "address": "koos@bakker.example", "card": "urn:uuid:…", "me": false},
               "to": [{"name": "Jelle", "address": "jelle@example.org", "me": true}], "cc": [], "date": "2026-11-02T20:14:00+01:00",
               "snippet": "…", "seen": true, "flagged": false, "answered": false, "folder": "inbox",
               "attachments": [{"part": "2", "name": "Car pool rota.pdf", "type": "application/pdf", "size": 48211, "inline": false}], "findings": ["fnd…"]}],
 "findings": [{"…": "the thread's rollup, below"}],
 "events": [{"collection": "col…", "object": "obj…", "title": "Swimming lesson", "start": "2026-11-10T15:00:00+01:00", "end": "2026-11-10T16:00:00+01:00", "allDay": false}]}
```

- **Attachments** of a message are listed from the mail cache; a message whose body is not cached shows an empty list until it is opened (a thread answer never waits on the provider).
- **Events** are the live events whose `X-HARBOUR-SOURCE` is the Message-ID of one of the thread's messages (in either form, with or without angle brackets), by start, found through the `sourceMessage` index column (calendars.md). An event made by Add to calendar, by a drop on the rail or by another client that keeps the property is found the same way. Only events the caller sees at Everything are listed, since `source` itself is kept only at Everything: an event the caller sees as busy or titles only, or not at all, is left out. `start` and `end` are in the household's zone (an all-day event starts at midnight); for a repeating event they are its first occurrence. Nothing is stored on the thread. The app draws one line per event under the thread's header, "In the calendar: Swimming lesson, Tue 10 Nov 15:00", a link to `/calendar?date=2026-11-10&event=<object>`, and an added finding of the thread has Open beside Undo when its event is listed. Rows never show events.
- **Messages** are oldest first. The app folds all but the newest to one line each, and the middle ones into "Show N more messages" when there are more than four.

### Thread actions

| Request | Who | Answer |
| --- | --- | --- |
| `POST /api/mail/threads/{id}/archive` | The account's people | `200` with the thread. Moves the thread's messages in the Inbox to the account's Archive (created as "Archive" when the account has none): IMAP `UID MOVE` (or `COPY`, `STORE \Deleted`, `UID EXPUNGE`), JMAP `Email/set` on `mailboxIds`. Shortcut E. A new message later puts the thread back in the Inbox. A move to a chip by hand survives Archive and its Undo |
| `POST /api/mail/threads/{id}/unarchive` | As above | `200`. Moves those messages back to the Inbox (the Undo of the toast, and "Back to Inbox") |
| `POST /api/mail/threads/{id}/move` `{"folder": "<id>"}` or `{"to": "inbox" \| "spam" \| "trash"}` | As above | `200` with the thread. Moves every message of the thread that is not in Sent or Drafts to the folder at the provider: a thread moved to a folder leaves the Inbox. `folder` must be a folder of the thread's account; `to` names the account's folder of that role (`404` when it has none) |
| `GET /api/mail/reminders` | Adults | `200` with `[{"id", "due": "<ISO time with the household offset>", "thread": <thread>}]` for the caller's accounts (their own and the Home mailbox), soonest first. A reminder whose thread is not indexed yet is left out; one whose thread got a reply from someone else after it was made is dropped as it is listed |
| `POST /api/mail/reminders` `{"thread" \| "outbox": "<id>", "due": "<ISO time with an offset>" \| null}` | The account's people (`outbox`: the person who sent it) | `201` with the reminder (`id`, `due`, `thread`; the thread is left out for a mail not indexed yet), or `204` for `due: null` on a `thread`, which cancels it. "Remind me if nobody replies": a thread has at most one reminder (a second replaces the first). `due` must be 1 minute to 1 year ahead (`400` otherwise). `outbox` is the row of a mail just sent or scheduled, so a reminder asked for with Send finds its thread once the sent copy is indexed (by Message-ID). Reminders live in `mail_reminders` (`thread`, `messageId`, `account`, `due`, `since`, `by`), Harbour's own; nothing moves at the provider. The `mail-reminder-due` job, once a minute, looks at each due reminder: a message from someone other than the account's own addresses that arrived after `since` drops it, else the thread gets `remindedAt` and shows in `noReply` (above) and with `noReply: true`. A reply that arrives earlier deletes the reminder and clears the mark at once. A reminder whose mail is still not indexed a day after its time is dropped |
| `DELETE /api/mail/reminders/{id}` | The person who set it | `204`; `404` for anyone else's |
| `POST /api/mail/threads/{id}/snooze` `{"until": "<ISO time with an offset>" \| null}` | The account's people (the Home mailbox's: any adult) | `200` with the thread. Moves the thread's messages that are not in Sent or Drafts into the account's snooze folder at the provider: the folder with the role `snoozed` (JMAP's role, or a folder named "Snoozed"), made as "Snoozed" when an IMAP account has none; it is the same move and the same account lock as Archive. Harbour keeps `snoozedUntil`, `snoozedBy` and the folder it came from on the thread, so Harbour's data being lost leaves the mail visible in that folder. `until` must be 1 minute to 1 year ahead (`400` otherwise); snoozing a snoozed thread only changes the time; `null` wakes it now, to the Inbox. The `mail-snooze-wake` job moves a due thread back to the Inbox once a minute; a thread the person moved elsewhere meanwhile only has its time cleared. A new message from someone else wakes the thread at once (it counts as woken; the job moves what is left in the snooze folder). A provider that refuses answers `502` and nothing changes |
| `POST /api/mail/threads/bulk` `{"ids": [...], "action": "archive" | "unarchive" | "move" | "flags" | "chip" | "snooze" | "trash" | "spam" | "home", ...}` with the action's own fields (`folder` or `to` for move, `seen` and `flagged` for flags, `chip` and `always` for chip, `until` for snooze), as for one thread | Adults. Each id is checked as for a single thread: one the caller may not act on, or that does not exist, is a `failed` entry, never a refusal of the rest | `200` `{"threads": [...], "failed": [{"id", "error"}]}`. `ids` has 1 to 100 threads (`400` otherwise, and for an unknown action or bad fields). `threads` are the ones done, as they are now (a thread that left every list has only its `id`). The threads are grouped by account; for archive, unarchive, move, trash, spam and snooze the provider is called once per account and source folder, under the account lock, and for flags once per folder and kind of change. `home` goes thread by thread like `chip`, and the answer then also carries `home`: `[{"thread", "moved", "undo"}]`, one entry per thread moved, for the Undo of each (`POST /api/mail/threads/{id}/home/undo`). A folder the provider refused fails the threads that had messages in it, and an account it refused fails that account's threads; the others are done. Words in `error` never repeat the provider's. `move` to a `folder` fails for threads of another account. `chip` and waking (`snooze` with `until: null`) go thread by thread; they call no provider |
| `POST /api/mail/threads/{id}/chip` `{"chip": "inbox" \| "updates", "always"?: true}` | As above | `200`. Shows the thread in the Inbox or under Updates by hand until a newer message arrives (`all` and the retired `family` are read as `inbox`). With `always`, a rule for the newest incoming message's sender is made too ("Always for this sender"): an ordinary rule, first in the caller's rules (the Home mailbox's rules for a Home mailbox thread) |
| `POST /api/mail/threads/{id}/flags` `{"flagged"?: bool, "seen"?: bool}` | As above | `200` with the thread, written to the provider first. `flagged: true` stars the newest message, `false` clears the star of every message; `seen: true` marks every message read, `false` marks the newest incoming message unread |
| `POST /api/mail/threads/{id}/mute` `{"muted": true}` | As above | `200`. Kept in Harbour only (`mail_threads.muted`) |
| `POST /api/mail/threads/{id}/home` | The account's people (not the Home mailbox's) | `200` `{"thread", "moved", "already", "undo"}`. **Move to Home mailbox**: the thread moves for real into the household's Home mailbox. Under the lock of both accounts (taken in the order of their ids), Harbour fetches each of the thread's messages that sit in the Inbox, Archive, the snooze folder or a folder of the person's own (not Sent, Drafts, Trash or Spam, which stay), appends it to the Home mailbox's Inbox with its `\Seen` and `\Flagged` (the message keeps its Date header, so its original date), and only when every copy is there moves the originals to the source account's **Trash**. A message is copied once per Message-ID: the Home index and a ledger of recent copies are asked first, so a retry after a partial failure makes no duplicates (`already` counts the messages that were there). If a copy fails, the copies of this call are removed again, nothing goes to Trash and the answer is `502` with the provider's words; if the originals cannot be moved after the copies were made, the answer says so and a retry finishes. `409` when the thread is in the Home mailbox already, when there is no Home mailbox (or no Inbox in it yet, or no Trash in the source), or when nothing in the thread can move; `404` for a thread of someone else's account. Later replies to the conversation arrive in the person's own account and stay there: there are no follow rules. `undo` is a token for the Undo below |
| `POST /api/mail/threads/{id}/home/undo` `{"undo": "<token>"}` | The person who moved it | `200` `{"thread", "moved"}`. Moves the originals back from Trash to the folders they were in, then deletes the copies Harbour made from the Home mailbox (a copy that was there before is left). The token is kept in memory for 15 minutes, so it is lost on a restart; an unknown or used token, or another person's, is `404`. Ids at the provider change when a sync runs, so Harbour looks the messages up by Message-ID in the index first and uses the ids it remembers only for what the index does not hold yet |
| `POST /api/mail/threads/{id}/block` `{"address"?: "<address>"}` | The account's people | `200` `{"thread", "rule"}`. **Block sender**: moves the thread to the account's Spam at the provider (as `move` `{"to": "spam"}`), then makes the rule that sends the sender's later mail there: `name` "Block <address>", `match` `{"from": ["<address>"]}`, `action` `{"to": "spam"}`, first in the caller's rules for all their accounts (the Home mailbox's rules for a Home mailbox thread), as "Always for this sender" does. `address` must have written one of the thread's messages that are not in Sent or Drafts and not be one of the account's own addresses (`400` otherwise); without it the newest such sender is blocked. A rule of that list that blocks exactly this address already is turned on and answered instead of a new one. `400` when the account has no Spam folder; a provider that refuses the move answers `502` and no rule is made. The rule is the block: the Rules page shows it, and `DELETE /api/mail/rules/{id}` unblocks (mail already in Spam stays there) |
| `POST /api/mail/messages/flags` `{"ids": [...], "seen"?: true, "flagged"?: true}` | The account's people | `200`. Sets `\Seen` or `\Flagged` at the provider, then in the index |
| `POST /api/mail/messages/move` `{"ids": [...], "folder": "<id>"}` | The account's people | `200`. Moves at the provider |
| `POST /api/mail/messages/trash` `{"ids": [...]}` | The account's people | `200`. Moves to Trash; in Trash, deletes for good |

Every action is applied at the provider first; the index follows the provider's answer, and a failure answers `502` with the provider's words in `data.detail` and changes nothing.

## Reading

`GET /api/mail/messages/{id}/body?peek=0&theme=light`: `peek=1` leaves the message unread; `theme` is `light` or `dark` (the document's paper and ink).  A conversation the caller cannot read answers `404`.

```json
{"id": "msg0000000000a1", "format": "html",
 "html": "<!doctype html><html><head><meta http-equiv=\"Content-Security-Policy\" content=\"…\"><style>…</style></head><body>…</body></html>",
 "text": "Dear parents, …", "quoted": {"folded": true},
 "images": {"remote": 4, "blocked": true, "sender": "info@rozenhoek.example"},
 "trackers": {"pixels": 1, "links": 3},
 "attachments": [{"part": "2", "name": "Car pool rota.pdf", "type": "application/pdf", "size": 48211, "inline": false}],
 "calendar": null, "unsubscribe": null, "cached": true, "height": 860, "truncated": false, "designed": true}
```

1. **From the cache, or fetched into it** (`BODY.PEEK[]`, or the JMAP blob), then parsed with `go-message`. Charsets are decoded to UTF-8.
2. **`format`** is `html` when the message has an HTML part, else `text`. `text` is always there: the plain part, or the HTML turned into text. Plain text is shown in Literata with links made clickable.
3. **`html`** is a whole document for an `<iframe sandbox="allow-scripts allow-popups allow-popups-to-escape-sandbox" srcdoc=…>`, never `allow-same-origin`. It holds:
   - the body sanitized by `sanitize` (bluemonday with Harbour's policy: no scripts, forms, frames, objects or event handlers; no `position`, `z-index` or `@import` in styles; links made `target="_blank" rel="noopener noreferrer"`);
   - a Content-Security-Policy: `default-src 'none'; script-src <origin>/api/mail/measure.js; img-src <origin>/api/mail/img/ data:; style-src 'unsafe-inline'; font-src <origin>/fonts/; base-uri 'none'; form-action 'none'`;
   - one `<script src="<origin>/api/mail/measure.js">`, the only script the policy allows (a public `GET`, the same text for everyone): it posts `{harbourMailHeight: <px>, harbourMailWidth: <px>}` to the reader after load and on every change of the page's size (a ResizeObserver, and the frame's resize), and the reader sizes the frame to it. A page wider than the frame (a newsletter built at 600 px, on a phone) is scaled down with CSS `zoom` on the body until it fits, to 0.5 at most; `harbourMailWidth` is then the width it still needs (0 when it fits), and the reader makes the frame that wide inside a box that scrolls sideways. Sizes are read at zoom 1 and multiplied, as browsers disagree about `offsetHeight` under zoom. It reaches nothing but its own page.
   - Harbour's base style (Literata for the body, 24 px of padding, 16 px on a page 480 px wide or less, the theme's paper and ink as plain colours sent in the request: `?theme=light|dark`).
   - In the dark theme, mail that sets no colours of its own sits on the dark paper. A mail that does (`bgcolor`, `background` or a colour in a style) is **`designed`** (also true in the light theme): its document is inverted whole with `filter: invert(1) hue-rotate(180deg)` on a light stand-in for the dark paper, and `img`, `video`, `picture` and elements with a `url(` style are inverted again so pictures keep their colours. A client that wants the sender's own colours asks with `theme=light`.
4. **Quoted text** (`blockquote type=cite`, Gmail's and Outlook's quote blocks, `>` lines, "On … wrote:" and "Op … schreef …:") is wrapped in `<details>`, folded.
5. **Images**: every remote `src` becomes `/api/mail/img/<token>`. While the sender is not allowed, the proxy answers a blank and the reader says "4 images blocked · Show images from De Rozenhoek". `data:` images under 256 KiB stay; `cid:` images point at their part through the same proxy: the policy allows images from `/api/mail/img/` and `data:` only, so a `cid:` reference becomes `/api/mail/img/<token>` with the part's number in the token and is served without an allowance (it is part of the message). `truncated` is true when an HTML body over 2 MiB was cut.
6. **Trackers** are removed: images of 1 or 2 pixels, images from the tracker hosts in `sanitize/trackers.go`, and known redirect wrappers on links (their target is unwrapped), plus `utm_*`, `mc_eid`, `fbclid`, `gclid` and the other parameters in that file. `trackers` counts what went.
7. **`\Seen`** is set at the provider when the body is read without `peek`, for the people of the account only (another adult reading a Home mailbox conversation reads their own mailbox); a provider that refuses does not fail the read (never a read receipt, and Harbour never sends one or an MDN).
8. **`calendar`** holds a `text/calendar` part's method and event when there is one ([compose.md](compose.md#invitations)).
9. **`height`** is the server's estimate of the document's height in CSS pixels at a 680 px column (from the text and the images' declared sizes). The frame cannot be measured from outside, because it runs without `allow-same-origin`; the estimate is where it starts, and the page's own report (see 3) replaces it.
10. **`unsubscribe`** is `null` when the message has no usable `List-Unsubscribe`, else `{"oneClick": false, "http": "https://…", "mailto": "mailto:…"}` (`http` and `mailto` are left out when absent), read from the headers on every answer (nothing is stored). `oneClick` is true only when the link is https, the message has exactly one `List-Unsubscribe` and one `List-Unsubscribe-Post: List-Unsubscribe=One-Click`, and a DKIM signature that verifies, belongs to the From domain (or a parent of it) and lists both headers as signed is on the message. The key is looked up in DNS (public names only, 3 s).

| Request | Answer |
| --- | --- |
| `GET /api/mail/messages/{id}/attachments/{part}` | The part's bytes (decoded), from the cache or fetched into it, with `Content-Disposition: attachment; filename=…` (the name with direction overrides, control characters and directories removed), `Content-Type` the part's own unless it could run in a browser (HTML, XML, script: `application/octet-stream`), `Cache-Control: private, no-store`, `Content-Disposition: attachment`, `X-Content-Type-Options: nosniff` and `Content-Security-Policy: sandbox`. The app downloads it as a blob. **`?inline=1`** asks to show the part: the server sniffs the bytes, and only a PNG, JPEG, GIF, WebP, AVIF or PDF is answered with `Content-Disposition: inline; filename=…` and the **sniffed** type (`image/…` or `application/pdf`), never the type the mail wrote. Anything else (SVG, HTML, a part whose bytes do not match, any other type) is answered exactly as without the parameter, as a download. The same four headers are on every answer. The app fetches inline with the token and shows a picture in a preview and a PDF in a new tab from a blob URL Part numbers are IMAP's (`2`, `2.1`; the body of a forwarded message is `N.1`); a number that does not exist answers `404` |
| `POST /api/mail/messages/{id}/unsubscribe` | Leaves the sender's list; the client calls it only after the person confirmed. Adults only; a conversation the caller cannot read is `404`. The offer is read from the message again, never from the request. **One-click** (`oneClick` true): a `POST` of `List-Unsubscribe=One-Click` (`application/x-www-form-urlencoded`) to the https link through `netguard`, 10 s, no cookies, no `Referer`, no redirect followed, at most 64 KiB read; `200 {"done": true}` when the list answers 2xx, else `502` with `data.detail` (the list's status, a refused address, no answer). **Only a mailto link**: `201` with a new draft to that address (subject and body from the link, else "unsubscribe"), from the account the message arrived in when the caller may use it. **Only an http link, or nothing**: `409`; the client opens the link itself. 10 calls a minute per person (`429`). |
| `PUT /api/mail/senders/{address}` `{"images": true}` | `200`. Allows (or, with `false`, blocks again) remote images from that sender for the caller (`mail_senders`). Applies to every message from the address |
| `GET /api/mail/img/{token}` | No sign-in: the token is the authority. It is `base64url(payload).base64url(HMAC-SHA256)` with the payload `{u: user, m: message, i: image index, p: part number (inline parts only), e: expiry}`, signed with a key derived from `secret.key`, valid 1 hour. The proxy fetches the image's original URL through `netguard` (no private addresses, 5 MiB, 10 s, no cookies, no `Referer`), and answers it only when the sender is allowed for `u` and the bytes sniff as an image (PNG, JPEG, GIF, WebP, AVIF; SVG is refused). Otherwise a 1×1 transparent PNG with `Cache-Control: no-store` (an allowance given a moment later must show at once). An image: `Cache-Control: private, max-age=3600`. The index counts the message's remote images in document order across all its body parts. Over 50 a second for one user: `429` with `Retry-After` |

## Sender logos

`GET /api/mail/logo/{domain}`: the logo of an organisation that writes to the caller. Adults only (`403` for a kid, `401` signed out). `404` unless `{domain}` is a lower-case registrable domain (`bol.com`, not `news.bol.com` or `BOL.com`), not a personal mail provider, not the household's own domain, and the domain of a sender of mail in one of the caller's accounts (the Home mailbox included); and `404` when it has no logo worth showing. Nothing is looked up for a refused domain.

The server looks the logo up once per domain, on the organisation's own DNS and site only, never through a third-party service: (1) BIMI, the TXT record `default._bimi.<domain>` with `v=BIMI1` and an https `l=` SVG of at most 32 KB; (2) the icons the home page names (`https://<domain>/`, else `https://www.<domain>/`, at most 256 KB of it read): `rel="icon"`, `"shortcut icon"`, `"apple-touch-icon"`, largest declared first, at least 64 px; (3) `/apple-touch-icon.png`, at least 64 px; (4) `/favicon.ico` with an image of at least 48 px. Every fetch goes through `netguard` (no private addresses, redirects checked, at most 3), 5 s each, no cookies, no `Referer`; at most four lookups run at once and one domain is looked up once however many ask. The bytes are sniffed: PNG, JPEG, WebP, GIF, SVG and ICO only, a raster picture at most 256 KB and its real size checked. The answer is cached on disk (`pb_data/logos/`): a logo 7 days, a miss 1 day.

An answer: `200` with the picture, `Content-Type` the sniffed type, `X-Content-Type-Options: nosniff`, `Content-Security-Policy: default-src 'none'; style-src 'unsafe-inline'; sandbox` and `Cache-Control: private, max-age=86400`. The web app fetches it with the token as a blob, at most two at a time, once per domain per session, and shows it only in an `<img>`.

## Findings

`extract` reads the cached text of new Inbox messages outside Updates from the last 30 days, and of any message opened later. Findings are suggestions: nothing is created until a person acts ("Nothing is added until you say so").

```json
{"id": "fnd0000000000a1", "thread": "thr0000000000a1", "message": "msg0000000000a1",
 "kind": "event", "state": "offered", "confidence": 0.9, "key": "event|2026-11-13|sports day",
 "evidence": "On Friday 13 November group 5 has its sports day at Sports park West.",
 "event": {"summary": "Sports day", "start": {"dateTime": "2026-11-13T09:00:00", "tzid": "Europe/Amsterdam"},
           "end": {"dateTime": "2026-11-13T14:30:00", "tzid": "Europe/Amsterdam"}, "allDay": false,
           "location": "Sports park West", "place": null, "for": ["n00r0000000000a"], "car": false, "arriveBy": "08:45",
           "rrule": null, "role": null},
 "match": null, "result": null, "drift": null, "supersededBy": null, "created": "2026-11-09T08:12:05Z"}
```

| `kind` | Payload | Its action |
| --- | --- | --- |
| `event` | `event`: as above. `role` is `pickup` or `dropoff` for "I'll pick her up" findings; `car` is true when a drive cue names the reader; `arriveBy` is a "by 08:45" time | **Add to calendar** |
| `invite` | `invite`: `{"method": "REQUEST" | "CANCEL", "uid", "title", "start", "end", "organizer"}` (the organizer's address; the body answer's `calendar` carries the whole event) | **Accept**, **Maybe**, **Decline**; for `CANCEL`, **Remove from calendar** |
| `ics` | `ics`: `{"name", "events": [{"uid", "summary", "start", "end", "allDay", "location", "rrule", "known"}]}`: a plain calendar file (no `METHOD`, or `PUBLISH`) that came with the message: a part of type `text/calendar`, or an `application/octet-stream` or `text/plain` part whose name ends in `.ics`. `name` is its `X-WR-CALNAME` or `""`; `events` are those not yet over (a repeating one never is), by start, at most 300; `start` and `end` are `{"date"}` or `{"dateTime", "tzid"}` like an event finding's; `rrule` is as the file wrote it; `known` is true when the event is stored under that UID and says the same (below, "An update"). A cancelled event, an override (`RECURRENCE-ID`) and a second event with the same UID are left out. `state` is `known` when every event is. A file sent again in the same thread under the same `name` supersedes the earlier finding | A pick list and **Add N events** |

- **`evidence`** is the sentence the finding came from, shown under it.
- **Only events, invitations and calendar files are found**. What a letter asks a child to bring, a closed day, a sign-up and a request to buy something are not findings; closed days come from a place's feed and the plan.
- **`confidence`** is between 0 and 1; only findings at 0.6 or above are stored and shown.
- **`state`:** `offered`; `known` (already in the calendar: "In the calendar"); `accepted`; `dismissed`; `superseded` (a later message in the thread replaced it).
- **`match`:** an event finding is compared with the caller's visible calendars. An existing instance on the same day, starting within 30 minutes, whose summary shares the finding's first word (case and accents ignored) or whose `X-HARBOUR-SOURCE` is this message, matches: `{"object": "<id>", "recurrenceId": "…" | null, "changes": {"car": true}}`. With no `changes` the finding is `known`; with changes its action is **Update** (it patches that instance).
- **`result`** after an action: `{"kind": "event" | "patch" | "invite", "objects": [{"collection", "id", "etag", "created"?, "revert"?}], "at", "by"}`. `etag` is the object's ETag after the write, which Undo compares;

### Acting on a finding

| Request | Answer |
| --- | --- |
| `POST /api/mail/findings/{id}/accept` `{"edits"?: {…event fields…}, "calendar"?: "<collection id>", "response"?: "accepted" | "tentative" | "declined", "picks"?: ["<event uid>", …]}` | `200` with the finding and its `result`. |
| `POST /api/mail/findings/{id}/dismiss` | `200`. Kept, so the same finding is not offered again; logged to tune the rules |
| `POST /api/mail/findings/{id}/undo` | `200`. Within 24 hours of an accept: removes what it created (tombstones) or reverts its patch, and the finding is `offered` again. `409` after that, or when the object changed since |
| `POST /api/mail/findings/{id}/drift` | `200` with `{"text", "url"}` (Add to Drift, below) and `drift.copiedAt` set |

What **accept** writes, through `calendar` and its store (data rules: text first, a new ETag, `modseq` up):

- **event:** a VEVENT in the Family calendar (or `calendar`, which the caller must be able to write), with `SUMMARY`, the times in the household's zone, `LOCATION` and `X-HARBOUR-PLACE`, `X-HARBOUR-FOR` (when `for` is empty and the mail is in the caller's own account, the caller; the thread's answer shows an offered event so too), `X-HARBOUR-CAR` when `car`, `X-HARBOUR-SOURCE` the Message-ID, and `DESCRIPTION` "Be there by 08:45." when `arriveBy` is set. A timed event without an end lasts one hour. With a `match`, the instance is patched instead (scope `occurrence` for a repeating event).
- **invite:** see [compose.md](compose.md#invitations).
- **ics:** needs `picks`, the UIDs of the events to add (each must be one the finding lists; none, or one that is not, is a `400` on `picks`); `calendar` is the Family calendar when omitted. The mail's calendar part is read again (from the cache or the provider) and each pick is stored as the file wrote it: its own text, every property, its alarms, its overrides and the time zones it names. Only `METHOD` (not allowed in a stored object) and any `X-HARBOUR-*` line in the file are left out, and `X-HARBOUR-SOURCE` names the mail. The href is the UID's. An event whose UID the caller already sees and may write is **replaced in place** (the calendar it is in, the same href): the file's text wins, the household's own `X-HARBOUR-*` properties are kept, and the ETag changes only when the text does; the finding's `result` lists it without `created`. `result.kind` is `ics`. **Undo** removes what the accept created and leaves what it replaced as the file now has it. If a pick fails, the events this accept created are taken back and the error is returned. Nothing is stored before the request.

### Found in this thread (the rollup)

`GET /api/mail/threads/{id}` lists the thread's findings that are not `superseded` or `dismissed`, ordered by date. When a message is added to a thread, its findings are made and then compared with the thread's earlier ones:

- **The same `key`** (kind, date and normalised title), or the same invitation (its `UID`) sent again, for another day too: the newer finding wins and the older one becomes `superseded` (`supersededBy` set). An accepted older finding stays accepted, and the newer one is `known` when nothing differs, or offers **Update** for what does. The thread lists one of the two: the newer one, or the accepted one while the newer is `known`.
- **An event that only mentions an invitation** of the thread ("see you Friday at 10:00") is no finding: it starts when the invitation does, or falls on its day without a time and without an event word. An event in which the reader drives or picks someone up stays.
- **Within one message**, an event without an event word that falls on another event of the message at the same time (or on its day, when one has no time) repeats it and is dropped; its time goes to the one that stays. Two named events at one time are two findings.
- **An update** of an event already stored (an invitation or a calendar file with its `UID`) is `known` only when it says the same: the times, title, description, location, URL, status, rule and exceptions, and for a file its changed occurrences too. Anything else is `offered`, and accepting it updates the stored event. For an event the reader cannot change, or in a connected calendar (its provider brings it up to date), only the times are compared.
- **A cancelled event** in the calendar matches nothing, since the calendar does not show it.
- **A release:** a newer message whose sender says they will do it themselves on a date ("I'll do the 25th", "ik rij de 25e") supersedes the reader's `car` finding of that date. When that finding was accepted, a new finding offers **Update** with `{"car": false}`.

The test of this section: the car pool thread's rollup changes when its fourth message arrives (`shared/extract-vectors.json`, the `h4-*` cases).

### Add to Drift

Tasks live in Drift, not in Harbour. Add to Drift is offered on an event finding and on a whole thread. Without a Drift address it is hidden.

| Request | Answer |
| --- | --- |
| `GET /api/me/drift` | `{"url": "https://drift.example.org" \| ""}` |
| `PUT /api/me/drift` `{"url"}` | `200`. An `https` address (or `http` on the LAN), or `""` to remove it. Shown under "Use Harbour in other apps" (Settings › Phones and apps) |
| `POST /api/mail/findings/{id}/drift`, `POST /api/mail/threads/{id}/drift` | `{"text": "Sports day · due Fri 13 Nov · https://home.example.org/mail/t/thr…", "url": "https://drift.example.org"}` |

The app copies `text` to the clipboard, opens `url` in a new tab, and the finding shows "Copied for Drift". The title is the event's summary (a whole thread: its subject), the due date is the event's date, and the link opens the thread in Harbour. The mail stays in the Inbox until it is archived.

## AI output

See [../ai.md](../ai.md). Present only when Compass is connected, the feature is switched on and Compass made something; the app never waits for it. Every piece carries the `model` that wrote it, which the app shows under the AI mark.

- **Thread rows**, in every list and as `thread` of `GET /api/mail/threads/{id}`, may carry `"aiLine": {"text": "Your parcel arrives tomorrow.", "model": "Qwen3.5-4B"}`, one line about what is in the newest mail, made for the thread's newest date.
- **`GET /api/mail/threads/{id}`** may carry `ai`:

```json
{"ai": {"gist": {"text": "Koos asks who drives to football on the 18th. Anna drives back. You still have to say whether you drive there.", "model": "Qwen3.5-4B"},
        "replies": {"message": "msg0000000000a3", "replies": ["Yes, I can drive.", "Sorry, not this time."], "model": "Qwen3.5-4B"},
        "recipe": {"message": "msg0000000000a4", "title": "Lentil soup", "servings": 4,
                   "ingredients": ["250 g red lentils", "1 onion"], "steps": ["Soften the onion.", "Simmer 25 minutes."], "model": "Qwen3.5-4B"}}}
```

  - `gist` for a thread of four or more mails: two or three short sentences (who asks what, what was decided, what is still open for the reader), made for its current set of messages (a new mail makes a new one).
  - `replies` for the newest mail when someone else wrote it; `message` is that mail. The app puts a tapped reply at the top of a new reply and never sends it.
  - `recipe` when a mail from someone else holds one; the app offers to plan its title as a dinner (meals, [family.md](family.md)).

## Search

The index and the provider's own search, merged, narrowed by sender, recipient, attachment, days, folder and state.

`GET /api/mail/search?q=sports day&from=zoe@school.example&to=mila&has=attachment&after=2026-11-01&before=2026-11-13&in=inbox&is=unread,starred&account=<id>&limit=30`. `q` may be empty when a filter is set; with no words and no filter the answer is empty. The filters (all optional; every one given must hold):

- `from`: an address (an exact match when it holds `@`) or a part of an address or name (case-insensitive).
- `to`: a part of an address or name in To or Cc (case-insensitive).
- `has`: only `attachment` (anything else is `400`).
- `after` and `before`: days, `YYYY-MM-DD`, in the household's zone: received on `after` or later, and before `before` (so `after=2026-11-01&before=2026-11-03` is the 1st and the 2nd). A day that is not one, or `before` not later than `after`, is `400`.
- `in`: a folder, in every account searched: `inbox`, `sent`, `archive`, `drafts`, `spam` (or `junk`), `trash` and `snoozed` name the folder of that role; any other word is a folder's name or path (case ignored). A name no folder has finds nothing (and asks no provider). At most 255 letters.
- `is`: `unread` (no `\Seen`), `starred` (`\Flagged`), or both (`is=unread,starred`, or `is` twice); anything else is `400`.

The web app's search field turns `from:`, `to:`, `has:attachment`, `after:`, `before:`, `in:`, `is:unread` and `is:starred` typed among the words into these (`frontend/src/lib/mailSearchQuery.ts`). The filters narrow all three arms below:

```json
{"hits": [{"thread": "thr…", "message": "msg…", "subject": "…", "from": {"name", "address"}, "date": "…", "snippet": "…", "where": ["index", "body"], "hasAttachments": false}],
 "provider": "done"}
```

1. **The index** (FTS5 over subject, snippet and names, prefix matching) of the accounts the caller reads.
2. **Cached bodies:** words of cached bodies are indexed as keyed hashes (HMAC-SHA256 under a key derived from `secret.key`, 12 bytes, hex), never as text, so no body text lies outside the sealed cache. A query's words are hashed the same way; body search therefore matches whole words, not prefixes.
3. **The provider:** IMAP `UID SEARCH` (`TEXT`, `HEADER FROM`, `OR HEADER TO HEADER CC`, `SINCE`, `BEFORE`, `UNSEEN`, `FLAGGED`; IMAP cannot search for attachments, so the fetched rows with none are dropped, and it compares whole days, so the index narrows its hits to the household's days) on the Inbox, Archive and Sent (or the folders `in` names), or JMAP `Email/query` with `text`, `from`, `to` or `cc`, `hasAttachment`, `after`, `before`, `notKeyword: $seen` and `hasKeyword: $flagged` filters, with a 3 s budget per account. Hits not in the index are indexed as they arrive.

With filters and no words the index arm reads the sender index (`mail_messages(account, fromAddr, date)`), the partial attachment index, the folder index (`mail_messages(folder, date)`) or the account's date index (`mail_messages(account, date)`, for days, unread and starred), newest first. What a person may read is unchanged: their own accounts and the Home mailbox. Hits are merged by Message-ID and ordered by date. `provider` is `done`, `partial` (some accounts timed out) or `failed`. The palette shows mail hits next to events and contacts.

## Saved searches

A person's searches pinned under Pinned in the Mail pane, kept per person on the server (`mail_saved_searches`), so every device shows them. A saved search is the search as it is typed in the field (`query`: words and the filters above, as `from:`, `in:` and so on), a `name`, and an `account` (`""` for every account). The server keeps the text as it is; the app reads it again when the pin opens.

```json
{"id": "sav0000000000a1", "name": "from:zoe@school.example is:unread", "query": "from:zoe@school.example is:unread", "account": ""}
```

| Request | Answer |
| --- | --- |
| `GET /api/mail/searches` | The caller's saved searches, in the order pinned |
| `POST /api/mail/searches` `{"query", "name"?, "account"?}` | `201` with the pin. `query` has 1 to 500 letters; `name` (up to 100) is the query when left out; `account` must be one the caller reads (`404` otherwise). The same `query` and `account` pinned again answers `200` with the pin there is. At most 50 per person (`400`) |
| `DELETE /api/mail/searches/{id}` | `204`. Another person's pin is `404` |

Adults only, as all of mail; a person's pins go with them.

## Rules

A rule puts mail under Updates, keeps it in the Inbox, or moves it to a folder. Rules belong to a person and cover their own accounts; the Home mailbox has rules of its own, shared by the adults. What goes under Updates is rules too: each person, and the Home mailbox, has one **built-in rule**, listed with the others in one order:

| `builtin` | Name | Matches | Does |
| --- | --- | --- | --- |
| `updates` | Automated and bulk mail | `automated`: any of `List-Id`, `List-Unsubscribe`, `Precedence: bulk \| list \| junk`, `Auto-Submitted` other than `no`, an iMIP `REPLY`, or a sender local part of `noreply`, `no-reply`, `donotreply`, `do-not-reply`, `mailer-daemon`, `postmaster`, `notifications`, `notification`, `newsletter`, `news`, `nieuwsbrief`, `billing`, `invoice`, `factuur`, `receipts`, `orders`, `bestellingen` (not `info`: schools write from `info@`), unless the mail asks something of the reader (Inbox and Updates, above). A rule a person makes with `automated` has no such exception | chip `updates` |

It comes first until the person moves it. It can be renamed, turned off, moved and given Inbox or a folder; its `match` cannot be changed and it cannot be deleted (`400`: turn it off instead). Harbour makes it when it is missing (the first listing of the rules, the first mail sorted for an account).

A row with `builtin` `family` ("Family senders", matching `family`: the sender is a household member or on a card in the Family book) can exist in an older database. Harbour does not make it; one that only keeps mail in the Inbox is left out of the listing and never runs, and one that files mail in a folder is listed and runs.

```json
{"id": "rul0000000000a1", "owner": "j3ll30000000000", "account": "", "order": 3, "name": "Football club", "builtin": "",
 "match": {"from": ["@vvparkland.example"], "listId": "", "subject": "", "automated": false, "family": false},
 "action": {"chip": "inbox", "folder": "", "to": ""}, "enabled": true}
```

- **`match`** (all given parts must hold; at least one is given): `from`, addresses or `@domain`s; `listId`, the `List-Id` contains it; `subject`, the subject contains it (case and accents ignored); `automated` and `family`, as above.
- **`action`**: `chip` is `updates` or `inbox` (keeps the mail in the Inbox, which keeps later rules from putting it under Updates); a rule answers `inbox` for the stored `all` and the retired `family`, and `all` and `family` are accepted as `inbox` when written; `folder` moves the message at the provider; `to` is `spam` or `trash` and moves it to that folder of whichever account it arrives in (so a rule for all of a person's accounts can file mail too; Block sender makes one `to` spam). `folder` and `to` are not given together (`400`). At least one of the three is given. "Lighthouse" waits for X-2 and is not offered.
- `account` `""` applies to every account the person owns; a rule on the Home mailbox has `owner` `""` and the Home mailbox's `account`.
- **`order`:** the person's rules and the Home mailbox's rules are each one list. A new rule goes first (a rule made with "Always for this sender" must win over the built-in one).

| Request | Answer |
| --- | --- |
| `GET /api/mail/rules` | The caller's rules, then the Home mailbox's, each by `order` (built-in ones included) |
| `POST /api/mail/rules` | `201`. First in its list unless `order` is given |
| `PATCH /api/mail/rules/{id}` `{"name"?, "order"?, "match"?, "action"?, "enabled"?, "account"?}` | `200`. A built-in rule's `match` and `account` cannot change (`400`) |
| `DELETE /api/mail/rules/{id}` | `204`. A built-in rule answers `400` |
| `POST /api/mail/rules/order` `{"ids": ["<id>", …]}` | `200` with the rules. Puts the rules of one list (the caller's, or the Home mailbox's) in this order; ids of both lists at once answer `400` |
| `POST /api/mail/rules/{id}/apply` | `202`. Applies the rule's move (a folder, Spam or Trash) to the Inbox mail of the last 30 days (the `mail-rule-apply` job) |

Every change of a rule (made, changed, turned off, moved, deleted) sorts the Inbox of the accounts it covers again (`mail-rechip`): Inbox and Updates change at once for mail already there, moves only through `apply`. New mail in an Inbox is moved by the first enabled rule that moves mail and matches it, as it arrives.

## The mail cache (Settings › Storage)

| Request | Who | Answer |
| --- | --- | --- |
| `GET /api/mail/cache` | Admins | `{"bytes": 432013312, "cap": 2147483648, "messages": 5120, "oldestUse": "…"}` |
| `DELETE /api/mail/cache` | Admins | `202`. Deletes every sealed file under `mailcache/`, the ledger, the body search hashes and what Compass wrote about mail (`mail_ai`). The index, threads, their place under Updates and findings stay; bodies refill when opened |

The admin sees the cache on Storage, the page about where things live and what takes room.

## Senders not in Contacts

The suggestions of New contact: `GET /api/mail/senders/unknown?limit=10` (adults) → `[{"address", "name", "messages": 4, "last": "…"}]`: people (not automated senders) who wrote to the caller's accounts in the last 90 days and whose address is on no card the caller reads, most messages first. New contact's side panel shows them.

## Realtime

| Topic | Payload | Delivered to |
| --- | --- | --- |
| `mail/<account id>` | `{"account", "threads": ["<id>"], "removed": ["<id>"], "state"?: "syncing" \| "ok" \| "failing" \| "reconnect", "progress"?: {…}, "drafts"?: true, "draftVersions"?: {"<draft id>": 8}, "outbox"?: true}` | The account's people |

- **No bodies, no subjects:** a message names threads, and drafts by id and version (`0` once a draft is gone), only ([compose.md](compose.md#realtime)). Clients fetch the rows they show.
- **Folding:** at most one message per account every 250 ms.
- **The 5 s budget**: IMAP `IDLE` on the Inbox (or JMAP push) indexes a new message, classifies it and publishes within 5 s of the provider announcing it. Making findings (which needs the body) may finish after; the row then updates again.

## Configuration

| Variable | Default | Meaning |
| --- | --- | --- |
| `HARBOUR_MAIL_CACHE_GB` | 2 | The cap of the mail cache, in GiB (decimals allowed) |
| `HARBOUR_MAIL_POLL` | `5m` | How often folders without `IDLE` or push are checked |

## Rate limits

| Limit | Value | Answer |
| --- | --- | --- |
| Adding or changing an account (sign-in tests) | 10 a minute per person | `429` with `Retry-After` |
| `POST /api/mail/discover` | 20 a minute per person | `429` |
| Provider search | 1 at a time per person; a second cancels the first | |
| `GET /api/mail/img/{token}` | 50 a second per user in the token | `429` |
| `POST /api/mail/messages/{id}/unsubscribe` | 10 a minute per person | `429` |

## Errors

| Status | When |
| --- | --- |
| `400` | Invalid fields (`data.fields`) |
| `403` | Kids; another person's account; a Home mailbox change by a non-adult; `lan` by a non-admin |
| `404` | Not there, or not the caller's to read |
| `409` | A duplicate account; an undo after 24 hours or after the object changed; deleting an account while it sends |
| `422` | Discovery found Gmail; a sign-in test failed (`data.step`, `data.reason`) |
| `429` | A rate limit |
| `502` | The provider refused or failed an action (`data.detail` has its words); nothing changed |
| `503` | The account is in `reconnect`: the password must be entered again |
