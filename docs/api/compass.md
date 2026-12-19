# Compass

The connection to Compass, the suite's local AI ([../ai.md](../ai.md)). What the AI makes is read through the mail API ([mail.md](mail.md#ai-output)).

## `GET /api/compass`

Any signed-in person. The app reads `can` to know which features show.

```json
{
  "configured": true,
  "managed": true,
  "ready": true,
  "loading": false,
  "model": "Qwen3.5-4B",
  "device": "cpu",
  "can": { "gist": true, "lines": true, "replies": true, "recipe": true },
  "switches": { "gist": true, "lines": true, "replies": true, "recipe": true }
}
```

- `configured`: an address and a token are set, by Yard or by an admin.
- `managed`: Yard set them (`HARBOUR_COMPASS_URL`, `HARBOUR_COMPASS_TOKEN`); they cannot be changed here.
- `ready`: Compass answered its capabilities; `loading` while it loads its model.
- `can`: per feature, switched on and offered by Compass.
- `switches`: each feature, `true` unless the admins switched it off. Everyone gets them: every adult's Settings › Mail accounts says which features run on their mail.

Admins also get `url` (empty when not set) and `tokenSet`.

## `PATCH /api/compass`

Admins. Any of:

```json
{ "url": "http://compass.local:8040", "token": "…", "switches": { "replies": false } }
```

- `url` must be on the household's own network, else `400`: `http://` or `https://`, no name and password, and a host that is a private, loopback or link-local IP address or a local name (one label such as `compass`, or ending in `.local`, `.lan` or `.home.arpa`). An empty `url` or `token` clears it.
- When Yard manages the connection, a `url` or `token` answers `409` ("Yard sets the address and token."); `switches` still work.
- Calls to an address an admin set go through `netguard`'s local-only dialer: every connection (a redirect's too) must reach a private, loopback or link-local address after DNS has answered, so a local name that resolves or is rebound to a public server is refused. Calls to Yard's address go through `netguard` with only that host allowed on a private address.
- Answers the new status, as `GET`.

## `POST /api/compass/test`

Admins. Asks Compass's health and capabilities with the saved settings, or with `{"url", "token"}` in the body (ignored under Yard). An empty `token` means the saved one only for the saved address: a new `url` without a token is not tested ("Give the token Compass made for Harbour"), so the saved token never goes to an address it was not saved for. The address follows the rule of `PATCH`. Always `200`:

```json
{ "ok": true, "version": "0.1.0", "device": "cpu", "models": { "text": "Qwen3.5-4B" }, "missing": ["recipe"] }
```

`ok: false` comes with `message` (not reachable, the token refused, or an answer that is not Compass). `missing` lists the features (as in `can`) whose Compass task this Compass does not offer.
