<p align="center"><img src="web/public/icon.svg" alt="" width="96"></p>

<h1 align="center">kipitshare</h1>

<p align="center">
  <b>Self-hosted sharing of big files.</b><br>
  Send a 1 to 15&nbsp;GB file to people who have no account: a link, a password, a number of downloads, an end date.<br>
  One Go binary, one SQLite file, about 25&nbsp;MiB of RAM.
</p>

<p align="center">
  <a href="https://kipit-labs.github.io/kipitshare/">Website</a> ·
  <a href="https://kipit-labs.github.io/kipitshare/demo/">Demo</a> ·
  <a href="#quick-start">Install</a> ·
  <a href="#api">API</a> ·
  <a href="docs/design.md">Design</a>
</p>

<picture>
  <source media="(prefers-color-scheme: dark)" srcset="docs/screenshots/shares-dark.png">
  <img alt="The shares: each link with its state, downloads used of its limit, and when it ends" src="docs/screenshots/shares-light.png">
</picture>

<table>
  <tr>
    <td width="33%"><picture>
  <source media="(prefers-color-scheme: dark)" srcset="docs/screenshots/library-dark.png">
  <img alt="The library: folders and files, uploaded from the browser or dropped onto the volume, with their size and shares" src="docs/screenshots/library-light.png">
</picture></td>
    <td width="33%"><picture>
  <source media="(prefers-color-scheme: dark)" srcset="docs/screenshots/new-share-dark.png">
  <img alt="A new share: display name, generated password, number of downloads, end date, and whether the file goes when it ends" src="docs/screenshots/new-share-light.png">
</picture></td>
    <td width="33%"><picture>
  <source media="(prefers-color-scheme: dark)" srcset="docs/screenshots/download-dark.png">
  <img alt="The download page a recipient opens: the file, its size, the downloads left, the end date and the password" src="docs/screenshots/download-light.png">
</picture></td>
  </tr>
  <tr>
    <td align="center"><sub>The library: uploads and files dropped on the volume</sub></td>
    <td align="center"><sub>A share: password, downloads, end date</sub></td>
    <td align="center"><sub>What the recipient sees: no account needed</sub></td>
  </tr>
</table>

