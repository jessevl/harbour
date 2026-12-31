# Writing and sending mail

Implemented in `backend/internal/mail` (drafts, the outbox and the sender job, recipients, invitations) and `backend/internal/sanitize` (the compose set of a written mail) over `mailsrc/smtp`, `mailsrc/imap` and `mailsrc/jmap`, with `extract` for the findings and `calendar` for free times and invitations. Reading is in [mail.md](mail.md).

Every endpoint needs a signed-in adult (`household.Require(e, RoleAdult)`); kids get `403`. A person writes from their own accounts and from the Home mailbox. Times and errors follow [calendars.md](calendars.md).

## The draft

The account's Drafts folder is the truth for a draft. Harbour also keeps a sealed copy of the compose state (the fields below, which a provider's draft cannot hold: the homes, the switches, the formatted body as written) in `mail_drafts` until the draft is sent or discarded, sealed like the outbox (context `mail-draft:<id>`).

**Who opens a draft**: a draft in a person's own account is theirs alone; another adult gets `404`. A draft in the **Home mailbox** is shared by the adults: every adult who may use the Home mailbox lists, opens, saves, sends and discards it. `writer` says whose draft it is (who started it). A draft moved to a personal account (`account` changed in a save) becomes that account owner's and is private from then on. Kids never see a draft (`403`).

```json
{"id": "drf0000000000a1", "account": "acc0000000000j1", "thread": "thr0000000000w1", "inReplyTo": "<…@devries.example>",
 "kind": "reply", "to": [{"home": "urn:uuid:…", "name": "The de Vries home", "members": [{"name": "Wil", "address": "wil@example.org"}, {"name": "Silke", "address": "silke@example.org"}]}],
 "cc": [{"name": "Mila", "address": "mila@harbour.test", "card": "urn:uuid:…"}], "bcc": [],
 "subject": "Re: Play date Saturday?", "body": {"text": "Hi Wil, Saturday works!\n- Nina comes at 14:00\n…", "html": "<p>Hi Wil, <strong>Saturday</strong> works!</p><ul><li>Nina comes at 14:00</li></ul>…"},
 "attachments": [{"id": "att…", "name": "map.pdf", "type": "application/pdf", "size": 120331}, {"id": "att…", "name": "plan.png", "type": "image/png", "size": 48210, "inline": true}],
 "savedAt": "2026-11-09T07:21:40+01:00", "providerSavedAt": "2026-11-09T07:21:45+01:00", "version": 7, "writer": "j3ll30000000000", "savedBy": "m4r40000000000"}
```

