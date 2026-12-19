# Setting up phones, Macs and Thunderbird

Calendar and contacts reach your devices over CalDAV and CardDAV ([dav.md](../api/dav.md)). Each device gets its own **device password**, made in Settings › Phones and apps ([devices.md](../api/devices.md)). Your account password never works on a phone, and revoking one device leaves the others alone.

Each section ends with a short list to check that the device is set up well.

## Before you start

- Harbour should know its public address. It is an environment variable on the server, `HARBOUR_PUBLIC_URL` (deploy/README.md), not a setting in the app. Without it the password, QR code and setup profile use the address your browser uses at that moment, so make the password from a browser that opened Harbour at the address the phone will use. Admins see a line in Settings › People when the address is not set or is not the one their browser uses.
- The address must be HTTPS. Phones refuse plain HTTP for CalDAV and CardDAV.
- In Settings › Phones and apps choose **New device password**, give it a name ("Jelle's iPhone") and say under **What is it** which kind of device it is. The page shows the user name, the password **once**, and a QR code. Write nothing down: if you lose it, revoke the device and make a new one.
- The server address on every phone is `https://<your-address>/dav/`. If a phone only takes a host name, give it the host name: Harbour answers `/.well-known/caldav` and `/.well-known/carddav`.
- What phones see: your own calendar (Personal), Family, Dinners, Birthdays, Care and Public holidays, and other people's calendars that they shared with you, shown as read-only and named "Name · Calendar". Contacts: the Family book, and for adults Only mine.

## iPhone and iPad (iOS)

Apple devices take a configuration profile. Using it avoids typing a 32-character password.

1. In Settings › Phones and apps choose **New device password** with **What is it** set to **iPhone or iPad**. Adults who keep contacts of their own leave **Which address books** on **Both: the Family book and Only mine**; this makes two contact accounts (see the note at the end).
2. Scan the QR code with the iPhone camera and open the link in Safari. Safari says "This website is trying to download a configuration profile". Tap **Allow**.
3. Open **Settings**. At the top, tap **Profile Downloaded**, then **Install**, enter the passcode and tap **Install** twice. iOS calls the profile **Unverified** because Harbour does not sign it; that is expected.
4. Open **Settings › Calendar › Accounts** and **Settings › Contacts › Accounts**: an account named Harbour is in each. Leave **Calendars** and **Contacts** switched on.

Without the QR code: Settings › Calendar › Accounts › Add Account › Other › Add CalDAV Account; Server `https://<address>/dav/`, the user name and the device password shown by Harbour. Do the same under Contacts › Add CardDAV Account.

Check on the device:

- [ ] Personal, Family, Dinners, Birthdays, Care and Public holidays appear in the Calendar app, with the colours Harbour shows.
- [ ] Care shows the children's days (for example "Pip · Daycare", "Mila picks up Tim and Pip") and has no "+" or edit button: it cannot be changed from the phone.
- [ ] Family is editable for an adult and read-only for a kid (no "+" for it).
- [ ] A new event on the phone appears in Harbour within a minute (Harbour refreshes when the app is opened; pull to refresh in Calendar).
- [ ] An event made in Harbour, for two of the children, appears on the phone; after editing it on the phone it is still for them in Harbour.
- [ ] The Family book contacts appear in Contacts; a kid cannot add one.
- [ ] Deleting the device in Harbour makes the next sync fail with a password prompt.

## The Care calendar on phones

Care is the household's plan of who looks after the children when, as a calendar of its own: one event for each block (school, pre-school, daycare, a grandparent's day, home with a parent) and one for each drop-off and pick-up, with the place as location. It covers 14 days back and 120 days ahead, and every event is "free" so it never makes anyone busy.

- **Read-only.** Harbour computes Care from the plan. A phone cannot add, change or delete anything in it (the server answers 403); change the plan in Harbour under Settings › Care plan. After a change in Harbour the phone picks it up on its next sync, and Care also moves on by itself each day.
- **Who sees what.** Adults see every child. A child sees their own days.
- **Hiding it on a phone.** On an iPhone or iPad open Calendar › Calendars and untick **Care** (or turn it off in Settings › Calendar › Accounts › Harbour › Calendars if you use the account screen). In DAVx⁵ untick Care in the account's calendar list and sync. On a Mac untick it in the Calendar sidebar. In Thunderbird use the calendar's right-click menu › Hide. Hiding Care only changes that device.
- **In the Harbour web calendar** care is drawn as a line per child and day instead.

