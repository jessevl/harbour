# Contacts

Implemented in `backend/internal/contacts` (books, folders, cards and homes from JSON, Coming up, duplicates, paste-to-parse, import) over `calstore`. Phones reach the same cards over CardDAV ([dav.md](dav.md)).

Every endpoint needs a signed-in household member and starts with `household.Require`. Times and errors follow [calendars.md](calendars.md).

## Books

There are two books:

- **The Family book** (`family-book`): one per household. Adults read and write it; kids only read it.
- **Only mine** (`contacts`): one per adult, private to them. Kids have none; Settings › Storage says "Family book only".

`GET /api/contacts/books`:

```json
[{"id": "c0l1b00k0000001", "slug": "family-book", "name": "Family book", "family": true, "readOnly": false,
  "modseq": 233, "ruleEpoch": 1, "davPath": "/dav/addressbooks/k2v8n3x9q4w7e1r/family-book/",
  "counts": {"people": 61, "homes": 14, "unfiled": 0},
  "folders": [{"id": "f0ld3r00000sch1", "name": "School and friends", "icon": "folder", "order": 3, "people": 14, "homes": 9}]}]
```

The Family book is listed first, then the caller's Only mine. `counts` and `folders` count the cards of that book only. A kid reads the Family book and has no other (a kid does not sign in). A card of the Family book can hold care: the care names it by the card's UID (`care.md`, Contacts).

## Folders

Folders sort a book's cards: Our household, Relatives, School and friends, Clubs and Home services in the Family book; Work and Everyone else in Only mine. They are rows of `contact_folders`, and a card points at its folder from the `folder` column beside its text, never from the text itself.

**Why.** There were three ways to map folders, and two of them break on phones:

- **One address book per folder** hides every folder but the first on an iPhone or a Mac, which show one book per account. It also gives DAVx⁵ users seven Android accounts.
- **`CATEGORIES` in the card** is lost when iOS edits the card, because iOS drops `CATEGORIES`.
- **A column beside the card** is the choice. No phone can lose it, phones see one flat book with its homes, and moving a card between folders changes nothing a phone has to fetch.

| Request | Who | Answer |
| --- | --- | --- |
| `POST /api/contacts/folders` `{"book", "name", "icon"?}` | Who may write the book | `201` with the folder, at the end of the order |
| `PATCH /api/contacts/folders/{id}` `{"name"?, "icon"?, "order"?}` | As above | `200` |
| `DELETE /api/contacts/folders/{id}` | As above | `204`. Its cards become unfiled |

- **Seeded folders:** a new household gets the five Family book folders, and a new adult the two Only mine folders, in the order above.
- **Cards from phones** arrive with no folder. The pane shows "Not filed" with a count while there are any.
- **Moving a card** between folders is `PATCH` with `folder` (below). It raises the book's `modseq`, so the app's sync sees it, but it leaves the card's text and ETag alone, so phones fetch nothing.

## The card

Cards travel as JSON whose fields map to vCard properties. Harbour models these fields and keeps everything else in the stored card untouched, Apple's `itemN.` groups and `X-ABLabel` included.

