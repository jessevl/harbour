# Known issues

Faults a user can run into. What Harbour does not support is in [limitations.md](limitations.md). When you fix one, delete its entry in the same change.

## Calendar

- The question "Send the change?" is lost when the page is reloaded before it is answered; the guests are then not told.
- Undo of deleting one occurrence of a repeating event brings it back as the series has it, without the changes that were made to that occurrence.
- The event panel says "Saved" as soon as a change is kept on the device. If the server refuses the change later, a message says so and the old value returns.
- Undo of importing a calendar file removes the new events but does not restore events that the file replaced.
- A guest's answer to one occurrence of a repeating event is recorded for the whole series.

## Care

- Changing a care rule without "from a date on" also rewrites its past drop-offs and pick-ups.
- While a contact is asked to take a drop-off or pick-up, the calendar shows the person who still holds it, not the contact who was asked.
- When a contact's card is deleted from the Family book, the care plan keeps them without a name until someone else takes over.

## Mail

- A reply written from a thread you sent yourself goes out from the account's main address, not from the alias the thread used.
- A picture that is removed from a draft and brought back with Undo after the draft was saved is missing. Insert it again.
- Undo of Spam or Trash puts a snoozed or sent thread back in the Inbox.
- While a large folder is indexed for the first time, opening a message in that account can wait until the folder is done.
- A folder that cannot be read is named only in Settings › Mail accounts, not in the list of folders.
- The Waiting for reply page does not refresh by itself. Open it again to see a new reminder.

## Connected accounts

- Microsoft: one occurrence deleted in Outlook disappears in Harbour only after the series itself changes.
- Google: an occurrence that was cancelled and is put back in Harbour stays cancelled at Google.
