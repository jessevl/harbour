# Product

What Harbour does today, section by section. How it is built is in [architecture.md](architecture.md), what it does not do in [limitations.md](limitations.md).

Harbour is one app for a household's mail, calendar, contacts and care planning. It serves the family's calendars and address book to phones over CalDAV and CardDAV, reads and sends mail through each person's existing provider, and can keep calendars and contacts in step with Microsoft, Google, iCloud and other CalDAV servers.

## People and sign-in

- **First run.** The setup screen names the household, picks its time zone, makes the first admin and can add the other people. On a standalone server it needs the one-time setup link that Harbour prints when it starts.
- **Adults and kids.** An adult signs in, as an admin or a member. A kid is a profile that never signs in: a name, a colour, a birthday, a calendar and care. Someone who looks after the children without an account, such as a grandparent or babysitter, is a contact in the Family book.
- **Invitations.** An admin makes a link for an adult and shares it. The person sets an e-mail address and password and is signed in.
- **Onboarding.** Every adult who gets a sign-in is walked through mail, calendar and contacts: use Outlook, iCloud, Google, another provider or start fresh. It can be put off and picked up later from Settings › Profile.
- **Sessions.** Every signed-in browser is listed and can be signed out alone. When a session ends, changes not sent yet stay on the device and go out after the same person signs in again.
- **Under Yard.** When [Yard](https://github.com/jessevl/yard) runs Harbour, adults and their sign-in come from Yard. Kids stay in Harbour.

## The app around the sections

- **Layout.** On a computer: a rail with Mail, Calendar and Contacts, a pane with the section's list, and the stage. On a phone: a tab bar with Mail, Calendar, People and Settings and a create button in the middle. Panes can be resized, and each device keeps its own widths.
- **Search and commands.** Ctrl or Cmd + K finds mail, events and contacts and offers actions. `?` lists every keyboard shortcut.
- **Offline.** The calendar from this week to four weeks ahead, the address books, the care plan and the mail opened before can be read without a connection. Most changes are kept on the device and sent later; what cannot wait says "Needs a connection".
- **Status.** A small dot after the title shows whether everything is saved, waiting, offline or failing, and leads to the page that fixes a failing source.
- **Undo.** What can be taken back has Undo in its message. What cannot asks first.
- **Themes.** Light and dark, comfortable or compact.
- **Install.** Harbour is a web app that can be installed on a phone or computer. A new version waits until you press Reload.

## Calendar

### Views

- **Day, Week, Month, Year, Agenda and Lanes.** Lanes is the week with a row per person, so who is where reads across. A phone has Day, 3 days, Month and Year.
- **People and calendars.** The pane switches people, calendars, work calendars, public holidays and care handoffs on and off. Everything, Mine and Work set these switches in one click.
- **Colour.** An event shows in the colour of the person it is for. An event for several people is gray with an avatar for each. An event that still needs a person says "Who?".
- **Family band.** Each child's care and the day's dinner sit in a band under the hours, folded to one line until it is opened.
- **Week start.** The household chooses Monday or Sunday. Week numbers follow ISO.
- **Second time zone.** Day and Week can show the hours of another zone beside the household's.
- **Print.** The week or the month prints as a plain landscape sheet.

### Making and changing events

- **Typed entry.** "Tim football Wed 16:45 to 18:15 at De Mussen" becomes an event with its person, day, time and place. English and Dutch are understood, and so are repeats, guests and time zones.
- **Drag.** Pull out a slot to make an event, drag an event to move it, drag its edge to change its length. The same works with Alt and the arrow keys. On a touch screen a long press lifts an event in the day and week grid.
- **Details.** Who it is for, place, notes, reminders, repeat, time zone, travel time before it, Needs the car, Busy or Free, and a video call (a new Jitsi room or a pasted Zoom, Teams, Meet, Whereby or Jitsi link). Edits save as you type.
- **Repeating events.** A change goes to this event, this and following, or all.
- **Copy, paste and duplicate.** The copy has no guests.
- **Deleting.** A delete has Undo. Recently deleted keeps whole events for 30 days, also those deleted on a phone.
- **Import.** Choose events from an `.ics` file. Importing the same file again updates them.

### Planning with others

- **Guests.** Guests are invited by mail from your own account and their answers appear on the event. After a change Harbour asks whether to tell them.
- **Free and busy.** Making or moving an event shows the busy time of the household members on it. Find a time lists the stretches in which all of them are free.
- **The car.** Two events that need the car at the same time are both marked.
- **What others see.** For each of your calendars you choose what every other adult and the kids see: nothing, busy, busy with place, titles or everything. A preview shows the result. Kids see adults' personal and work calendars as busy at most.
- **Share as a link.** A calendar can be published as a secret `.ics` address, with busy times only or full details. The link can be replaced or revoked.

### Days around the events

- **Dinners.** A row under the week holds one dinner a day: the dish, who cooks, or no cooking. Dishes made before are suggested. Phones get them as a Dinners calendar.
- **Birthdays** come from the address books.
- **Public holidays** of the Netherlands, Belgium and Germany are worked out by rule.
- **Term time.** A repeating event marked term only skips the school holidays, on phones too. The Dutch school holidays per region are built in; any calendar or feed can serve instead.
- **Reminders** show while the app is open and, if you turn it on, as push messages. Each calendar can have a default reminder.

## Care

Care planning answers who looks after which child, who drops off and who picks up.

- **The plan** (Settings › Care plan) holds the usual week per child in half days, alternating weeks and term time included, the places with their hours and closed days, the contacts who help, and away days.
- **Add care** shows a live preview with clashes before anything is saved. A draft stays in the plan only. Care can be changed or stopped from a date on; past days stay as they were.
- **In the calendar** each child's care is one line a day: who drops off, where, who picks up. Press it to swap the day or call in sick.
- **Drop-offs and pick-ups** are events in the Family calendar. Change the time or the person on one day by dragging or opening the event. Siblings with the same handoff share one event. One without a person is counted in the status line.
- **Asking a contact.** A grandparent or babysitter gets an e-mail with two answer links and needs no account. The first yes settles it.
- **Sick days.** The sick sheet shows who is free to stay home, prepares a mail to the school or daycare, and opens the day's drop-offs and pick-ups.
- **On phones** care is a read-only calendar of its own, off in the web calendar.

## Contacts

- **Two books.** The Family book, which adults and kids see, and Only mine, which only you see. Folders sort the cards.
- **Homes and people.** A home holds its members with their roles and the address once. Writing to a home reaches its adults.
- **New cards.** Paste a signature, a message or a vCard and Harbour fills in the form. People who wrote to the family recently are suggested.
- **Import and export.** vCard 2.1, 3 and 4, and CSV from Google Contacts or Outlook.
- **Duplicates.** Cards with the same address or number are shown side by side to merge or keep apart.
- **On a card:** call, write, the coming birthdays and what is planned with them.

## Mail

Harbour does not host mail. Each adult adds their own account (IMAP and SMTP, JMAP such as Fastmail, or a Microsoft sign-in), and an admin can add a shared **Home mailbox** that every adult reads. Harbour finds the server settings from the address and tests the sign-in before it saves anything. Kids have no mail.

### Reading

- **One Inbox.** All accounts come together, with each account's folders under it. Newsletters and automated mail wait behind one Updates row at the top; bills, payment requests, deadlines, appointments and account warnings stay in the Inbox, whoever sent them. Move a thread by hand or with a rule when that is wrong.
- **Conversations** show the newest message open and fold the rest.
- **Safe by default.** HTML mail runs no scripts. Remote pictures stay off until you allow the sender, and tracking pixels and link trackers are removed.
- **Found in this mail.** Events and invitations in a mail are offered above its text, each with the sentence it came from. Nothing is added until you say so. A calendar file offers its events to pick from.
- **Unsubscribe** calls the list itself when the sender's signature allows it, or opens the sender's page.
- **Search** looks through the index, opened mail and the provider, with filters such as `from:`, `has:attachment`, `after:` and `in:`. A search can be saved.

### Acting on mail

- **Archive, move, star, read, Spam and Trash** are done at the provider. Quick actions on a row and the phone's swipes are yours to choose.
- **Snooze** brings a thread back at a time you pick, in your other mail apps too.
- **Remind me if no reply** puts a thread back on top when nobody answered.
- **Move to Home mailbox** hands a thread to all adults.
- **Rules** file mail, send it to Updates or keep it in the Inbox. Block sender makes a rule that sends their mail to Spam.
- **Add to Drift** copies a task for [Drift](https://github.com/jessevl/drift), which holds tasks and lists.
- **Drag** a thread to a folder, or to the calendar to make an event from it.

### Writing

- **Where you are.** A reply opens under the thread and a new mail in a window that stays while you look something up. A phone uses the whole screen.
- **Formatting.** Marks, one heading, lists, quotes, links, colours, sizes, pictures and a signature per address.
- **Help while writing.** Suggested recipients, saved replies, free times from your calendar, and a question when you mention an attachment but add none.
- **Send later and Undo.** Every mail can be taken back for ten seconds or sent at a chosen time.
- **Drafts** are saved as you type and copied to the provider. Drafts in the Home mailbox are shared by the adults.

### With Compass

[Compass](https://github.com/jessevl/compass) is an optional AI service on the household's own network. With it Harbour shows a short gist above long threads, a line on what is in a mail (under Updates and for longer mail, on its row and above the opened mail), quick replies to start from, and a recipe that can be planned as a dinner. See [ai.md](ai.md).

## Connected accounts

- **Microsoft, Google, iCloud and CalDAV servers.** Calendars and contacts are kept both ways, or moved into Harbour once. For Microsoft and Google an admin first adds the household's own app registration ([guides/CONNECT.md](guides/CONNECT.md)).
- **Calendar links.** A work calendar or a club's season is followed from its `.ics` address, read-only.
- **Copy or live only.** A copy works when the provider is down and on phones. Live only stores nothing in Harbour.
- **When both sides change,** the provider's version is kept and the history says so.
- **Disconnect** keeps the copies or deletes them.

## The family home page

`/home` is a page for a shared laptop at home: where each person is, what they do next, tonight's dinner and an open question. It never shows more than the person signed in there may see.

## Phones

iPhone, iPad, Mac, Android with DAVx⁵ and Thunderbird sync the same calendars and address books, both ways. A device password with a QR code sets a phone up, and can be revoked alone. Dinners, birthdays, public holidays and care arrive as read-only calendars. Steps are in [guides/PHONES.md](guides/PHONES.md).

## Notifications

Each device chooses what it is told by push: care questions, new mail and event reminders. Signing out ends the notifications of that device.

## Settings and administration

- **You:** profile, appearance, notifications, keyboard. **Mail:** accounts and list. **Calendar:** calendars, who sees what, week and holidays. **Family:** people and the care plan. **Connections and server:** connected accounts, phones and apps, sign-in and security, storage, Compass, backups.
- **Changing the household's time zone** moves dinners and the care plan to the same clock times in the new zone; events with their own zone keep their moment.
- **Removing a person** removes their own calendars, address book, mail accounts and connections from Harbour. Nothing changes at the provider.
- **Backups** can be made by any admin and nightly. Only the owner can download or remove them, because they hold the key to every stored password.