| Field | vCard | Notes |
| --- | --- | --- |
| `kind` | `KIND` (4.0) or `X-ADDRESSBOOKSERVER-KIND` (3.0) | `individual`, `group` (a home) or `org` |
| `name` | `FN`, `N` | `{"full", "given", "family", "prefix", "suffix"}` |
| `nickname` | `NICKNAME` | |
| `org`, `title` | `ORG`, `TITLE` | |
| `phones` | `TEL` | `[{"value", "types": ["cell"], "pref": true}]`; a group label (`item1.TEL` with `item1.X-ABLabel`) is kept on edit |
| `emails` | `EMAIL` | Same shape |
| `addresses` | `ADR` | `[{"street", "locality", "region", "postcode", "country", "types", "label"}]` |
| `birthday` | `BDAY` | `"2018-12-02"`, or `"--12-02"` without a year (and Apple's `1604` form read as no year) |
| `notes` | `NOTE` | "Our notes" |
| `urls` | `URL` | |
| `photo` | `PHOTO` | Read-only: `"/api/contacts/cards/{id}/photo"` or `null` |
| `user` | `X-HARBOUR-USER` | The household person this card is (Our household) |
| `knowsVia` | `X-HARBOUR-KNOWS-VIA` | `[{"person": "<user>", "how": "same class as Linde"}]` |
| `members` | `MEMBER` (4.0) or `X-ADDRESSBOOKSERVER-MEMBER` (3.0), with `X-HARBOUR-ROLE` | Homes only: `[{"card": "urn:uuid:…", "id": "<object id or null>", "role": "parent" \| "child" \| "sitter" \| "teacher" \| "other"}]` |

Read-only fields come with every card: `id`, `book`, `folder`, `href`, `uid`, `etag`, `version` (`"3.0"` or `"4.0"`), `homes` (the ids of the homes it is a member of) and `updated`.

### Homes

A household of friends is a group card:

- **`members`:** its people, each a card of its own.
- **Roles:** each member has one, as one `X-HARBOUR-ROLE;X-MEMBER="urn:uuid:…"` line on the home; a member without a line is `other`.
- **The address** is held once, on the home's `addresses`; members' cards do not repeat it.
- **Membership:** a person can be in more than one home.
- **On phones:** a home shows as a group; macOS and DAVx⁵ list it with its members.

The lines under a home, such as "Linde's family · Nina's friend", are written by the app from the members, their roles and `knowsVia`. "Message all" opens a mail to the adult members (parents and sitters) with an address. It opens a draft in Compose.

## Syncing the books to the app

The app keeps both books whole on the device, since they hold hundreds of cards, not thousands. List, search, sort ("Name · A to Z") and filters run there, so they are instant and work offline.

`GET /api/contacts/changes?book={id}&since=233.1`

```json
{"book": "c0l1b00k0000001", "modseq": 241, "ruleEpoch": 1, "reset": false,
 "upserts": [{"id": "0bj3ct00000c001", "kind": "group", "name": {"full": "The de Vries home"}, "...": "a card"}],
 "removed": ["0bj3ct00000c077"]}
```

- **`since`:** the `modseq.ruleEpoch` the device last had. Empty, older than the book's `purgedModseq`, or with another `ruleEpoch`, it gives `reset: true` and every card. The device then replaces its copy.
- **Paging:** at most 1,000 upserts per answer, in `modseq` order; then the answer's `modseq` is that of the last card sent. The device asks again with the answer's `modseq.ruleEpoch` until `upserts` is shorter than a page. A `since` whose `ruleEpoch` is not the book's current one resets: the device gets every card again, from the first page.

`GET /api/contacts/cards/{id}` returns one card.

## Creating

| Request | Who | Answer |
| --- | --- | --- |
| `POST /api/contacts/cards` `{"book", "folder"?, "card"}` | Who may write the book | `201` with the card |
| `POST /api/contacts/homes` `{"book", "folder"?, "home", "members": [{"card": {...}, "role"} \| {"id", "role"}]}` | As above | `201` with `{"home", "members": [...]}` |

`POST /api/contacts/homes` makes the new member cards and then the home ("Create the Benali home"). It is not one transaction: when a later write fails, the cards made so far are removed again (tombstones), so nothing is left half-made. Harbour writes new cards as vCard 4.0, with a new `urn:uuid:` UID and the href `<uuid>.vcf`. `400` comes with `data.fields`, for a card without a name or an unknown member.

## Changing

`PATCH /api/contacts/cards/{id}` `{"changes": {"phones": {"from": [...], "to": [...]}}, "folder"?: "<folder id or empty>"}`

- **Merging:** per field, as for events ([calendars.md](calendars.md#changing-an-event)). The stored value wins nothing; the last writer wins, and a field changed by someone else since `from` is listed in `conflicts`. List fields (`phones`, `emails`, `addresses`, `urls`, `knowsVia`, `members`) change as a whole.
- **What changes in the text:** only the changed lines, in the card's own version (3.0 or 4.0).
- **No `If-Match`** is needed.
- **Every modelled field** can be changed: `name` (as `{full, given, family, prefix, suffix}`; a card needs a name), `nickname`, `org`, `title`, `phones`, `emails`, `addresses`, `birthday` (`YYYY-MM-DD` or `--MM-DD`, empty removes it), `notes`, `urls`, `knowsVia` and, for a home, `members` with their roles. `kind` and `photo` cannot be changed. The app's Edit card form sends only the fields that changed, each with the value it started from.
- **What phones see.** A change rewrites only those lines of the stored text and raises `REV`, so the card's ETag changes, the book's `modseq` is raised and `sync-collection` lists the card; every other line, parameter and `itemN.` group the phone wrote stays as it was. A phone fetches the card and shows the new number.
- **Folder only:** a `folder` change is a column write, not a text write (Folders, above).
- **The answer:** `200` with `{"card", "conflicts"}`. A card the caller reads but may not write answers `403`, as does a book the store holds read-only; a provider that does not answer answers `503` and changes nothing; a change that cannot be applied answers `400` naming `changes`; any other failure answers `500` without detail.

**Whole-card changes** need `If-Match` (`428` without it, `412` with the current card in `data.card` when stale):

| Request | What |
| --- | --- |
| `POST /api/contacts/cards/{id}/move` `{"book", "folder"?}` | Moves the card to the other book: a tombstone in one, a new object with the same UID in the other |
| `DELETE /api/contacts/cards/{id}?withMembers=false` | The card becomes a tombstone (Contacts asks first: "Delete card" or "Delete home"); `sync-collection` reports it as removed (`404`) to the phones. A home's members stay, unless `withMembers=true` deletes those in no other home. A deleted person leaves the homes that listed them |

## Coming up

`GET /api/contacts/coming-up?weeks=6` lists the birthdays in the next `weeks` weeks, soonest first. It covers the Family book and the caller's Only mine, in the shape of [calendars.md](calendars.md#birthdays). The pane writes the sentence: "Opa turns 74 on Sunday. Linde turns 9 on 2 December." A day within the coming week is named by its weekday, and a later one by its date.

## With us

`GET /api/contacts/cards/{id}/with-us` answers `{"instances": [...], "mail": []}`: up to five of the next 60 days' instances linked to the card, soonest first, in the shape of a range instance. An instance counts when its `place` is the card or one of its homes, or when an attendee's address is one of the card's. Only instances the caller sees at Everything are listed: below that the event's place is hidden, and so is the link. `mail` lists recent mail with the card.

## Duplicates

Duplicates are found across both books by e-mail address and phone number.

- **Keys:**
  - an address is lowercased and trimmed;
  - a number is normalised to E.164 in the household's region (`household.settings.phoneRegion`, default `NL`): spaces, dashes and brackets go, `00` becomes `+`, and a leading `0` becomes the country code;
  - numbers with fewer than 8 digits are not keys.
- **The index:** keys are rebuilt from the text on every write, in `dav_contact_keys`.

| Request | Answer |
| --- | --- |
| `GET /api/contacts/duplicates` | Groups of cards that share a key, across the Family book and the caller's Only mine: `[{"keys": [{"kind": "email", "value": "wil@…"}], "cards": ["<id>", "<id>"]}]`, without the pairs someone dismissed |
| `POST /api/contacts/duplicates/dismiss` `{"cards": ["<id>", "<id>"]}` | `204`. The pair is not suggested again |
| `POST /api/contacts/merge` `{"keep", "drop", "etags": {"keep", "drop"}}` | `200` with the kept card, or `412` when either ETag is stale |

**What a merge does:**
- The kept card gains the dropped card's phones, addresses and e-mail addresses that it lacks (compared by key), and its URLs and `knowsVia` lines.
- It also takes the dropped card's nickname, organisation, title and birthday, where it has none of its own. Notes are joined.
- Homes that listed the dropped card list the kept one instead.
- The dropped card becomes a tombstone.
- Merging a card out of the Family book needs an adult.

## Paste to parse

`POST /api/contacts/parse` `{"text"}` reads a pasted signature, vCard or message, or a typed name. The app calls it 250 ms after the text stops changing, and highlights what it found.

- **Why on the server:** a paste happens once, not on every keystroke. The server already has the vCard parser, the phone normaliser and the household's cards to match against, so the browser needs none of them. Typed entry differs: it parses on every keystroke, so it runs in the browser.

```json
{"kind": "home",
 "home": {"name": {"full": "The Benali home"}, "addresses": [{"street": "Kerkstraat 12", "locality": "Breda"}]},
 "members": [{"card": {"name": {"full": "Fatima Benali", "given": "Fatima", "family": "Benali"}, "phones": [{"value": "+31612345678", "types": ["cell"]}], "emails": [{"value": "fatima@example.org"}]}, "role": "parent"},
             {"card": {"name": {"full": "Yara Benali", "given": "Yara", "family": "Benali"}}, "role": "child"}],
 "knowsVia": [],
 "spans": [{"field": "name", "start": 0, "end": 13, "text": "Fatima Benali"}, {"field": "relation", "start": 15, "end": 25, "text": "Yara's mum"}],
 "matches": []}
```

- **What it finds:**
  - **vCards:** one card fills the fields; several go to the import flow instead (`kind: "import"`).
  - **Contact details:** e-mail addresses; phone numbers (Dutch and international forms, normalised as for duplicates); and Dutch and English postal addresses (a street with a house number, a postcode `1234 AB`, a town).
  - **The name:** the first run of two to four capitalised words, or a signature's first line.
  - **Relations:** "Yara's mum", "Faas's dad", "moeder van Yara", "vader van Faas". A relation makes the result a home, with the named child as a member with the role `child`, and the person as `parent`.
  - **Knows us via:** a household child, or a child's school group (`users.schoolGroup`), named in the text gives a `knowsVia` suggestion.
- **Spans** use UTF-16 offsets, end exclusive, as in `shared/when-vectors.json`. `field` is one of `name`, `phone`, `email`, `address`, `relation`, `knows`.
- **`matches`:** the ids (`id`, as in `GET /api/contacts/cards/{id}`) of cards that share a key with the result, so the page can offer "Already in Contacts". A key is an e-mail address of the result (lowercased) or a phone number of it (E.164 in the household's region), for the primary card and every member. Only cards in books the caller reads are listed, each once, in key order; it is `[]` when nothing matches.
- **Tests:** Go table tests in `contacts/parse_test.go`, with an English example and its Dutch twin. The rules move into the shared extraction vectors when mail extraction arrives.

Nothing is saved until the person creates the card.

## Import and export

`POST /api/contacts/import` (multipart: `file`, `book`, `folder`?, `onDuplicate`: `skip` \| `add` \| `merge`):

- **vCard:**
  - **3.0 and 4.0** are stored as given; a card without a UID gets one.
  - **2.1 cards** (Android's export) are converted to 3.0 first, with quoted-printable decoded and `CHARSET` dropped.
- **CSV:** the export headers of Google Contacts and Outlook, and a plain header row of `Name`, `E-mail`, `Phone`, `Address`, `Birthday` and `Notes`. Other columns go into `NOTE` as `Header: value` lines.
- **Duplicates** are checked by key as each card arrives.
- **The answer:** up to 200 cards, `200` with the result `{"added", "merged", "skipped", "failed": [{"index", "message"}]}`. More than 200, `202` with `{"job": "<id>"}`; the progress arrives on `jobs/<id>` ("Importing 214 of 312"), and the app follows `GET /api/jobs/{id}` until the job is done, with the result (the same object) in the job's `result`.

`GET /api/contacts/export?book={id}&folder={id}?` answers `text/vcard` with every card as stored.

`GET /api/contacts/me/card` answers the caller's own card (the Our household card with their `X-HARBOUR-USER`) as vCard 3.0, for the QR swap at the school gate. The app draws it as a QR code, which iOS and Android cameras add as a contact. A QR scanned in Harbour goes through paste-to-parse.

## Realtime

| Topic | Payload | Delivered to |
| --- | --- | --- |
| `contacts/<bookId>` | `{"book", "modseq", "ruleEpoch", "changed": ["<id>"], "removed": ["<id>"]}`, at most every 250 ms per book | Members who may read the book |
| `jobs/<id>` | `{"state", "done", "total", "result"?}` | The person who started the job |

The device then calls `GET /api/contacts/changes` with its `since`. Messages never carry card data.

## Errors

| Status | When |
| --- | --- |
| `400` | Invalid fields (`data.fields` maps each field to a message), an unreadable import file |
| `403` | The caller may not write the book (kids, the other adult's Only mine) |
| `404` | Not there, or not visible to the caller |
| `412` | A stale `If-Match` or merge ETag; `data.card` holds the current card (the kept card for a merge) |
| `413` | An import file over 20 MiB |
| `428` | A whole-card change without `If-Match` |
