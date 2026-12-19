# Connecting Microsoft, Google, iCloud and calendar links

Each person can keep their calendar and contacts at Microsoft, Google or iCloud and still see them in Harbour, both ways ([connectors.md](../api/connectors.md)). Harbour only ever calls out: Microsoft signs in with a code typed on any device, Google sends your browser back to your own Harbour address, and iCloud takes an app-specific password. Nothing has to reach into your home server.

Microsoft and Google each need a one-time setup by the household's admin, described first. iCloud and calendar links need none.

Microsoft, Google and iCloud sync and JMAP are tested against simulated providers. If a real account behaves differently, please report it.

## Before you start

- Google needs Harbour's public address, `HARBOUR_PUBLIC_URL`. It is an environment variable on the server (deploy/README.md), not a setting in the app. Google's sign-in returns to it, so it must be an address your browser reaches, at home or over a VPN. It does not need to be reachable from the internet.
- Settings › Connected accounts shows the **return address** to give Google: `https://<your-address>/api/connect/google/return`.

## Microsoft (Outlook.com, Hotmail, Microsoft 365)

### Admin, once: register Harbour in Microsoft Entra

1. Sign in at **entra.microsoft.com** with any Microsoft account (a personal one works: it gets a directory of its own).
2. **Applications › App registrations › New registration.**
   - Name: `Harbour`.
   - Supported account types: **Accounts in any organizational directory and personal Microsoft accounts**.
   - Redirect URI: leave empty.
3. On the new app's **Authentication** page, set **Allow public client flows** to **Yes** and save. This is what allows the device code. Harbour has no client secret for Microsoft.
4. On **API permissions › Add a permission › Microsoft Graph › Delegated permissions**, add `offline_access`, `User.Read`, `Calendars.ReadWrite`, `Contacts.ReadWrite`, `IMAP.AccessAsUser.All` and `SMTP.Send`.
5. Copy the **Application (client) ID** from the Overview page and paste it in Harbour under **Settings › Connected accounts › Household apps › Microsoft**.

For Microsoft 365 work and school accounts:

- the organisation's admin may have to grant consent to Harbour once (**Grant admin consent** on the API permissions page of their own directory, or the consent prompt during sign-in);
- **SMTP AUTH** is off by default in Microsoft 365. Sending through Harbour needs it on for that mailbox (Microsoft 365 admin center › Users › the user › Mail › Manage email apps › **Authenticated SMTP**). Without it Harbour reads mail but cannot send, and says so on the account;
- if the organisation does not allow either, use the work calendar's ICS link instead (below): it needs no consent.

### Each person: connect

1. In onboarding pick **Outlook or Hotmail** (or **Work or school**), or in **Settings › Connected accounts** choose the **Microsoft** row under **Connect**. Once connected, the account is listed under **Your connections** there; its panel (what the family sees, which calendars are kept, Move into Harbour, Disconnect) opens when you press its row there.
2. Harbour shows a code such as `HK4P-7QM2`. On your phone or laptop open **microsoft.com/devicelogin**, type the code and sign in. The code works for 15 minutes.
3. Microsoft asks to allow Harbour to read and write your calendar and contacts and to read and send your mail. Allow it.
4. Harbour notices within a few seconds. Your mail, calendar and contacts start syncing.

To disconnect later, use **Disconnect** in the account's panel (Settings › Connected accounts, the connection's row), then remove Harbour at **account.microsoft.com › Privacy › Apps and services** (Microsoft has no way for Harbour to do that part).

## Google (calendar and contacts)

Harbour connects Google calendars and contacts only, and never asks for mail.

### Admin, once: a Google Cloud project

1. At **console.cloud.google.com**, create a project named `Harbour`.
2. **APIs and services › Library:** enable **Google Calendar API** and **People API**.
3. **Google Auth Platform › Branding** (the OAuth consent screen): app name `Harbour`, your e-mail as support and developer contact. Audience: **External**.
4. **Data access › Add or remove scopes:** add `.../auth/calendar` and `.../auth/contacts`. Nothing else.
5. **Audience › Publish app**, so the status is **In production**. While a project is in Testing, Google ends every sign-in after 7 days and Harbour shows Reconnect each week. You do not need Google's verification for a family's own server; people will see a warning instead (step 3 below).
6. **Clients › Create client:** type **Web application**, name `Harbour`, and under **Authorized redirect URIs** the return address from Settings › Connected accounts. Create it.
7. Paste the **Client ID** and **Client secret** in Harbour under **Settings › Connected accounts › Household apps › Google**. The secret is stored sealed and never shown again.

### Each person: connect

