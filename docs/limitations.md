# Limitations

## Not supported

**Mail**

- Gmail accounts. Google calendars and contacts work.
- POP3, and Exchange servers without IMAP.
- Sending a change to one occurrence of a repeating event to its guests; they are told only of changes to the whole series.
- Telling guests about changes made in a phone's own calendar app.
- Finding events in mail written in languages other than English and Dutch.

**Calendar and care**

- Public holidays of countries other than the Netherlands, Belgium and Germany.
- Editing unusual repeat rules from other apps, such as several days of the month. They are shown in words and kept.
- Changing the care plan from a phone's calendar app. Its drop-offs and pick-ups can be edited there, but the rules of the app (adults only, one day at a time) are not applied.
- Opening, searching or restoring events of a calendar that is read live from a provider.

**Connected accounts**

- Sending invitations through Microsoft or Google. Guests added in Harbour are invited by mail from Harbour.
- Microsoft calendar events older than a year or further than two years ahead, and contact folders other than the default one.

**People and server**

- More than one household on a server.
- Password reset by e-mail, and changing the e-mail address a person signs in with.
- Tasks and shopping lists. They live in [Drift](https://github.com/jessevl/drift).
- An interface in a language other than English.
- A Compass server outside the household's own network, VPN addresses in 100.64.0.0/10 included, unless Yard connects it.