When a share ends, its file can go too. The web app is embedded in the binary; memory stays under 40 MiB while it
sends 10 GB. Part of [kipit-labs](https://github.com/kipit-labs).

- **Library**: upload from the browser (resumable: pause, reload, go on) or copy files onto the volume.
- **Shares**: one link per share, with its own password, number of downloads and end date; revoke any time.
- **Download page**: no account, no app; resumes where it stopped; shows the file's SHA-256 and how to check it arrived
  whole; English and French.
- **Homepage**: signed out, `/` presents the app, in English or French, with a link to sign in, and to sign up only when
  registration is open. Signed in, it is the library.
- **Automation**: API tokens for scripts, a status endpoint for whatever scales the app down, an activity log.
- **AI agents** find files and make shares over [MCP](#ai-agents), once you let them in; they never see a password.

## Quick start

```sh
docker run -d --name kipitshare -p 8080:8080 -v kipitshare-data:/data \
  -e KIPITSHARE_APP_URL=http://localhost:8080 ghcr.io/kipit-labs/kipitshare:latest
docker logs kipitshare   # the setup token, for the first account
```

Open http://localhost:8080, create the admin account with the setup token, upload a file and share it. Or with
Compose: `docker compose up -d` with this repo's [docker-compose.yml](docker-compose.yml).

Put it behind your reverse proxy with an `https` `KIPITSHARE_APP_URL`, or let it get its own certificates
([Built-in TLS](#built-in-tls)).

## Configuration

| Variable | Default | What it does |
|---|---|---|
| `KIPITSHARE_ADDR` | `:8080` | The listener: every route, or the download links only in split mode |
| `KIPITSHARE_ADMIN_ADDR` | | Turns on split mode: the admin app, the accounts and the API on this second listener |
| `KIPITSHARE_APP_URL` | `http://localhost:<port>` | Where the admin app is reached (the admin listener's in split mode): passkeys and invite links use it |
| `KIPITSHARE_PUBLIC_URL` | the app URL | Where recipients open links: `<public URL>/d/<id>` |
| `KIPITSHARE_DATA_DIR` | `/data` | The database, `library/`, `.incoming/` and `acme/`. A local disk, never NFS or SMB |
| `KIPITSHARE_LOG_LEVEL` | `info` | `debug`, `info`, `warn` or `error` |
| `KIPITSHARE_SETUP_TOKEN` | made up and logged | The token the first account is created with |
| `KIPITSHARE_REGISTRATION_ENABLED` | `false` | Lets anyone sign up; otherwise accounts join by invite |
| `KIPITSHARE_SECRET_KEY` | | Seals authenticator app keys; without it, only passkeys serve as a second factor (admins need one, unless `KIPITSHARE_ADMIN_MFA=false`) |
| `KIPITSHARE_ADMIN_MFA` | `true` | `false` lets admins without a second factor use the admin pages; one who has a second factor still passes it. Logged at start. Weaker: the password of an admin without one is then all an attacker needs |
| `KIPITSHARE_AUDIT_RETENTION_DAYS` | `365` | How many days the audit log (*Members and invites* › *Audit log*) is kept; older events are deleted for good, once a day, but each account's last sign-in. `0` keeps it for ever |
| `KIPITSHARE_COOKIE_SECURE` | `true` with an https app URL | Secure session cookies and HSTS |
| `KIPITSHARE_REAL_IP_HEADER` | | The header a proxy puts the client's address in (e.g. `CF-Connecting-IP`) |
| `KIPITSHARE_TRUSTED_PROXIES` | | The proxies (CIDRs or addresses, comma-separated) whose header is believed |
| `KIPITSHARE_SCAN_INTERVAL` | `5s` | How often the library is looked at for files copied onto the volume |
| `KIPITSHARE_CHUNK_MAX` | `52428800` | The most a resumable upload sends per request (50 MiB): keep it under your proxy's body limit |
| `KIPITSHARE_TLS_DOMAINS` | | Built-in TLS for these names (comma-separated) on `KIPITSHARE_ADDR` |
| `KIPITSHARE_ACME_EMAIL` | | Let's Encrypt contact, optional |
| `KIPITSHARE_ACME_HTTP_ADDR` | | A plain HTTP listener for HTTP-01 challenges that redirects everything else to https |
| `KIPITSHARE_SMTP_HOST`, `_PORT` (`587`), `_SECURITY` (`starttls`, `tls` or `none`), `_USERNAME`, `_PASSWORD`, `_FROM` | | Mail for invites, password resets, confirming a new email address and the shares' download notices; no host, no mail: a new address is then taken at once |
| `KIPITSHARE_OIDC_ISSUER`, `_CLIENT_ID`, `_CLIENT_SECRET` | | Sign in with an OpenID Connect provider ([kipitid](#signing-in-with-kipitid)) |
| `KIPITSHARE_LOCAL_LOGIN` | `true` | `false`: the provider is the only way in. The sign-in page then goes straight to the provider, except just after signing out or leaving, or when a sign-in there failed. |

A container memory limit of 64 MiB is enough.

## Dropping files onto the volume

Anything under `/data/library` is in the library, folders included. Copy a file as `name.part` and rename it when the
copy is done: `.part` files and dotfiles are never listed, and a file shows up once its size has held still for 10 s.

```sh
rsync --partial film.mp4 server:/srv/kipitshare/library/film.mp4.part && \
  ssh server mv /srv/kipitshare/library/film.mp4.part /srv/kipitshare/library/film.mp4
```

## Downloading without a browser

```sh
curl -c jar --json '{"password":"maple-river-tunnel-quiet"}' https://dl.example.com/d/q9Xc2LmA0vT7hKpR3sWbYe/unlock
curl -b jar -OJ -C - https://dl.example.com/d/q9Xc2LmA0vT7hKpR3sWbYe/file
```

No password: `curl -c jar -X POST …/unlock`. Run the second line again to resume; a share counts one download however
many times it resumes. A share of several files gives them all as one `.tar` from `/file`, resumable the same way
(`tar -xf name.tar`), or one at a time from `/files/0`, `/files/1`…

To check that it arrived whole, compare its SHA-256 with the one of the server (hashed in the background: a big file's
comes a few minutes after it, and is absent until then):

```sh
curl -b jar https://dl.example.com/d/q9Xc2LmA0vT7hKpR3sWbYe/info | jq -r '.sha256 // .files[].sha256'
sha256sum film.mp4       # macOS: shasum -a 256 film.mp4; PowerShell: Get-FileHash film.mp4
```

To share a whole folder, copy it into the library (each file as `.part`, renamed when done, or the folder under a
dotted name, renamed when done), then pick the folder in New share, or `--json '{"folder":"Holidays",…}'` below.

## API

Make a token on the API tokens page. It acts as you on files, uploads, shares and the status, and nothing else:
not the accounts, the activity or other tokens.

```sh
TOKEN=ks_…
# Upload (streamed: any size), then share it for 7 days, 3 downloads, with a password.
id=$(curl -sf -H "Authorization: Bearer $TOKEN" -X POST -T film.mp4 \
  "https://share.internal/api/v1/files?name=film.mp4" | jq -r .id)
curl -sf -H "Authorization: Bearer $TOKEN" --json "{\"fileId\":\"$id\",\"password\":\"maple-river-tunnel-quiet\",\"maxDownloads\":3,\"expiresIn\":604800}" \
  https://share.internal/api/v1/shares | jq -r .url
# Several files: "fileIds":["…","…"], or a folder of the library as it is now: "folder":"Holidays".
```

`GET /api/v1/status` gives `{activeShares, downloading, files, bytes, lockedShares, free, version}`. `activeShares` counts
the shares not ended, the ended ones downloaded from in the last 15 minutes (a resume may follow), and those sending a
file now, however long ago the download began: at 0, nobody needs the app. `downloading` is the requests sending a file
now.
`PATCH /api/v1/shares/{id}` changes a share after the fact (`displayName`, `password`, `maxDownloads`, `expiresIn` or
`expiresAt`, `deleteFileOnEnd`, `notifyOnDownload`; a field left out keeps its value): raising the limit or the end of a share that ended
at either opens its link again. `"notifyOnDownload":true`, here or in a new share, emails its creator at each finished
download; it needs a mail server (`KIPITSHARE_SMTP_*`), and only the creator turns it on. `GET /api/v1/shares/{id}/password` gives a share's password back (`{password}`) to its creator or an admin while the
share is on. `GET /api/v1/files` lists the files, each with its `sha256` once computed. Every route and error code is in [docs/design.md](docs/design.md#http-api); `/api/v1` keeps its fields and codes.

## AI agents

kipitshare is an [MCP](https://modelcontextprotocol.io) server at `<APP_URL>/mcp`: an AI agent can look through the
library and make shares, once you let it in by signing in. No token to copy.

```sh
claude mcp add --transport http kipitshare https://share.example.com/mcp
```

Then run `/mcp` in Claude Code and pick kipitshare: your browser opens, you sign in if you aren't, and choose whether it
may read, make shares, or both. The account page lists the agents connected and disconnects them; one not used for 30
days, or a new password, disconnects them too. The agent must describe itself by a client ID metadata document, as Claude
Code does. In split mode the agent must reach the admin listener.

| Tool | Needs | Does |
|---|---|---|
| `list_files` | read | The library's files, by folder or name. |
| `list_shares` | read | The shares: state, downloads, end. |
| `list_activity` | read | The activity log, without IP addresses. |
| `create_share` | write | Makes a share of files or a folder, 1 download for 7 days unless told otherwise. Answers its link. |
| `update_share` | write | Changes the name, the downloads or the end of one of your shares. |
| `end_share` | write | Ends one of your shares. Its files stay. |

A file's name may be written to trick an agent, so it never gets what opens a file: a share it makes has a password that
only you see, on the Shares page (*Show link and password*), and the links and passwords of your other shares stay there
too. It deletes nothing. What it could still repeat is what it reads: the names, sizes and checksums of your files, and
the names of your shares ([docs/design.md](docs/design.md#ai-agents)).

## Split mode

Set `KIPITSHARE_ADMIN_ADDR` and the app listens twice: `KIPITSHARE_ADDR` serves only the download links (`/d/…`)
and `/healthz`, for the internet; the admin listener serves the rest, the homepage included, for your LAN or VPN. An admin route doesn't
exist on the public listener: every path there that isn't a link gives the same 404.

The [website](https://kipit-labs.github.io/kipitshare/) is the homepage without the ways to sign in, published from
`main` (`web/scripts/pages.mjs`). Its [demo](https://kipit-labs.github.io/kipitshare/demo/) is this same server built for WebAssembly
(`make demo`), running in the visitor's tab with its database and about 100 MB of files in memory (`web/src/demo`): nothing leaves the
browser, a link opens in that browser only, and a reload starts it over. `make e2e-demo` checks it.

## Signing in with kipitid

Every account administers the whole instance: all the files, all the shares. A kipitid person signing in for the
first time gets an account, invite or not, so let kipitid decide who may: give kipitshare's client a group and make
it `restricted`.

```sh
KIPITID_CLIENTS='[{"id": "kipitshare", "profile": "kipit", "secrets": ["…"],
  "redirectURIs": ["https://share.internal/api/auth/oidc/callback"],
  "postLogoutRedirectURIs": ["https://share.internal/"],
  "poke": "http://kipitshare:8080/api/kipitid/poke",
  "groups": ["user"], "restricted": true, "mfa": true}]'
```

Only kipitid's admins and the people in `kipitshare:user` (in kipitid, *People* › a person › *App groups*) get in;
anyone else stops at kipitid's no-access page. `mfa` makes each of them pass kipitid's second factor first. The
redirect URI and the poke reach the admin listener in split mode. Then set `KIPITSHARE_OIDC_ISSUER`,
`_CLIENT_ID` and `_CLIENT_SECRET` here, and `KIPITSHARE_LOCAL_LOGIN=false` to make kipitid the only way in.

Whether an admin needs a second factor is set at both: kipitid's `KIPITID_ADMIN_MFA` says whether its admin without one
is an admin for the apps at all, kipitshare's `KIPITSHARE_ADMIN_MFA` whether its own admin pages take one. The stricter
of the two holds.

People's pictures at kipitid (0.10 or later) show here too. Someone blocked at kipitid or in another app isn't kept
from anything here: every account sees all the files, all the shares and the activity.

kipitshare can wear kipitid's theme (0.12.0 or later): "Use this server's theme" on kipitshare, in Admin › Apps at
kipitid, gives it the colours, corners, font and density set there, within 5 minutes and at the next page load. Off, or
alone, it has its own; the page a share link opens always does.

Once kipitid's sync wrote its database, kipitshare starts connected to kipitid only, until it leaves it.

### Leaving kipitid

One command takes kipitshare off kipitid and keeps everyone's account, the files, the share links with their
passwords and limits, and the API tokens. It asks kipitid nothing, so it works once kipitid is gone.

1. Stop kipitshare and back up its database (`kipitshare.db` in the data folder, and `kipitshare.db-wal` if there is
   one).
2. With the `KIPITSHARE_OIDC_*` settings still there, run it with the email of the person who will be admin. They must
   have signed in to kipitshare before:

   ```sh
   docker compose run --rm kipitshare leave-kipitid ana@example.com
   ```

3. Remove `KIPITSHARE_OIDC_ISSUER`, `KIPITSHARE_OIDC_CLIENT_ID`, `KIPITSHARE_OIDC_CLIENT_SECRET` and
   `KIPITSHARE_LOCAL_LOGIN` from the settings, and start kipitshare. Started with them, it connects to kipitid again: run
   the command again.
4. The admin opens the link the command printed, within 24 hours, and chooses a password. Run again, the command gives a
   new link. The admin pages need a second factor made here: see `KIPITSHARE_SECRET_KEY`.
5. On **People**, those marked *Pending* have no way in yet: *Password link* makes theirs. Someone who had never signed
   in here types their email with it. Everyone in kipitid is listed, those it kept out of kipitshare too: give a link
   only to who should reach every file and share.

Everyone who signed in at kipitid is signed out; kipitid's other admins become members, and its bans are kipitshare's,
for an admin to lift. API tokens keep working, as after any sign-out, but those of someone banned; revoke the ones you no
longer want on the API tokens page. A command refused or interrupted changes nothing.

To come back, set the same issuer again and restart. Whoever has no password or passkey here signs in at kipitid as
before; the others are asked to link their account once. Profiles are kipitid's again. A ban taken over when leaving stays
until an admin lifts it here too.

## Built-in TLS

```sh
KIPITSHARE_TLS_DOMAINS=dl.example.com KIPITSHARE_ACME_EMAIL=you@example.com KIPITSHARE_ADDR=:8443 \
KIPITSHARE_ACME_HTTP_ADDR=:8080 KIPITSHARE_PUBLIC_URL=https://dl.example.com
```

The listener on `KIPITSHARE_ADDR` serves HTTPS with Let's Encrypt certificates (TLS-ALPN-01 on the same port), kept
in `/data/acme`, for those names only. A certificate is fetched on the first handshake that needs one and renewed the
same way, never at start-up. The image runs as non-root: map host ports 443 and 80 to the high ports it listens on.

## Kubernetes

[deploy/kubernetes](deploy/kubernetes) runs it on a node with a public IP: split mode, the download links on host
ports 443 and 80 with built-in TLS, the admin listener on the node's VPN address only, one volume, one replica with
the `Recreate` strategy (one process owns the SQLite file). Edit the domain, the VPN address and the secret, then
`kubectl apply -k deploy/kubernetes`.

To scale it to zero when idle, have your control panel read `/api/v1/status` over the VPN with a token and scale
the deployment to 0 when `activeShares` stays 0, back to 1 before it makes a share. A share's link is only expected
to work while the share is active, and an active share keeps the app up. Start-up takes milliseconds on a library of
a thousand files.

## Development

`make dev-api` and `make dev-web`; `make test`, `make cover`, `make e2e`, `make lint`; `make bench-memory` measures
the memory budgets (Linux, writes 10 GB under `.bench`). See [AGENTS.md](AGENTS.md) for the rules of the code.

## License

MIT
