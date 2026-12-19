<p align="center"><img src="frontend/public/icons/app-icon.svg" alt="" width="96" height="96"></p>

<h1 align="center">Harbour</h1>

<p align="center"><b>Mail, calendar and contacts for your household, on your own server.</b></p>

<p align="center">
  <a href="https://github.com/jessevl/harbour/actions/workflows/check.yml"><img src="https://github.com/jessevl/harbour/actions/workflows/check.yml/badge.svg" alt="Checks"></a>
  <a href="https://github.com/jessevl/harbour/releases/latest"><img src="https://img.shields.io/github/v/release/jessevl/harbour?color=C24F3B" alt="Latest release"></a>
  <a href="LICENSE"><img src="https://img.shields.io/badge/license-AGPL--3.0-6F6A64" alt="License: AGPL-3.0"></a>
  <a href="https://github.com/jessevl/yard"><img src="https://img.shields.io/badge/part%20of-Yard%20suite-E8705F" alt="Part of the Yard suite"></a>
</p>

Harbour brings the family's calendars, everyone's mail and the shared contacts together in one place. Mail stays with the providers you already use; Harbour reads and sends through them, and turns what arrives into plans. Phones sync over CalDAV and CardDAV.

<picture><source media="(prefers-color-scheme: dark)" srcset="docs/screenshots/calendar-dark.webp"><img src="docs/screenshots/calendar.webp" alt="A week in the family calendar, with meals and care below the days"></picture>

<a href="https://github.com/jessevl/yard"><picture><source media="(prefers-color-scheme: dark)" srcset="docs/images/yard-dark.webp"><img src="docs/images/yard.webp" alt="Part of the Yard suite. Harbour runs on its own, and is at its best inside Yard: one install, one sign-in for the household, backups, your own domain and updates. Get Yard."></picture></a>

## Highlights

### One calendar for the whole family

Day, week, month, agenda, and lanes with a row per person. Type an event the way you say it, drag to make and move events, and find a time that suits everyone.

<picture><source media="(prefers-color-scheme: dark)" srcset="docs/screenshots/lanes-dark.webp"><img src="docs/screenshots/lanes.webp" alt="The week with a lane per person"></picture>

### Everyone's mail, one inbox

Each person's own accounts over IMAP and SMTP or JMAP, plus a Home mailbox the adults share. Updates are kept apart from people, with rules, snooze, and send later with Undo.

### Mail turns into plans

*Found in this mail* suggests the events in a school letter or a booking, and nothing is added until you say so.

| | |
| --- | --- |
| <picture><source media="(prefers-color-scheme: dark)" srcset="docs/screenshots/found-dark.webp"><img src="docs/screenshots/found.webp" alt="A school letter with three events to add"></picture> | <picture><source media="(prefers-color-scheme: dark)" srcset="docs/screenshots/mail-dark.webp"><img src="docs/screenshots/mail.webp" alt="A thread about a car pool with suggested changes"></picture> |
| **Found in this mail.** Three dates from one letter. | **Changes too.** A new time updates the event you have. |

### Care for the little ones

The week of drop-offs and pick-ups per child, the places and their closed days, and helpers who answer a request from a link.

| | |
| --- | --- |
| <picture><source media="(prefers-color-scheme: dark)" srcset="docs/screenshots/care-dark.webp"><img src="docs/screenshots/care.webp" alt="The care plan: places, helpers and the usual week"></picture> | <picture><source media="(prefers-color-scheme: dark)" srcset="docs/screenshots/phone-dark.webp"><img src="docs/screenshots/phone.webp" alt="The agenda on a phone" width="260"></picture> |
| **Care plan.** Places, helpers and the usual week. | **On the phone.** The day at a glance. |

## Everything else

| | |
| --- | --- |
| **Contacts** | A family book with homes and members, and a private book per person. |
| **Phones** | CalDAV and CardDAV with device passwords and a QR code, for iPhone, Mac, Android (DAVx⁵) and Thunderbird. |
| **Connected calendars** | Microsoft, Google, iCloud, other CalDAV servers and ICS feeds. Each person chooses what the others see. |
| **Meals** | One dinner a day, planned together. |
| **Holidays** | Public and school holidays, per country and region. |
| **Offline and push** | Installs as an app, works offline, and notifies you of new mail, care requests and reminders. |
| **With Compass** | Long threads summed up, quick replies and recipes kept from a mail, all on your own server with [Compass](https://github.com/jessevl/compass). |

## Install

### With Yard (recommended)

In [Yard](https://github.com/jessevl/yard), open Apps › Pre-built apps and install Harbour. Everyone in the household signs in with their Yard account.

### On its own, with Docker Compose

```yaml
services:
  harbour:
    image: ghcr.io/jessevl/harbour:latest
    restart: unless-stopped
    ports: ["8070:8070"]
    environment:
      HARBOUR_PUBLIC_URL: https://home.example.org   # where people reach Harbour
    volumes: ["harbour-data:/app/pb_data"]
volumes:
  harbour-data:
```

The first start prints a one-time setup link in its log (`docker compose logs harbour`). Open it and set up the household. Phones only sync over HTTPS, so put a reverse proxy in front: [deploy/README.md](deploy/README.md) has an example, every setting, recovery and backups.

## Not supported

- **Hosting mail.** Harbour reads and sends through your existing providers, which keep your mail.
- **Gmail accounts for mail.** Google calendars and contacts work.

More in [docs/limitations.md](docs/limitations.md).

## Documentation

- [Product](docs/product.md): what each section does
- [Connect accounts](docs/guides/CONNECT.md): mail and calendars you already have
- [Phones](docs/guides/PHONES.md): sync with iPhone, Android and Thunderbird
- [Deployment](deploy/README.md): settings, the proxy, recovery and backups
- [Architecture](docs/architecture.md): the data model, visibility, mail and sync
- [API](docs/api/README.md): the endpoints

## Contributing

Go and [PocketBase](https://pocketbase.io) on the server, React and TypeScript on [Frameer](https://github.com/jessevl/frameer) in the browser. `make dev` serves a demo household, so you can try every screen without a real account. `make check` runs every check. Read [CONTRIBUTING.md](CONTRIBUTING.md) to get started, or [AGENTS.md](AGENTS.md) if you work with a coding agent.

## License

[AGPL-3.0](LICENSE). Other people's work is listed in [THIRD_PARTY_NOTICES.md](THIRD_PARTY_NOTICES.md). Report security issues privately through GitHub's *Report a vulnerability* ([SECURITY.md](SECURITY.md)).
