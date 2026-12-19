# src/sync

The frontend data layer. It keeps enough on the device for the phone flows to work with no network.

The device keeps, in Dexie `harbour-offline` (v3): the last 12 calendar windows with their objects, whole contacts books, the dinners, the care day and week (`answers`, through `careAnswers`), the household and server config, the calendars, the ordered write queue, and sealed mail (below). What it does not keep: recurrence is not expanded in the browser, so a week beyond the warmed ones says "Not on this device yet". Writes that wait: calendar events (create, change, delete), dinners, card edits, care check-ins, and mail archive, put back, star, read or unread and move to a folder. Writes that need a connection say so ("Needs a connection"): compose and send, snooze, move to the Home mailbox, asks and answers in Care.

| Path | What it does |
| --- | --- |
| `offlineDb.ts` | Dexie `harbour-offline` v3: `windows` (12, least recently used dropped), `objects`, `cards`, `books`, `meals`, `queue` (`++seq`), `meta`, `answers` (v2), the sealed mail tables (v3) |
| `answerCache.ts` | `answers`: the last answer of a few requests (household, config, calendars, books, care), read before the network, at most 200, cleared at sign-out |
| `warm.ts` | The route loaders' first requests, and `warmDevice`: at sign-in and once a day, this week to four weeks ahead, the month, and today's care day (adults), so the phone flows open offline |
| `careQueue.ts` | The body of a queued care check-in (`care.checkin`, `care.checkin.undo`) with the moment it was pressed |
| `engine/replacedIds.ts` | The real id of an event created on this device, by its temporary id: later writes address the saved event, and a row keeps the id it was drawn with |
| `engine/hlc.ts`, `engine/hlcState.ts` | The hybrid logical clock stamping each queued write, persisted |
| `engine/events.ts` | The event bus the stores listen to |
| `engine/recordLocks.ts` | A write holds its collection's lock; realtime messages wait behind it |
| `engine/versions.ts` | Echo handling: a message not newer than the version the device took in is its own echo |
| `engine/queueProcessor.ts` | Ordered replay, backoff, pause on network errors and 429, pause on 401 (the session ended; every write kept for the same person), drop on permanent 4xx (412 refetches the object) |
| `engine/sseManager.ts` | `calendar/<id>` and `meals` topics, full refetch of open windows after a reconnect |
| `engine/index.ts`, `engine/scheduler.ts` | Starts and stops it all |
| `useConnectionStatus.ts`, `useSyncEngine.ts` | Browser and backend health into the sync store |
| `dav/operations.ts` | The writes: each stamps the clock and joins the queue |
| `dav/optimistic.ts` | Pure functions: a queued write drawn onto a range answer |
| `dav/send.ts` | Sends one queued write; `registerSender` lets the contacts operations add theirs |
| `dav/windows.ts` | The window cache with `If-None-Match`, prefetch, open windows |
| `dav/contactsOperations.ts` | Queued contacts writes (move to a folder, change, delete) with their senders, `registerContactSenders` at engine start; creates are direct |
| `mail/deviceMail.ts` | Mail on the device (Dexie v3: `mailBoxes`, `mailThreads`, `mailBodies`), every record sealed with AES-GCM under a non-extractable key in `meta`; bodies capped at 25 MB or 500; emptied at sign-out |
| `mail/mailQueue.ts` | The mail writes that may wait (`mail.thread.action`: archive, put back, move, star, read or unread), their sender, and `applyMailQueue` to draw them into a list |
| `dav/books.ts` | Contacts books kept whole in Dexie, synced from `GET /api/contacts/changes` |

## Whose data it is

`deviceOwner.ts` ties the whole database to one person. `claimDevice(id)` runs before the app opens for someone and empties every table (the sealed mail and its key included) unless `meta.owner` is already that person; `releaseDevice()` empties it on sign-out. `QueuedOp.owner` is stamped by `enqueue`, and `pendingOps` and `pendingCount` hide other owners' writes. After a session that ended without the person choosing, `releaseDevice(true)` keeps the queue and the owner for the same person, and their next sign-in sends it. `browserPush.ts` ends this browser's push subscription at sign-out and when `claimDevice` empties the device for someone else, and keeps it across a password change. Signing out with writes waiting asks first (`authStore.signOut`, `UnsentChangesModal`).

## The worker

The service worker (`src/sw`) caches only the app shell. It never touches the API, DAV or any data; everything above is this layer's, in IndexedDB. A reload with no network is answered by the worker with the shell and by this layer with the data (`e2e/offline.spec.ts`).

## Merging

Harbour merges on the server, per property. `card.patch` and `card.delete` are queued and sent through `registerSender` (`dav/contactsOperations.ts`); `card.create`, `home.create` and `card.move` need a connection and are not queued.

