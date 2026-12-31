# AI in Harbour (Compass)

Harbour's AI features come from **Compass**, the suite's local AI service (its contract is Compass's `docs/api.md`). Nothing leaves the household's own server: Harbour sends mail text to the Compass the household runs, never to a cloud model. Without Compass, Harbour has no AI features and everything else works the same.

## Connecting

- **Under Yard**, Yard sets `HARBOUR_COMPASS_URL` and `HARBOUR_COMPASS_TOKEN`; Settings › Compass then shows the status and the switches only.
- **Standalone**, an admin types the address and token in Settings › Compass and taps **Test**. The token is sealed with the household box (context `compass:token`) and never returned or logged.
- **Mail never leaves the household's network.** An address an admin types must be on the local network: a private, loopback or link-local IP address, or a local name (one label such as `compass`, or ending in `.local`, `.lan` or `.home.arpa`); anything else is refused when saved. Every connection to it goes through `netguard`'s local-only dialer, which checks the address DNS gave at the moment of connecting (a redirect's too), so a local name that resolves or is rebound to a public server is refused. Test sends the saved token only to the saved address: a new address is tested with a token typed for it. Yard's address is trusted as Yard sets it (only its host allowed on a private address).
- **Everyone knows.** Every adult's Settings › Mail accounts says, in one line, that Compass is on for the household and which features run on their mail. The switches are the household's: there is no per-person opt-out.
- Harbour asks Compass's capabilities every 10 minutes (every minute after a failure, and while Compass still loads its models and lists no tasks). A feature runs only when its switch is on **and** Compass lists its task.

## What it does

Every answer is made in the background by one worker (`mail/ai.go`), one call at a time, at Compass's `later` priority, and kept in `mail_ai`. Opening a thread or a list only reads that table; it never waits on the model. A thread that is opened (or one of whose bodies is opened) goes to the front of the worker's queue and gets everything at once, so its gist and replies arrive by realtime a little later.

- **Which threads.** Every 5 minutes the worker queues the household's newest 200 threads of the last 14 days, newest first (one cap for the whole household, not per person); a body that arrives queues its thread too. An older thread, or one past the 200, gets nothing until someone opens it: then it gets its gist, quick replies and line (not a recipe), asked at `now` priority because a person is waiting, and kept like any other answer.
- **What comes first.** The worker works in two stages, so what a person sees soonest comes first: the first stage (the line, quick replies and a recipe) of every queued thread, then the gists of the long threads among them. On a CPU, where a call takes 10 to 15 seconds, the newest threads' chips and lines come within minutes of Compass being switched on, before any gist.
- **No asking twice.** A thread whose pieces are all made (or that needs none) is noted with its newest date; the sweep leaves it alone until that date changes, while a body that arrives, a person opening it, or a change in Settings › Compass still queues it. A thread with a piece Compass could not do yet (still loading) or a failed call waiting for its retry is looked at again by the next sweep.
- **Spam and Trash.** A mail in Spam or Trash gets no quick replies and no recipe.
- **No events.** Harbour does not ask Compass for events: its own rules find them well enough.

| Feature (switch) | Compass task | Where | Made when | Cached by |
| --- | --- | --- | --- | --- |
| Thread gist (`gist`) | `thread_gist` | two or three short sentences above a thread of 4+ mails | the newest mail's body is cached | thread version (the gist's form and a hash of its message ids) |
| Lines (`lines`) | `mail_line` | instead of the snippet on a thread's row, and under the head of the open thread when it has no gist ("In it") | each thread under Updates whose newest mail is at most 10 MiB; elsewhere, a newest mail from someone else that is cached, not in Spam or Trash, and has 280 letters or more of its own text (quotes left out) | thread's newest date |
| Quick replies (`replies`) | `quick_replies` | 2 or 3 chips under the reading pane | the newest mail is from a person, not automated, not under Updates, not in Spam or Trash, and its own text (quotes left out) holds a question or a request | message |
| Recipes (`recipe`) | `recipe` | a Recipe card with **Add to meals** | the newest mail from someone else looks like a recipe (a cheap word test first), Updates included | message |

- **Gist.** Two or three short sentences: who asks or proposes what, what was answered or decided, and what is still open for the reader (only when something is). Compass is given the reader's name and writes "you" for them. The thread shows it whole, never clamped, on the AI mark ("Gist by AI").
- **Lines.** Every line costs a call, so a short mail in the Inbox gets none: its snippet already says what is in it. Updates are not fetched ahead, so the worker fetches the newest mail's body, one connection per account for its whole run (opened again after 2 idle minutes), never a mail above fetch-ahead's 10 MiB cap (that thread gets no line). The recipe test reads the same body, so a recipe newsletter is found with the lines switched off too.
- **Quick replies.** The cheap test before Compass is asked is wide on purpose: a question mark or a request ("let me know", "laat even weten", "kun je", "could you"…) in the mail's own text. Compass answers with no replies when the mail asks the reader nothing. A tap opens the reply with the text at the top of the body; when a reply to the thread is already in progress, the text goes at the top of that draft. Nothing is ever sent by itself.
- **Add to meals.** Offers this week's evenings (planned ones disabled, the first free one first) and plans the recipe's title as the dish, cooked by the person who tapped. Meals keep no ingredients, so only the dish is planned.

## Storage and failure

- `mail_ai` rows are sealed with the household box (context `mailai:<key>`), since they quote mail. A row is `ok`, `none` (Compass found nothing, or 422) or `failed`.
- **With the mail cache.** Emptying the mail cache (Settings › Storage) empties `mail_ai` too; the worker makes the answers again as bodies come back. Rows of threads that are gone (a removed account's included) are deleted on every sweep, with Compass on or off.
- **Backups.** What Compass wrote is in every backup: `mail_ai` lives in `data.db`, so PocketBase's backups (and Yard's copy of the data folder) carry it, sealed with the household key, which the backup also holds as it does for every sealed secret. It is text derived from mail, as the index's snippets are, not mail itself: the rule that mail at rest lives only in the cache holds for bodies, and the answers are short, sealed, and gone with the next cache empty. A restored Harbour shows the gists, lines, quick replies and recipes it had and does not ask Compass for them again: every row keeps its version, so the worker's sweep after the first start finds them made, although the mail cache came back empty. A row of an older version is made again as it would be without a restore: an Updates line at once (its body is fetched), a gist or quick replies once the newest mail's body is cached again (fetched ahead or opened). A row whose thread is gone after the restore is removed by the sweep, as always.
- **Failures.** A failed call, or a failed fetch of an Updates body, is retried after 1 minute, doubling to 6 hours, at most 8 times (about 4 hours); then that piece is left until its mail or thread changes. Compass being away (not reachable, a 401, a 503) does not count against the mail: the worker stops and leaves Compass alone for its `Retry-After` (at most an hour), else a minute, while bodies that arrive and threads that are opened only queue; a change in Settings › Compass ends the pause. A call that times out counts against the mail.
- **Time.** A background (`later`) call may take 10 minutes, since on a CPU it waits behind everything else Compass does; a `now` call (an older thread opened) 2 minutes. Compass lets its apps take turns within a priority, so Lighthouse summarising its backlog at `later` keeps Harbour's next call waiting for one of its calls, not all of them.
- A switch turned off hides what is stored at once and stops new calls; turned on again, the worker picks up.

## Where the code is

- `backend/internal/compass`: the client (`client.go`; it sends through the transport of Frameer's Go kit `compass`), the settings and status (`service.go`), the routes (`routes.go`), a fake Compass for tests (`compasstest`).
- `backend/internal/mail/ai*.go`: the worker and the tasks.
- Frontend: `features/mail/ThreadAi.tsx` (gist, line and quick replies), `features/mail/RecipeCard.tsx`, `features/mail/ThreadRow.tsx` (the line on a row), `features/settings/CompassSettings.tsx`. The AI mark (`AiInline`, `AiChip`, `AiBlock`) comes from Frameer.

API: [api/compass.md](api/compass.md), and `ai` and `aiLine` in [api/mail.md](api/mail.md#ai-output).