1. Open Harbour on a device that reaches it (at home, or over the VPN).
2. In onboarding pick **Google or iCloud** for the calendar, or in **Settings › Connected accounts** choose the **Google** row under **Connect**, then **Sign in with Google**.
3. Google warns that **Google hasn't verified this app**. That is expected for your own family server: choose **Advanced**, then **Go to Harbour**.
4. Allow calendar and contacts. Google sends your browser back to Harbour, and the account is connected. (Harbour reads the account's address from its primary calendar, so even a sign-in for contacts only asks for the calendar permission.)

Disconnecting in Harbour also revokes Harbour's access at Google.

## iCloud

No admin setup: iCloud speaks CalDAV and CardDAV itself.

1. Your Apple Account must use two-factor authentication.
2. At **account.apple.com**, open **Sign-In and Security › App-Specific Passwords**, choose **+**, and name it `Harbour`. Apple shows a password like `abcd-efgh-ijkl-mnop` once.
3. In onboarding, or in **Settings › Connected accounts** under **Connect**, pick **iCloud** and paste your Apple Account e-mail and that password. Harbour checks it with Apple at once.
4. iCloud Mail uses the same app-specific password, so onboarding sets up mail in the same step when you chose iCloud Mail.

Revoking the app-specific password at Apple disconnects Harbour without changing your Apple password; Harbour then shows "iCloud needs you to sign in again".

## Other providers (Fastmail and others)

In onboarding choose **Something else** and type your address. Harbour looks up your provider; when it also offers calendars and contacts (CalDAV and CardDAV), Harbour offers them next. Most providers want an app password for this, made in their settings. If nothing is found, type the server's address (starting with https://) under "Enter server details"; Harbour then uses it for both calendars and contacts. A server on your home network needs the local network allowance, which only an admin can give when connecting (as for a mail server there; docs/api/connectors.md).

## A calendar link (ICS), such as a work calendar

Use this for a calendar you can only see, such as a work calendar your organisation will not let Harbour sign in to. Harbour keeps it as a private, read-only calendar that only you see in full; the rest of the family sees it at the level you choose.

- **Outlook on the web or Microsoft 365:** **Settings › Calendar › Shared calendars › Publish a calendar**, pick the calendar and **Can view all details** (or **Can view when I'm busy**), **Publish**, then copy the **ICS** link.
- **Google Calendar:** **Settings › the calendar › Integrate calendar › Secret address in iCal format**.
- **Anything else:** any `https://` or `webcal://` link to an `.ics` file.

Paste it in **Settings › Calendars**, under **Add › Work calendar** (or **From a link** for any other calendar), and choose how often to check it (5 minutes to daily, optionally only on work days between 07:00 and 19:00). A check that finds nothing new downloads nothing.

The link is a secret: anyone who has it can read the calendar. Harbour stores it sealed and shows only its host. If it leaks, unpublish and publish again at the provider, and **Replace** the link in Harbour.

Office 365 can take hours to republish a change, so a meeting moved a few minutes ago may not show yet. For anything urgent, the work app is the source of truth.

## What "Keep a copy" and "Move into Harbour" mean

- **Keep a copy** (the default) stores your calendar and contacts in Harbour too, so the family's week and your phone still show them when the provider is slow or down. Changes go both ways.
- **None, live only** keeps nothing on the server: Harbour asks the provider each time. When the provider is down, your calendar is missing from the week until it is back.
- **Move into Harbour** copies everything once and keeps it here from then on. The provider's copy is left exactly as it was, so nothing is lost; you can delete it there yourself later.

## Checking a connection

After connecting a real account, these show that both directions work:

- An event made at the provider appears in Harbour within one check (**Check now** forces it), and one changed in Harbour appears at the provider with its time and zone unchanged.
- In a weekly series, one moved and one cancelled occurrence look the same on both sides.
- A contact edited on one side changes on the other. Contacts that were moved into Harbour stay untouched at the provider.
- Taking away Harbour's access at the provider turns the sync dot coral with "needs you to sign in again", and signing in again repairs the same connection.

Contributors with a throwaway account can run the provider tests: `go test -tags provider -run TestGoogle` with `HARBOUR_TEST_GOOGLE_REFRESH_TOKEN`, `HARBOUR_TEST_GOOGLE_CLIENT_ID` and `HARBOUR_TEST_GOOGLE_CLIENT_SECRET`, and `go test -tags provider -run TestICloud` with `HARBOUR_TEST_ICLOUD_ID` and `HARBOUR_TEST_ICLOUD_APP_PASSWORD`. Microsoft has no automated test against a real account.