| Field | Meaning |
| --- | --- |
| `kind` | `new`, `reply`, `reply-all`, `forward` |
| `to`, `cc`, `bcc` | Recipients: a person `{"name", "address", "card"?}`, or a home `{"home", "name", "members"}` ("The de Vries home · Wil, Silke"). A home expands to its adult members with an address when the message is built |
| `body` | The formatted body ([below](#the-formatted-body)): `html` in the compose set is the formatting's truth, `text` is read from it by the server. A save with `html` keeps it reduced to the compose set; a save with only `text` reads the text into the compose set. A `text` sent beside `html` is ignored |
| `version` | Raised on every save; a save with an older `version` answers `409` with the current draft |
| `writer` | The user id of the person whose draft it is; in the Home mailbox other adults see and finish it too |
| `untouched` | `true` from `POST /api/mail/drafts` until the draft's first real save or attachment: such a draft is left out of `GET /api/mail/drafts`, is not copied to the provider's Drafts, a save that carries what it already has leaves it untouched, and a save that brings the content back to what the draft started with (typed, then deleted again, with no attachment) makes it untouched again (`start` is the sum of that content), and the same reply or forward started again answers this draft instead of making another; one older than a day is removed when a draft is started |
| `savedBy` | The user id of the person whose change made this version (a save, an attachment added or removed, the start); absent on a draft last saved before it was kept |

| Request | Answer |
| --- | --- |
| `POST /api/mail/drafts` `{"account", "kind", "replyTo"?: "<message id>", "forward"?: "<message id>"}` | `201` with the draft. The body starts with an empty line for the cursor and the account's signature (its rich HTML; a picture in it becomes an inline picture of the draft, one copy per draft). A reply gets the recipients (reply-all: everyone but the account's own address), `Re:` on the subject, and "On Mon 9 Nov 2026 07:02, Wil wrote:" with the original quoted in a `<blockquote>` with its own formatting (its HTML part reduced to the compose set, else its text read into it); a forward gets `Fwd:`, the forwarded-message header (From, Date, Subject) and the original with its formatting below it, and the original's attachments |
| `GET /api/mail/drafts` | The caller's drafts and the Home mailbox's, newest first: the pane's "Drafts" |
| `GET /api/mail/drafts/{id}` | The draft |
| `PUT /api/mail/drafts/{id}` `{…the fields…, "version"}` | `200` with the draft, saved sealed at once. The provider copy follows after 5 s without another save: the message is built, appended to Drafts (IMAP `APPEND` with `\Draft \Seen`, JMAP `Email/set` with `$draft` in the Drafts mailbox), and the previous provider copy is removed. `providerSavedAt` then moves and the bar says "Saved as a draft". `from` (an address of `account`; empty is its main address, and an address the account does not have falls back to it) is sent with `account`. The From header of the message is that address with its name; the envelope sender stays the account's login for IMAP/SMTP, and for JMAP is the address itself, which must be one of the provider's Identities (else the send is refused as for any address the account may not send as). When `account` or `from` changes, the signature block (`--` and the old account's signature) is swapped for the new address's block (an alias's own signature, else its account's), or taken away when it has none, but only while the body still holds the old block exactly; a block the person edited, moved or deleted is left alone, and no block is added to a body that had none. A saved body that no longer names an inline picture the earlier saved body named (`cid:<id>`) drops that picture from the draft, so a picture taken out of the text stops counting toward the 25 MiB; a picture uploaded but not yet in a saved text stays. The answer carries the body as it was saved |
| `PUT /api/mail/drafts/{id}/remind` `{"remind": {"kind":"in","id":"3d","label":"3 days"} \| {"kind":"at","at":"<RFC 3339>","words":"…"} \| null}` | `204`. Keeps the Send menu's "Remind me if no reply" with the draft (sealed with it; the draft answers it as `remind`), or clears it with `null`. It does not change `version`, so an open editor's next save is not stale; later saves keep it. `400` for a kind that is neither `in` nor `at`, or an `at` without its time. The app asks for the reminder against the sent mail when the draft is sent |
| `DELETE /api/mail/drafts/{id}` | `204`. Discards the draft here and at the provider (`409` while it waits in the outbox) |
| `POST /api/mail/drafts/{id}/attachments` (multipart, one `file`, and `inline=1` to write a picture into the text) | `201` with `{"id", "name", "type", "size", "inline"?, "draftVersion"}` (`draftVersion` is the version the draft has now, so the next save of the editor that made the upload is not stale). With `inline=1` the file must be a PNG, JPEG, GIF or WebP by its bytes (`400` otherwise), the type is the one the bytes say, and the picture is not listed as an attachment by the app. Up to 25 MiB per message in all, pictures included (`413` beyond; the web app first scales a picture down to 2000 px on its longest side). Kept sealed in the cache's directory as part of the draft until it is sent or discarded. Raises `version` (the web app sends several files one after another, each with its upload progress) |
| `GET /api/mail/drafts/{id}/attachments/{attachmentId}` | The bytes of an attachment of the caller's draft, for the editor to show a picture it holds: an inline picture is served as its own `image/*` type, any other file as `application/octet-stream` with `Content-Disposition: attachment`; always `nosniff` and `Content-Security-Policy: default-src 'none'; sandbox` |
| `DELETE /api/mail/drafts/{id}/attachments/{attachmentId}` | `200` with `{"draftVersion"}` |

A mail written from Contacts is made with `POST` and saved at once with its To (the person, or the home as one home chip), before it opens. The web app saves 600 ms after the last key, as the event panel does, and on leaving; the provider copy waits for 5 s of quiet so a typing person does not fill Drafts with copies. A device keeps its open draft in IndexedDB until the server has it (below).

### Saving in the web app

- **One save at a time.** Edits made while a save runs are saved after it. The bar says "Saving…", "Saved", "Saved as a draft", or "Not saved yet · trying again".
- **The device's copy.** Every change is also kept in IndexedDB 250 ms later, sealed like all mail on the device (AES-GCM under a non-extractable key; table `mailDrafts`, one record per draft id: the six fields, the server version they were made from and the merge base). The copy is removed once the server has acknowledged that exact version (not when more was typed meanwhile), when the draft is discarded or gone, when the person chooses to lose the text (Close and lose it, Fold and lose it, Start and lose it), at sign-out and when another person signs in on the device. Opening the draft (page, window or inline reply) loads the copy: when it is the same as the server's it is removed; otherwise its fields are put on screen and saved. When the server's draft moved on since the copy was kept, the same field-by-field merge as for two people runs against the base the copy started from, with the same notice. A draft always has an id (it is made at the server before it opens), so a draft that never reached the server does not exist. **At start** the app looks up each kept draft: one the server no longer has or already holds in full is forgotten, and the newest one with text the server has not got opens in the compose window (on the compose page on a phone) and is saved; the others are offered at the next start or when opened from Drafts. A device without WebCrypto keeps nothing.
- **A failed save is tried again by itself**, after 2, 5, 15 and 30 seconds and then every minute, and at once with the next key. **Send** stays usable: it saves first, and when that fails it says so and sends nothing. **Close** on the compose window asks first ("Close without saving?") when what was written last could not be saved; a page that closes with something unsaved gets the browser's question. The text is also on the device, so a reload or a crash brings it back; Close, Escape on an inline reply and starting another mail ask because choosing to lose it removes that copy too.
- **Discard** puts the draft away at once with "Draft discarded" and **Undo** for 10 seconds; `DELETE` is sent when the toast ends (or at once, with `keepalive`, when the page closes before then). Undo opens the draft again with its last words, also those that were not saved yet. Closing an empty new mail discards it at once, without a toast.

### Two people on one draft

A Home mailbox draft can be open on two devices (two adults, or one adult twice). Every save carries the `version` it was read at, so the server never takes an old version over a newer one: it answers `409` with the current draft, and the web app merges.

- **The base.** The app keeps the version both sides started from: the draft as it opened, as its last save was answered, or as realtime brought it.
- **Field by field** (`account`, `to`, `cc`, `bcc`, `subject`, `body`; attachments are changed one by one at the server and are not merged): a field only this device changed keeps this device's value; a field only the other side changed takes theirs (the editor opens their body again); a field both changed to the same thing (for the body: the same words) is no conflict.
- **Both changed a field in different ways:** the server's version stays (nobody's saved words are overwritten blindly), the editor opens it, and a notice above the body says so: "Mila changed the text of this draft at the same time, so Mila’s version is shown." (`savedBy` names her; "You changed … on another device" when it was the same person.) **Show mine** brings this device's version back and saves it over hers, from her version (the notice then offers **Show Mila’s**); **Copy mine** puts this device's text on the clipboard; **OK** closes the notice.
- **Then** the merged fields are saved with the server's `version`; when nothing of this device's is left to send, nothing is sent. Three stale answers in a row count as a failed save (tried again later): a stale answer is never shown as "Saved".
- **Realtime.** While a draft is open the app follows its account's topic. A `draftVersions` entry newer than the open version is fetched and shown at once when nothing on this device waits to be saved (the editor opens the new body); otherwise the next save merges it. `0` (sent or discarded elsewhere) closes the draft when nothing here would be lost ("This draft is not there any more").

### The formatted body

A mail is written in **the compose set**: paragraphs (a line each), one heading, bulleted and numbered lists (nested up to four levels), and quotes (which nest), with **bold**, *italic*, <u>underline</u>, ~~strikethrough~~, links and line breaks inside them. Colour, highlight, two sizes, alignment, a horizontal line and pictures are kept too (below). Nothing else exists in a written mail.

- **Canonical HTML** uses only `p`, `h3`, `br`, `strong`, `em`, `u`, `s`, `a href`, `ul`, `ol`, `li` and `blockquote`, with no other attribute, `hr`, `span` and `img` for a picture (`src`, `alt`, `width` and `style` of exactly the shapes below). Inline styles are the only way formatting is written (mail clients strip `<style>`), and only these: `<span style="color:#rrggbb;background-color:#rrggbb;font-size:small|large">` (that order, each only when set; the span sits inside the marks and the link), and `style="text-align:center|right"` on `p` and `h3`. A horizontal line is `<hr>`. A list nests inside an `li` (`<ul><li>One<ul><li>Two</li></ul></li></ul>`) up to four levels, and marks nest as `strong`, `em`, `u`, `s`. An empty line is `<p><br></p>`; a line break at the end of a line gets a second `<br>`. A link keeps only an `http`, `https`, `mailto` or `tel` address; any other link is unwrapped to its words.
- **Reduction** (`sanitize.Compose`, the editor's paste and its reading of a saved draft): `b` and `i` are `strong` and `em`; `u` and `ins` are `u`; `s`, `strike` and `del` are `s`; `h1` to `h6` are the heading (`h3`); `div`s, table rows and other blocks are lines; a list inside a list item is nested under it, and one below the fourth level is flattened into the fourth; scripts, styles, remote and data images (only a `cid:` picture stays), forms and hidden text (`display: none`, `hidden`) go with their content; every other element is unwrapped to its text; white space collapses as a browser shows it.
- **Styles read** (`sanitize/compose_style.go`, `lib/richStyle.ts`): colours from hex, `rgb()`/`rgba()` and a few names, written as lower-case `#rrggbb`; a colour a mail draws by itself (grey text near black or near white, a near white highlight, transparent) is dropped, so a quoted original does not carry its default colours. Sizes from `font-size` keywords, px, pt, em and `font size`: up to 12.5 px is small, from 17.5 px large, the rest normal. Alignment from `text-align`, `align` and `center` (left, start and justify are the start of the line). A block's colour and size are inherited by its text, and so is a block's alignment by the paragraphs in it. Every other declaration is dropped. A horizontal line inside a list item is dropped.
- **Plain text** (the `text/plain` part and `body.text`): a line per paragraph or heading (a heading has no marker); list items as `- ` and `1. ` (a second line of an item indented under its words, a nested item indented two spaces a level, numbering starting again in each list); a link as its words followed by `<address>` (the address alone when the words are the address; `mailto:` and `tel:` left off); quoted lines with `> ` (`> > ` when nested, `>` for an empty quoted line); bold, italic, underline, strikethrough, colour, size and alignment as plain words; a horizontal line as `---`; no space at the end of a line except the signature separator `-- `; nothing after the last word.
- **Plain text in** (`sanitize.ComposeText`; a paste of text; a body saved without HTML; the original of a reply that has no HTML): a line is a paragraph, a run of `>` lines is a quote, a run of `- `, `* ` or `• ` lines a bulleted list, a run of `1. ` or `1) ` lines a numbered list, and a bare `http(s)` address a link.
- **Pictures** (`inline` attachments of the draft). A picture in the text is `<p><img src="cid:<attachment id>" alt="name" width="200|400" style="max-width:100%;height:auto"></p>`: Small is `width="200"`, Medium `width="400"`, Full width has no `width` and the style `width:100%;max-width:100%;height:auto`. Reading takes only a `src` of `cid:` plus 1 to 128 characters of `A-Za-z0-9._@~+=-`; remote and `data:` pictures are dropped as before. A width up to 280 px reads as Small, up to 560 px as Medium, anything else (none, a percentage) as Full width. The plain text has `[picture: name]` on a line of its own (`[picture]` without a name; `> ` in a quote). A picture inside a list item is dropped.
- `shared/compose-vectors.json` pins both directions; the Go sanitizer and the editor's serializers (`frontend/src/lib/richText.ts`, `richOut.ts`) both pass it.
- **Kept where:** the draft's sealed row holds `body.html` and `body.text`, so a draft reopens with its formatting; the provider's draft copy, a waiting outbox row (Undo, Send later, Scheduled) and the sent message hold the built MIME with both parts, sealed in the outbox. Undo gives back the draft with its formatting.

### Mail links (`mailto:`)

The web app is the browser's `mailto:` handler when the person allows it: Settings › Mail accounts calls `navigator.registerProtocolHandler('mailto', '<origin>/mail/compose?to=%s')`, and the PWA manifest carries the same as `protocol_handlers`. The browser opens `/mail/compose?to=<the mailto URL, escaped>`; the app reads it as RFC 6068 says (`frontend/src/lib/mailto.ts`): the addresses before `?`, then `to`, `cc`, `bcc`, `subject` and `body` (other headers are ignored, `+` stays a plus), and `subject`, `cc`, `bcc` and `body` given as their own parameters are added after the link's own. It makes a draft with `POST /api/mail/drafts` `{"kind": "new"}`, saves the recipients, subject and body (the text replaces the empty first line, above the signature) with `PUT`, and opens `/mail/compose/<draft>` in place of the link's address. Nothing on the server is specific to links.

### From

`GET /api/mail/from` lists the addresses the caller can send from, one entry `{account, address, name, home, alias}` each: their own accounts, then the Home mailbox, each with its main address first, then its aliases (`aliases` of the account) and, for a JMAP account, the provider's Identities (`alias` is true for all but the main address; the name is the alias's own or the account's). A reply starts from the account the original arrived in, and from the address the original was sent to (To or Cc) when that is one of the account's addresses, else from its main address; the draft's `from` names it (empty is the main address), and the reply to all leaves none of the account's addresses among the recipients. A new mail starts from `account`, else the caller's first account; the web app passes the account whose folder is on screen (`/mail/folders/<id>`), or the one an account menu's Write names.

### Recipients

`GET /api/mail/recipients?q=de vr&limit=10` (at most 50) suggests from every address book the caller can see (through `visibility`: the Family book and their own Only mine) and from the people they correspond with:

```json
[{"kind": "home", "home": "urn:uuid:…", "name": "The de Vries home", "members": [{"name": "Wil", "address": "wil@example.org", "role": "parent"}, {"name": "Silke", "address": "silke@example.org", "role": "parent"}]},
 {"kind": "person", "name": "Wil de Vries", "address": "wil@example.org", "card": "urn:uuid:…", "homes": ["The de Vries home"]},
 {"kind": "person", "name": "Ben Coach", "address": "ben.coach@club.example"}]
```

- **Homes** list the adult members (parents and sitters) that have an address; a home with none is left out. A home matches on its own name or a member's.
- **Cards** are people and organisations with an address, one answer per address; a card matches on its name or address.
- **Correspondents** are people the caller wrote to (To and Cc of their sent mail) or heard from in the last year, from the index of the accounts they can read (their own and the Home mailbox). Automated mail, mailing lists, junk and trash are left out, and so are the accounts' own addresses. A correspondent with a card is answered as the card.
- **Ranking:** a word that starts with what was typed comes before a match inside a word; then the people the caller writes with most (a message written to someone counts three times one received; a home counts its members); then homes, cards and correspondents in that order; then by name.
- Another adult's Only mine and their personal accounts' correspondents never show. Kids get `403`.

**Typed and pasted text** (the web app): an address, "Wil de Vries <wil@example.org>" or "Wil wil@example.org" becomes a chip with Enter, a comma or a semicolon; a pasted list (commas, semicolons or new lines; a comma inside quotes or angle brackets is part of the name) becomes chips at once. When the field loses focus, what is left becomes chips too, and text that is not an address becomes a marked chip ("Not an e-mail address", a press puts it back in the field to correct). Send refuses while one is there: "“wil@x” is not an e-mail address. Correct it or take it off before sending." The server stores what it is given and refuses such an address at Send with `400`.

## Sending

`POST /api/mail/drafts/{id}/send` `{"version", "sendAt"?: "2026-11-16T07:30:00+01:00"}` → `202`:

```json
{"outbox": "obx0000000000a1", "undoUntil": "2026-11-09T07:22:10+01:00", "sendAt": null}
```

1. **The message is built**: MIME with `go-message`: `multipart/alternative` of the plain text and the HTML of the compose set ([The formatted body](#the-formatted-body)), with `multipart/mixed` around it only when there are attachments; with pictures in the text the HTML part is a `multipart/related` (`multipart/alternative` of the text and the related part) whose pictures carry a `Content-ID` of `<attachment id@domain of the sender>`, which the HTML names as `cid:` (a picture the HTML no longer names is left out), a new `Message-ID` on the account's domain, `In-Reply-To` and `References` for replies, `Date` at the moment of sending, and no `Disposition-Notification-To` (no read receipts, ever). Homes are expanded to their members.
2. **It goes into `outbox`, sealed**, with `undoUntil` 10 s ahead, or `sendAt` for Send later (at least 1 minute ahead, at most 1 year). The draft stays until the message is sent.
3. **The answer** carries what the toast needs: "Sent to Wil and Silke" with Undo until `undoUntil`, or "Scheduled for Monday 07:30".

`DELETE /api/mail/outbox/{id}` is **Undo** → `200` with `{"draft": "<id>"}` while the row has not started sending: the row goes, and the draft opens again. After that it answers `409` "Already sent". Undo of a scheduled message works until it sends.

### The sender job

`mail-send` is a durable job (`jobs`), one per outbox row, run at `max(undoUntil, sendAt)`, so a restart does not lose or delay it beyond the restart:

1. The row's state becomes `sending`; Undo now answers `409`.
2. It submits the message: SMTP `MAIL FROM`, `RCPT TO` for every recipient, `DATA` (go-smtp, with the account's sealed password); or JMAP `Email/import` plus `EmailSubmission/set` with `onSuccessUpdateEmail` moving it to Sent.
3. With `sentCopy` `append` it appends the message to Sent with `\Seen`.
4. It deletes the provider's draft and `mail_drafts` row, then the outbox row: rows are deleted once sent, and publishes `mail/<account>`.
5. **On failure** the job retries with backoff for 24 hours (a refused password stops at once and sets the account to `reconnect`). The row's state is `failed` with the error; the app shows "Not sent: <reason>" with Try again and Open draft. A row that was never handed to the provider is never marked sent.

| Request | Answer |
| --- | --- |
| `GET /api/mail/outbox` | The caller's waiting and failed rows: `[{"id", "account", "draft", "subject", "to": ["Wil de Vries", "Silke de Vries"], "sendAt", "undoUntil", "state": "waiting" \| "sending" \| "failed", "error"}]`. `draft` is the id of the row's draft (empty when the message has none), so a failed row can open it without being cancelled; sending that draft again removes the failed row. Never the body. The pane's "Scheduled" and the status line ("1 scheduled for Monday 07:30") |
| `POST /api/mail/outbox/{id}/retry` | `202` for a `failed` row |
| `PATCH /api/mail/outbox/{id}` `{"sendAt"}` | `200` for a waiting scheduled row |

**Did you forget the attachment?** Before it calls this endpoint, the web app reads the plain text of the body up to the signature (`-- `) or a forwarded message, without quoted (`> `) lines and the "On … wrote:" line above them (`frontend/src/lib/forgotAttachment.ts`). When those words mention a file in English or Dutch (attach, attached, attachment, enclosed, enclosure, bijlage, bijlagen, bijgevoegd, bijgesloten, bijgaand, meegestuurd; whole words) and the draft has no attachment and none is uploading, it asks "Send without an attachment?" first. The server does not check this.

Shortcuts: Cmd/Ctrl+Enter sends; the Send button's menu has Send later with "Tomorrow 07:30", "Monday 07:30" and a picked time.

## Saved replies

Snippets of rich text an adult puts into a mail from the compose toolbar (**Insert a saved reply**). A saved reply is a person's own (only they see and change it) or shared (`shared`: the Home mailbox's, which every adult sees, uses, changes and deletes). Kept in `mail_saved_replies`; the body is reduced to the compose set as a draft's is (`sanitize.Compose`: canonical HTML, and the text read from it).

```json
{"id": "rep0000000000a1", "name": "Our address", "shared": true,
 "body": {"html": "<p>Dorpsstraat 1<br>1234 AB Amsterdam</p>", "text": "Dorpsstraat 1\n1234 AB Amsterdam"}, "updated": "2026-11-13T09:12:00Z"}
```

| Request | Answer |
| --- | --- |
| `GET /api/mail/replies` | The caller's own replies, then the shared ones, each by name |
| `POST /api/mail/replies` `{"name", "body": {"html"?, "text"?}, "shared"?: false}` | `201`. `name` has 1 to 100 letters; the body is read from its HTML (else its text) and must hold some text, up to 20,000 letters (`400` otherwise). At most 200 replies per list (`400`) |
| `PATCH /api/mail/replies/{id}` `{"name"?, "body"?, "shared"?}` | `200`. The caller's own reply or a shared one; `shared` moves it between the caller's list and the shared one. Another person's own reply is `404` |
| `DELETE /api/mail/replies/{id}` | `204`. As for `PATCH` |

Adults only, as all of mail. The web app reads the list once per session, when a mail is first written (`stores/savedReplyStore`); choosing one in the toolbar's menu inserts its HTML at the cursor through the compose set, as a paste is (`richEditor.insertRich`). The Saved replies page (`/mail/replies`) makes, changes and deletes them; nothing here is sent anywhere by itself. A person's own replies go with them.

## Insert a time you're free

The compose bar's **Free times** button opens "Insert when you're all free": who (you, always, and each household adult on To and Cc as a toggle, sent as `people`), the length (30 minutes, 1 hour or 2 hours, sent as `minutes`), the next seven days (`days=7`), a preview of `text`, and **Insert**, which puts `text` at the cursor and makes no event. An empty `text` reads "No time when you're all free in the next week."

`GET /api/mail/free?from=2026-11-10&days=7&minutes=60&people=<id>,<id>` → `{"slots": [{"start": "2026-11-10T14:00:00+01:00", "end": "2026-11-10T16:00:00+01:00"}], "text": "I'm free on Tuesday 10 November from 14:00 to 16:00, or on Wednesday 11 November from 09:00 to 11:00."}`.

- **Who:** the caller, plus any household people among `people` (the recipients who are in the household). Their busy time is read at the caller's level (free-busy, never details), from every calendar that makes them busy; an all-day event (a day off, a trip) busies its whole days unless it is marked free.
- **When:** weekdays 09:00 to 17:00 and Saturdays 10:00 to 16:00 in the household's zone, slots of at least `minutes`, at most three, the earliest first.
- **`text`** is in the draft's language, ready to insert at the cursor: `lang=en|nl` when the caller says it, else the language of the draft named by `draft=<id>` (read from its subject and text, as a reply's quote is), else English. The compose screens send `draft`.

## Invitations

Invitations go out as iMIP (RFC 6047): a mail with a `text/calendar` part, from the organizer's own account.

**Out.** An event with attendees has an organizer: the person whose account sends.

| Request | Answer |
| --- | --- |
| `POST /api/calendar/events/{id}/invitations` `{"account"?, "attendees"?: ["a@example.org"], "message"?: "…"}` | `202` with the outbox row. An attendee listed who is not on the event yet is added to it. Sends `METHOD:REQUEST` to the attendees (all, or those listed) from `account` (default: the caller's first account). Sets `ORGANIZER:mailto:<account address>` and each attendee `PARTSTAT=NEEDS-ACTION;RSVP=TRUE` on the stored event first. Goes through the outbox with Undo |
| (automatic) a time, place or rule change of an event with attendees, made through the calendar API | The panel asks "Send the change to 3 people?"; yes sends `REQUEST` with a raised `SEQUENCE` through the same endpoint |
| (automatic) deleting such an event | The panel asks "Tell the 3 people?" and, before it deletes, posts the same body with `"method": "CANCEL"`; that sends `METHOD:CANCEL` (the event is not touched; STATUS:CANCELLED and a raised sequence travel in the copy) |

**In.** A message with a `text/calendar` part is read when it is indexed:

- **`calendar` in the body answer** ([mail.md](mail.md#reading)) is `{"method", "uid", "sequence", "organizer": {"name", "address"}, "attendees": [{"name", "address"}], "event": {…the event model…}}` for a `REQUEST`, `CANCEL` or `REPLY` part, else `null`.
- **`REPLY`** from an attendee to an event Harbour stores with the account's address as `ORGANIZER` (matched by `UID`, then `SEQUENCE` not older): the attendee's `PARTSTAT` is written to the event (a calendar write through `calstore`). A REPLY is believed only when its ATTENDEE is the sender of the mail, it names the stored UID and its SEQUENCE is not older; anything else is ordinary mail. This is the organizer's own data, so it needs no action ("replies update attendee status"). The mail goes to Updates (the built-in rule "Automated and bulk mail").
- **`REQUEST`** from someone else: an `invite` finding ([mail.md](mail.md#findings)). **Accept**, **Maybe** or **Decline** (`POST /api/mail/findings/{id}/accept` `{"response": "accepted" | "tentative" | "declined", "calendar"?}`, `accepted` by default) stores the event under the invitation's UID in the caller's personal calendar (or `calendar`) with their `PARTSTAT` (Decline stores nothing; an event already stored under that UID is patched: title, description, location, URL, status, times, rule, exceptions and attendees; an invitation with a `RECURRENCE-ID` patches that occurrence of a stored series only), and sends a `REPLY` from the account it arrived in, through the outbox with Undo.
- **`CANCEL`** for an event the caller stores (same `UID`): an `invite` finding with **Remove from calendar**. With a `RECURRENCE-ID` only that occurrence of a stored series is removed. Removing is not undone by the finding's Undo (the event is a tombstone, as after any delete).
- Undo of an accepted `invite` finding (within 24 hours) removes the event it stored and takes the REPLY back while it still waits in the outbox; a REPLY that has gone stays sent.
- **`COUNTER`**, `REFRESH`, `ADD` and `DECLINECOUNTER` are left as ordinary mail.

## Realtime

Drafts and the outbox change `mail/<account>` with `{"account", "drafts": true}` or `{"account", "outbox": true}`, delivered to the account's people, so the pane's Drafts and Scheduled and the status line refresh. A draft that was started, saved, given or relieved of an attachment, sent or discarded is also named with its new version, `"draftVersions": {"<draft id>": 8}` (`0` once it is gone), so an editor open on another device can follow ([Two people on one draft](#two-people-on-one-draft)). A message never carries text.

## Errors

| Status | When |
| --- | --- |
| `400` | Invalid fields (`data.fields`): no recipient, an address that does not parse, a `sendAt` in the past or over a year ahead |
| `403` | Not an adult; an account the caller may not send from |
| `404` | Not there, or not the caller's (a draft in another person's own account, or another person's outbox row) |
| `409` | A stale draft `version` (with `data.draft`); Undo after sending started |
| `413` | Attachments over 25 MiB |
| `502` | Reading the original of a reply or forward failed at the provider. The provider's refusal of the draft copy is not an answer of the save (the copy is made 5 seconds later by a job, tried three times): the sealed draft is kept and `providerSavedAt` stays where it was, which is what the bar's "Not saved to Drafts yet" reads |
| `503` | The account is in `reconnect` |