## Mac (macOS)

1. In Settings › Phones and apps choose **New device password** with **What is it** set to **Mac**.
2. Open the link from the QR code in Safari on the Mac, or download the profile from Settings › Phones and apps. Open **System Settings › Privacy & Security › Profiles**, double-click **Harbour** and choose **Install**.
3. Without the profile: **System Settings › Internet Accounts › Add Other Account › CalDAV account** (Account Type **Manual**) with the user name, password and `https://<address>/dav/`; repeat with **CardDAV account**.

Check on the device:

- [ ] The Calendar and Contacts apps list the Harbour calendars and the Family book.
- [ ] A change made in Calendar shows in Harbour; a change made in Harbour shows in Calendar after a refresh.
- [ ] A read-only calendar of another person cannot be edited.

## Android (DAVx⁵)

1. Install DAVx⁵ from F-Droid or Play Store.
2. In Settings › Phones and apps choose **New device password** with **What is it** set to **Android (DAVx⁵)**. Scan the QR code with the phone camera: DAVx⁵ opens with the server, user name and password already filled in. Tap **Login**.
3. Without the QR code: in DAVx⁵ tap **+**, choose **Login with URL and user name**, enter `https://<address>/dav/`, the user name and the device password.
4. DAVx⁵ lists the calendars and address books. Tick the ones to sync (Personal, Family and the Family book first), and tap the cloud button to sync now.
5. Set the sync interval under the account settings (15 minutes is fine).

Check on the device:

- [ ] Calendars and address books are listed; read-only ones carry the lock mark.
- [ ] Events and contacts arrive in the phone's Calendar and Contacts apps.
- [ ] A new event made on the phone is in Harbour after a sync.
- [ ] A contact edited on the phone keeps the folder it has in Harbour.

## Thunderbird

Thunderbird 115 or newer reads CalDAV and CardDAV directly. There is no QR code.

1. In Settings › Phones and apps choose **New device password** with **What is it** set to **Thunderbird**, and keep the user name and password the page shows.
2. **Calendar:** in the Calendar tab choose **New Calendar › On the Network**, enter the user name, and the location `https://<address>/dav/`. Thunderbird finds your calendars from there. Enter the device password when asked, and tick the calendars to add.
3. **Contacts:** in the Address Book tab choose **New Address Book › Add CardDAV Address Book**, enter the user name, and `https://<address>/dav/` as the location. Pick the Family book (and Only mine).

Check on the device:

- [ ] The calendars appear with their names and colours.
- [ ] An event created in Thunderbird shows in Harbour; an event changed in Harbour shows after a refresh.
- [ ] The Family book is listed, and its contacts open.

## Two address books on Apple devices

iOS and macOS show only the first address book of a CardDAV account. Harbour therefore puts the Family book first, and gives an adult's Apple device a second account, "(device) · Only mine", with its own password. The profile contains both; if you set the device up by hand, add the second account with the password of the companion device that Settings › Phones and apps lists under it.

## Troubleshooting

- **"Cannot verify server identity" or an HTTPS error:** the certificate does not match the address. Fix it at the proxy; Harbour cannot help.
- **The password is refused:** check that the device is still listed in Settings › Phones and apps and is not revoked, that the user name is your e-mail address, and that you did not paste the password with a space.
- **Too many requests:** 20 wrong passwords a minute for one user name from one address block that user name from that address for the rest of the minute; other people in the house are not blocked, even behind the same router. 100 wrong passwords a minute from one address, whatever the user names, block the whole address for the rest of the minute. Wait a minute, then fix or revoke the device that keeps sending an old password (Settings › Phones and apps shows when each device last signed in). Behind a reverse proxy, the admin sets `HARBOUR_TRUSTED_PROXY_HEADERS` so Harbour sees each device's own address. A device that syncs far too often is slowed down too.
- **A calendar is missing:** it may be hidden from you. The owner chooses who sees a calendar under Settings › Who sees what.
- **An event shows "Busy":** the owner shares only your free and busy time of that calendar with you.
- **Something looks wrong:** ask the admin to set `HARBOUR_DAV_LOG=1`; each request is then logged with its status and the client family.
