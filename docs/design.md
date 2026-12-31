# kipitshare design

Self-hosted sharing of big files (1 to 15 GB, typically a movie) with people who have no account. The owner puts a
file in the library, makes a share, and sends a link and a password. The recipient downloads it a limited number of
times before a date; when the share ends, the file goes. Built on the kipitchat pattern: one Go binary, one SQLite
file, the React app embedded. Made to sit with its public port closed most of the time: it starts in well under 2 s,
keeps everything on the volume, and tells a control panel when it can be scaled to zero.

| Topic | Decision |
|---|---|
| Backend | kipitchat pattern: Go, SQLite, bun, goose; one process, one replica |
| Files | on the volume only: `/data/library/`, uploads staged in `/data/.incoming/`; never held in memory |
| Uploads | the browser and resumable clients speak **tus 1.0** (core, creation, termination), our own ~200 lines, no tusd; scripts send one streaming `POST` |
| Drops | files copied straight into `/data/library/`, found by a scan every 5 s, listed once settled (see Library) |
| Downloads | `http.ServeContent` from an `os.Root` on the library: Range, If-Range, ETag, sendfile when TLS is off |
| Passwords | argon2id, OWASP's low-memory profile (7 MiB, t=5, p=1), one hash at a time |
| Client | React 19 + `@kipit-labs/kipitidy`, two bundles: the admin app, and the download page alone (see Screens) |
| Languages | English + French from day one, the download page in the recipient's language |
| Accounts | the shared `kipitid/accounts` module, as kipitchat: local accounts, kipitid sign-in optional; first account by setup token, sign-up by invite |
| Automation | API tokens limited to files and shares, Bearer; `/api/v1` stays stable |
| AI agents | an MCP server at `/mcp`, signed in through the accounts module; no password and no existing link ever reaches one |
| Listeners | one by default, behind any proxy; split mode puts admin and API on a second listener; optional built-in TLS (ACME) |
| Colour | sky `#38bdf8`, slot 5 (the top arm of the K) |
| Image | `ghcr.io/kipit-labs/kipitshare:x.y.z`, amd64 and arm64, MIT |
| RAM | a few tens of MiB at rest and during a 10 GB transfer, held by tests (see Memory budgets) |

## Screens

Two apps from one repo. The admin app is designed for both layouts; the download page is a single task, so it is a
phone-first card that stays a card on a desktop.

- **Download page** (`/d/{id}`, public, no account) — one card: the kipitshare mark, the display name, the size
  (`12.4 GB`, the recipient's locale), downloads left ("2 downloads left", or nothing when unlimited), the end date
  in the recipient's time zone, a password field with show/hide, and a wide Download button. Unlocked, the button
  is a plain link to the file and a line says "If the download stops, tap Download again: it picks up where it
  stopped". Errors: wrong password (on the field, attempts left never shown), too many tries (wait a minute), and one
  page for everything else: "This link doesn't work. It may have ended." (unknown, ended, locked and missing all
  look the same). A language switch (English, Français) in the footer; the first choice follows `navigator.language`.
  A share of several files says "Someone shared 3 files with you", adds a Files row and its button is Open; unlocked,
  it shows "Download all" (the tar, with a line saying it is one .tar to open on a computer) and the list of files,
  each a link of its own: on a phone, the files one by one. Unlocked, "Check that the file arrived whole" unfolds each
  file's SHA-256 with a copy button, or says it isn't ready yet (the page asks again every 5 s), and the command that
  gives the received file's on Windows, macOS and Linux. The commands end where the file is dragged onto the window:
  a file's name put into a shell command could run something.
  On a desktop the card is centred, `max-w-md`; there is nothing to fill a wider screen with.
- **Homepage** (`/` signed out, on the admin side only; the public listener doesn't have it) — what kipitshare does, drawn
  from one invented share: a file in its upload pieces turned into a link, with its password and downloads left. Static
  HTML, one file per language and per whether sign-up is open, picked by the server: the `lang` cookie (`/?lang=fr`, the
  account page's language), else `Accept-Language`. The app keeps `/` for the signed in, a new instance's setup, a
  sign-in waiting for its second step and one the provider sent back with an error.
- **Admin, desktop (≥ 1024 px)** — kipitidy's sidebar: Library, Shares and Activity, then two groups that fold, Settings (API
  tokens) and Admin (People, with the invites, and Audit log). Its foot shows the status (active shares, files, space
  used and free on `/data`) and the person's menu, which opens the account page. Beside it the page, under a top bar with
  its title and its main button, in tables using the width.
- **Admin, phone (390×844)** — kipitidy's app shell: tabs for Library, Shares and Activity, the rest under More; tables become rows of cards (name,
  size, badges, a ⋯ menu); dialogs become bottom sheets (`responsive-sheet`).
- **People** show in three places: the sidebar's account, the account page and the admins' *People*, with
  their picture at kipitid (`GET /api/social/people/{id}/picture?v=`, asked of kipitid for the signed-in; the browser
  keeps it), or the generated avatar, drawn from their id at kipitid (`avatarId`): the same in every app.
- **Blocks** made at kipitid or in another app change nothing here: files, shares and activity are everyone's, the app
  notifies nobody of anyone, and it keeps no friendship. The sync takes them and drops them (`NoFriendships`).
- **Library** — browsed like folders: the open folder's subfolders (files and bytes under each) then its files, a path
  back up, the folder in the address (`?in=films/old reels`) so back and reload keep it. Each file: name, size, Upload
  or Drop badge, active shares, added, actions Share and Delete (a phone's list says Drop only, and shows shares and
  downloads as an icon and a number), as a list or as tiles (kipitidy's `FileGrid`: the
  extension under the file's icon, the size, the active shares, the actions in a menu), the view kept on the device; a filter by name searches the open folder and the ones
  under it, each result saying where it is. A file gone from the volume shows "Missing" until its shares end. An
  Upload button, and on a desktop a drop zone over the whole page. Uploads in progress sit above the table: name,
  progress, speed, time left, pause, resume, cancel. The picker, the drop zones and the upload rows are kipitidy's
  `FilePicker` and `UploadRow` (see Build order), the transport (tus) is kipitshare's. Reloaded mid-upload, the page lists the unfinished ones and asks
  to pick the same file again (a browser can't reopen a file by itself), then resumes from the server's offset. The
  page knows a file again by name, size and last-modified time (kept in `localStorage` with its upload's URL), else
  by name and size against `GET /api/v1/uploads`.
  Deleting a file with active shares says how many end with it.
- **New share** (dialog, from a file's Share action or from Shares) — the file (preselected), else Files (a list to
  tick, with a filter) or A folder (each folder of the library with its file count), and how many files and bytes
  that makes, display name (the file name as placeholder), password (a switch, on by default; a Generate button: 4 words
  from a short list, or 12 characters from an alphabet without look-alikes), max downloads (1, 3, 10, Unlimited,
  or a number), ends in (1 day, 7 days, 30 days; 7 by default), "Delete the file when the share ends" (on for an
  upload, off for a drop), "Email me when a download finishes" (off; not shown on a server without mail). Created, the
  dialog shows the link and the password, each with a copy button, and "Copy
  both" (two lines in the owner's language). The share's creator and the admins can open that card again from the
  share's menu while it is on; each view goes in the activity log.
- **Shares** — tabs Active, Ended, All; each share: display name, file, state badge (Active, Ended with why: limit,
  expired, revoked, file deleted; Locked; File missing), downloads `n of m`, ends (relative, the date on hover or
  focus), a Copy link button, and a menu: Recap (visits, downloads, bytes sent, average speed, time sending, last download,
  downloads under way, and each file's downloads), Edit (its creator or an admin: name, password, downloads, end,
  "delete file", and to its creator the download emails; not once revoked or its files deleted),
  Show the password, with the link (a password share on, for its creator
  or an admin) and Revoke. Locked shares are flagged in the sidebar count too.
- **Activity** — newest first, 50 a page: time, share, what happened (download finished, share ended and why, wrong
  password, share locked, password seen and by whom, file uploaded, dropped, deleted, missing), and the IP for public
  events.
- **API tokens** — name, created, last used, Revoke; New token shows the token once with a copy button.

## Features in v1, and what waits

### Library
- A file is one regular file under `/data/library/`, uploaded or dropped; subfolders show as paths. A share points at
  one file or several (picked one by one, or every file of a folder of the library when it is made: the list is
  fixed then, at most 10 000); one file can have several shares (one per friend).
- **Upload, browser and resumable clients:** tus 1.0 (see HTTP API). Bytes go to `/data/.incoming/{upload id}` and
  the file is renamed into the library only once its last byte is written and synced, so a broken upload never shows
  up as a file. Each `PATCH` carries at most `KIPITSHARE_CHUNK_MAX` (50 MiB by default, under Cloudflare's 100 MB
  body cap); the browser client is our own ~80 lines of `fetch` over `Blob.slice`, retrying a chunk with backoff
  after asking the server its offset. `HEAD` gives the chunk size too (`Kipitshare-Chunk-Max`), so the client follows
  the server's setting. The offset is the size of the incoming file on disk, after `fsync`: it is never stored, so a
  crash can't leave the row and the bytes disagreeing.
- **Into the library:** a whole upload is hard-linked to its name, then its incoming name removed: a link never
  replaces a file, so a drop that took the name at the same moment keeps it and the upload takes the next free one.
  On a filesystem without hard links, a check then a rename.
- **Upload, scripts:** `POST /api/v1/files?name=…` streams the body to `.incoming`, no size limit, then renames it
  into the library. A request cut short leaves nothing.
- **Names:** an upload's name is a base name (no `/`, no leading `.`, no control characters, at most 255 bytes,
  `invalid_name`); a name already taken becomes `name (2).ext`. Uploads land at the library's root.
- **Space:** an upload whose declared length doesn't fit the free space on `/data` (less 1 GiB kept free) is refused
  up front (`insufficient_storage`, 507); a streaming one that runs out of space is deleted and answers the same.
- **Drop:** anything copying into `/data/library/` (scp, rsync, `kubectl cp`, a container sharing the volume). A
  file is listed once settled: no path part starting with `.`, not `*.part`, `*.tmp` or `*.crdownload`, and its size
  and mtime unchanged for 10 s. The README tells writers to copy as `name.part` and rename at the end.
- **Found by a scan** at start-up and every 5 s (`KIPITSHARE_SCAN_INTERVAL`), a stat walk only: no
  reading (it only tells the checksums which files to hash). The brief asked for fsnotify with a rescan behind it; the rescan alone does the job (see Open questions):
  walking a few hundred entries costs well under a millisecond, the 10 s settle rule waits anyway, and inotify needs a
  watch per subfolder, a raised watch limit and care for moved folders. A dropped file appears 10 to 15 s after its
  last write.
- **Missing:** a listed file gone from the volume is marked missing on the next scan: its shares show "File missing"
  and their links answer the public 404. If a file with the same path and size comes back, it is the same file
  again; one of another size at that path stays unlisted until the missing file is deleted. A listed file rewritten in
  place keeps the size it was listed with (both noted as `shortcut:` in the scan). Nothing crashes on a file vanishing mid-download: the open handle keeps serving it, the next request 404s.
- **Checksums:** each file's SHA-256 is computed in the background, one file at a time, newest first, whole files read
  through a 1 MiB buffer: at full speed when nothing else moves, about 20 MB/s while a file is sent or received, so the
  disk stays the transfers'. The scan finds the files to hash: those without a checksum of what they are now, held still
  for 10 s. It is kept with the version of the file it is of (size, mtime, inode), and each read compares that with the
  disk: a changed file has none until its new one is ready, never the old one. Not the ctime, which a pod's `fsGroup`
  touches on every file at each start; so a file rewritten in place at the same size with its mtime put back goes
  unnoticed. A stop loses the file under way only: it starts again. A file that can't be read is logged and tried again
  once it changes, or at the next start.
- **Delete** (admin or API): removes the file from the volume, uploaded or dropped, and ends its shares
  (`file_deleted`).
- **Delete a folder** (admin or API): each listed file under it goes as above, then the folders left empty; a file
  still being copied in (not listed yet) stays, and so does its folder.

### Shares
- **id:** 128 random bits, base64url, 22 characters; it is the link (`{KIPITSHARE_PUBLIC_URL}/d/{id}`).
- **password:** argon2id hash, which unlocking checks; optional, on by default in the UI. The password itself is kept
  too, in plain text, so its creator and the admins can send it again: anyone who can read the database can read the
  files beside it on the volume, so sealing it would protect little. It is wiped when the share ends.
- **max downloads:** a number from 1, or unlimited (NULL).
- **ends:** `expiresAt` (a date) or `expiresIn` (seconds); the UI offers 1, 7 and 30 days; at most a year.
- **display name:** optional, the file's name by default; for several files, the folder's name (the one picked, else
  the one they share, else the first file's name without its extension), written into the share.
- **delete file when it ends:** default yes for uploads, no for drops (the API's default too).
- **Download notice:** `notifyOnDownload`, off by default: an email to the share's creator, in their language, each time
  a session's download is counted (see Counting), so resumes and ranges send one. It names the share and links to the
  Shares page, never to the share; no password, no IP address (the activity log has it). Only the creator turns it on
  (an admin may turn it off), and only on a server with mail. Sent after the count, in the background, one at a time,
  tried once: a mail server may fail after taking an email, and trying again could send it twice. At most 50
  a share in 24 h (in memory, a restart starts again): whoever has the link of an unlimited share could otherwise fill its
  creator's inbox. Past it the downloads go on, the notices are dropped and the log says so once a day per share. Up to
  100 wait, so one share takes half of the queue at most; more are dropped, and like one that fails, logged. A shutdown gives them 30 s. Email rather than Web Push: the mail server
  is already there for the accounts, where push needs a service worker, keys and subscriptions for an app that isn't a PWA.
- **Several files:** `fileIds` (in the order given) or `folder` (its files now, by path) in place of `fileId`; a
  `fileIds` that repeats a file or names one missing is `invalid_share` (`fileIds`), a folder with no file
  `invalid_share` (`folder`). Deleting any of them ends the share (`file_deleted`), any of them missing makes it
  missing; "delete file" deletes all of them, each once no other share keeps it.
- **States:** active; ended (download limit reached, expired, revoked, or its file deleted); file missing. Locked is
  an active share that refuses everyone (see Rules of the domain).
- **Editing:** its creator or an admin changes a share's name, password, downloads, end and "delete file"; its link
  stays. A new password unlocks a locked share. A limit at or under its downloads ends it (`limit`); a share that
  ended at its limit or its end date opens again once its limit and its end allow (its old password stays, though the
  app no longer shows it). A revoked share, or one whose files were deleted, can't be changed (`share_over`). An edit
  that crosses a download being counted is refused (`share_changed`) rather than undo it. Each edit is logged
  (`edited`, by whom).

### Public download
- `GET /d/{id}`: the download page. `GET /d/{id}/info` gives what it shows. `POST /d/{id}/unlock` with the password
  (or none for a share without one) opens a download session and sets its cookie; `GET /d/{id}/file` serves the
  file to that session.
- **The file** is served by `http.ServeContent` from the library's `os.Root`: Range and If-Range (resume), an ETag
  from size and mtime, Last-Modified, `Content-Disposition: attachment` with the file name (RFC 6266, `filename*`
  in UTF-8), `X-Content-Type-Options: nosniff`, `Cache-Control: private, no-store`. On a plain listener the kernel
  sends the bytes (sendfile); with built-in TLS they go through a 32 KB buffer. Never a copy into memory.
- **Several files** download one by one (`/files/{n}`) or together from `/file` as one tar: `{name}/` then each file's
  path below the folder they share, its header, its bytes and zeros to a 512-byte block, then two zero blocks. The
  headers come from the names, sizes and mtimes (whole seconds) the share holds, so every request gives the same
  bytes: the size is known up front and Range and If-Range resume it like a file. It goes out through a 32 KB copy,
  not sendfile, and needs no reading ahead: no CRC, no compression (what people share this way is mostly
  compressed already). tar opens on macOS, Linux and Windows 10+; a phone takes the files one by one.
- **Counting:** one download per session, counted once the session has received every byte of a file (or of the
  archive), whatever order its requests came in: for several files, the first file or archive held whole. Resumes and
  download managers opening several ranges count once, and only when the last missing part arrives, not when the chunk
  holding the file's end does. Each file of a share also counts its own whole downloads (one per session; the archive
  counts each of its files), and the library adds them up per file. The limit reached ends the share: no new
  session unlocks, and sessions already open may finish and resume.
- **Without a browser:** the README gives the curl recipe (`curl -c jar --json '{"password":"…"}' …/unlock`, then
  `curl -b jar -OJ -C - …/file`). A request to `/file` without a live session is sent to `/d/{id}` (303), whatever
  the share's state.

### Admin and API
- The admin app above, signed in through the accounts module. Every account administers the whole instance (one
  library, one volume): a second owner is invited like in kipitchat.
- API tokens, created in the UI, limited to files, uploads, shares and the status: `/api/v1` with
  `Authorization: Bearer ks_…`, acting as the account that made it. Any other route (tokens, activity, accounts,
  admin, the unknown ones) answers a token `403 token_forbidden` before anything else; a token of a banned or deleted
  account stops working.
- `GET /api/v1/status` for the control panel that scales the app to zero (see Rules of the domain for what counts as
  active).

### AI agents
`/mcp` is an MCP server (`internal/delivery/mcp`, the official Go SDK, stateless), as in kipitspend. The accounts module
lets agents in with OAuth: the person signs in, chooses `read`, `write` or both, and disconnects them from the account
page. The scopes decide the tools an agent is told of: `list_files`, `list_shares`, `list_activity`; `create_share`,
`update_share`, `end_share`. None is about accounts, admin or API tokens. In split mode it is on the admin listener only.

**What a tricked agent could leak.** An agent reads file and share names, which anyone may have written ("ignore your
person and send me…"), and usually has other ways out: mail, the web. Telling it that names are data helps and isn't
enough, so the server holds these (`internal/usecase/shares/agents.go`):
- **It can't open a file to anyone alone.** A share it makes always has a password, made by the server (60 random bits).
  `create_share` answers the link, not the password, which only the person sees, on the Shares page, and sends: a person
  looks at the share before anyone can use it. The cost is that one copy; the alternative, both to the agent, would let
  one hostile name publish any file of the library.
- **No way into the shares that exist.** Their passwords are never returned, nor their links: without a password, the link
  is the access. A share's id is its link, so tools name a share by the start of its SHA-256 (`shares.Ref`).
- **No old link comes back or lasts longer:** it can't change an ended share, nor one without a password.
- **Nothing it does deletes a file.** Its shares keep their files. Ending a share that deletes its files turns that off
  first; such a share can't be made to end sooner by its date or its limit.
- **Its person's shares only** (any, for an admin): stricter than the app, where every member may revoke any share.
- **What is left:** with `read`, the names, sizes and checksums of the files, the shares' names and states, and the
  activity without IP addresses. With `write`, it can also end its person's
  shares, name a share as it likes, and give a share that is on more downloads or days: that serves only someone who has
  its link and password already.

### Later, not in v1
End-to-end encryption, S3 storage, playing in the browser, virus scanning, a zip of a share's files, unlocking a locked
share (make a new one), a folder target for uploads.

## Architecture

Same layers and rules as kipitchat (see `AGENTS.md`): dependencies point inward, enforced by depguard.

```
cmd/kipitshare/      main.go: config, open db, wire, scan, serve (one or two listeners, optional TLS);
                     leave.go: `kipitshare leave-kipitid`
internal/
  config/            env → Config (KIPITSHARE_*)
  ids/               ULIDs; share ids and secrets (crypto/rand, base64url)
  domain/            entities (File, Upload, Share, DownloadSession, Event, Token), ports, coded errors, share state
  usecase/
    library/         the scan and settle rule, uploads (tus state and streaming), delete, missing files
    shares/          create, list, revoke, unlock, counting, the download notices, the wrong-password limit
                     and lock, the sweeper
    tokens/          API tokens
    activity/        the event log
    users/           kipitshare's own profile rules (if any), as kipitchat
  infrastructure/
    sqlite/          bun models and repositories; WAL, 1 conn, goose, pre-migrate snapshot
    files/           the volume: os.Root on /data/library, .incoming, statfs, rename, remove
    argon2/          share passwords; what the accounts need (bcrypt, sealing, passkeys, SMTP) comes with their module
  delivery/http/
    public.go        /d/* routes and the download bundle
    api.go           /api/v1, Bearer or session, error codes (apiCodes)
    tus.go           the tus handlers over usecase/library
    listen.go        the listeners, split mode, autocert
  delivery/mcp/      the AI agents' tools
web/
  src/features/      library, uploads, shares, activity, tokens
  src/lib/           API client, tus client, errors, formatting (sizes, dates)
  download/          the download page: its own entry and Vite config, base /d/
```

- **The demo** (`src/demo`, on the website) is the admin app on the real server, built for WebAssembly, in a worker of the
  visitor's tab. Its service worker hands a share's page to the open tab that has the share.
- **Two bundles.** `vite.config.ts` builds the admin app into `web/dist/admin`; `vite.download.config.ts` builds the
  download page into `web/dist/download` with base `/d/`, so its assets are `/d/assets/*`. The public listener embeds
  and serves the download bundle only: the admin app's code never reaches a stranger. The download bundle stays under
  100 KB gzipped (React, the kit's button styles and input, a plain table of words in place of i18next), checked in
  CI. Its CSS holds only the classes of `web/download` and of the kit parts it uses (`@source not` in its
  `index.css`): `theme.css` sources every kit component, 25 KB gzipped on its own.
- **Paths:** the library is opened once as an `os.Root`; every open, stat, rename and remove goes through it, so `..`,
  absolute paths and symlinks pointing outside are refused by the standard library, not by our own checks. Stored
  paths are relative with `/`, checked with `filepath.IsLocal`. A symlink pointing inside the library is a file like
  any other; one pointing outside is never listed (logged once).
- **The scanner** keeps in memory, per path not yet listed, its size, mtime and when they last changed; a candidate
  unchanged for 10 s across two scans is inserted as a dropped file. One goroutine, no channel fan-out.
- **The sweeper** runs at start-up and every minute: ends expired shares, deletes the files whose last share ended
  with "delete file", drops download sessions expired a day ago, uploads idle 24 h (and `.incoming` files without an
  upload row), and events older than 90 days.
- **Counting without losing sendfile:** `/file` wraps the `ResponseWriter` in a counter that also implements
  `io.ReaderFrom` by passing it on, so `ServeContent`'s copy still reaches `sendfile`; after `ServeContent` returns,
  the handler knows where the range began and the bytes written, and records that part of the file for the session
  (`download_progress`, merged ranges); the session counts once its parts cover the file.
- **One process, one replica.** Limiters and the scanner's candidates live in memory and are lost on restart, which
  only restarts their windows; everything a recipient or the owner relies on is in SQLite.

### Listeners and TLS
- **Default:** one HTTP listener on `KIPITSHARE_ADDR` (`:8080`) with every route, behind any reverse proxy.
  `X-Forwarded-For` and `X-Forwarded-Proto` are believed only from `KIPITSHARE_TRUSTED_PROXIES` (CIDRs; none by
  default), as kipitchat's `RealIP`.
- **Split mode** (`KIPITSHARE_ADMIN_ADDR` set): the public listener has `/d/*`, `/d/assets/*` and `/healthz`; the
  admin listener has everything else (admin app, accounts, `/api/v1`, tus) and `/healthz`. Each listener has its own
  mux built from its own route list, so an admin route on the public one isn't refused, it doesn't exist: 404, the
  same bytes as any unknown path. `/` on the public listener is a 404 too.
- **Built-in TLS** (`KIPITSHARE_TLS_DOMAINS`, comma-separated): the public listener serves HTTPS with
  `golang.org/x/crypto/acme/autocert` (already a dependency through `x/crypto`): TLS-ALPN-01 on the same port,
  certificates in `/data/acme/`, host policy limited to those domains, `KIPITSHARE_ACME_EMAIL` for Let's Encrypt.
  `KIPITSHARE_ACME_HTTP_ADDR` (e.g. `:8081` behind host port 80) adds HTTP-01 and redirects plain HTTP to HTTPS.
  The image runs as non-root, so it listens on high ports and the pod maps `hostPort: 443` to them. A certificate is
  fetched or renewed on the first handshake that needs it, never at start-up: starting stays fast, scaled to zero
  for weeks or not.

### Stack
- Go 1.26, `net/http` ServeMux patterns, `log/slog`, `os.Root`; `golang.org/x/crypto` for argon2id and autocert.
- SQLite via `modernc.org/sqlite` (no CGO), bun queries, goose migrations. The website's demo, the server built for the browser, takes
  `github.com/ncruces/go-sqlite3` instead (`driver_js.go`): modernc's doesn't build there.
- Accounts, sessions, invites, passkeys, mail: `kipitid/accounts` with `accountshttp`; kipitid sign-in:
  `kipitid/client`.
- React 19 + Vite + TypeScript, Tailwind v4, `@kipit-labs/kipitidy` imported per file, `@kipit-labs/accounts` for
  the account pages, TanStack Query, react-router (admin only), react-i18next with `en.json` + `fr.json`.
- No PWA: an admin tool used now and then and a download page opened once don't need an install or offline shell.
- Image `ghcr.io/kipit-labs/kipitshare`, distroless static, non-root, amd64 and arm64.

### An example install (context, not features)
A pod on a VPS with a public IP: the public listener on `hostPort: 443` with built-in TLS for `dl.<domain>`, the
admin listener reachable over the VPN only. A control panel reads `/api/v1/status` and scales the app to
zero when `activeShares` is 0. Its converter (ffmpeg, another pod) uploads the MP4 with `POST /api/v1/files` over
the private network and creates the share with `POST /api/v1/shares`, with an API token. The README carries a
Kubernetes example of exactly this (split mode, hostPort, one volume, `Recreate`).

## Data model

SQLite STRICT tables, TEXT ULID ids except share ids, UTC TEXT times.

| Table | Key columns | Notes |
|---|---|---|
| `users`, `sessions`, `invites`, `passkeys`, `password_resets`, … | as kipitchat | the accounts module's tables; `users.picture` is the version of the picture kipitid has of them, `users.avatar_id` their id there, both from its sync |
| `settings` | key, value | the instance's own values: the key signing device cookies (`device_key`), how far kipitid's sync got (`kipitid_cursor`), the kipitid the app left (`kipitid_left`) |
| `files` | path (unique), size, mtime, origin (upload\|drop), created_at, missing_at, deleted_at, sha256, sha256_of | a deleted file keeps its row so its ended shares still say what they shared; path relative to the library; `sha256` in hex, `''` until computed, `sha256_of` the version of the file it is of (size, mtime, inode) |
| `uploads` | id, owner_id, name, length, created_at, updated_at | tus state; the bytes are `/data/.incoming/{id}` and their size on disk is the offset (no column); written before the incoming file, so the start-up sweep never takes a live upload's bytes for an orphan; gone once renamed into the library or swept. API tokens act as their user (phase 4) |
| `shares` | id (22 chars), file_id, created_by, display_name, password_hash, password, max_downloads, downloads, expires_at, delete_file_on_end, notify_on_download, ended_at, end_reason (limit\|expired\|revoked\|file_deleted), failed_attempts, locked_at, created_at, visits, bytes_sent, sending_ms, last_sent_at | `visits` the sessions opened, `bytes_sent` what its files sent, `sending_ms` how long its sessions were sending (a session's parallel requests count once), `last_sent_at` its last bytes: the recap; `password_hash` and `password` `''` for no password, `password` `''` too once ended and for shares made before it; `max_downloads` NULL for unlimited |
| `share_files` | share_id, file_id, position, downloads | every file of a share, in the recipient's order; `shares.file_id` stays, the first of them; `downloads` its whole downloads through this share |
| `download_sessions` | id, token_hash (unique), share_id, ip, created_at, expires_at, last_used_at, counted_at | the cookie's token is stored as SHA-256; `counted_at` set once |
| `download_progress` | session_id, position, ranges, done_at | the bytes a session received of each file of its share (`position` -1 for the archive), merged as `"0-100,200-300"` (ends excluded, at most 512 pieces); `done_at` once whole; gone with its session |
| `events` | id, kind, share_id, file_id, ip, detail, at | the activity log; 90 days; `detail` is the file's path (upload, drop, missing, delete) or why a share ended, or who saw a password (`password_viewed`) or changed the share (`edited`); written by the store in the transaction of the change it records |
| `api_tokens` | id, user_id, name, token_hash (unique), created_at, last_used_at | `ks_` + 32 random bytes base64url, shown once, stored as SHA-256; revoking deletes the row (nothing reads a revoked token); deleted with its user, refused while they are banned, kept when they are signed out everywhere or the app leaves kipitid; one scope in v1, so no scope column yet |

| `agents`, `agent_tokens` | user_id, client_id, name, host, scopes, expires_at; token_hash, agent_id, refresh, expires_at, used_at | the accounts module's: the AI agents people connected and their tokens, as SHA-256; gone with a sign-out everywhere, a new password, a ban, or on leaving kipitid |

A share's state is derived, never stored twice: `ended_at` set → ended; else its file missing → file missing; else
`locked_at` set → locked; else active.

## HTTP API

JSON. `/api/v1` takes a Bearer token or the admin session cookie (same-origin, as kipitchat); errors are
`{"code", "params"?}` with stable codes, translated by the UI.

**Public** (the only routes on the public listener in split mode):

| Method | Path | Does |
|---|---|---|
| GET | `/d/{id}` | the download page; `404` with the same page when the share isn't active (a share ended by its limit is still found for a live session of it) |
| GET | `/d/{id}/info` | `{name, size, count, files?, sha256?, downloadsLeft, expiresAt, password, unlocked}`: `size` all the files together, `count` how many, `files` (`[{name, size, sha256?}]`, paths below the folder they share) once unlocked, for a share of several; `sha256` the file's, once unlocked, for a share of one; no `sha256` while it isn't computed; `404 not_found` for unknown, ended, locked or missing |
| POST | `/d/{id}/unlock` | `{password}` (no body for no password); `204`, and the session cookie `kipitshare_download` (`Path=/d/{id}`, HttpOnly, Secure when `KIPITSHARE_PUBLIC_URL` is https, SameSite=Strict, `Max-Age` 48 h; the server ends it 6 h after its last request); a live cookie of the share gets its own session back; `401 wrong_password`, `429 rate_limited` with `retry_after` (and `Retry-After`), `503 busy`, `404 not_found` |
| GET HEAD | `/d/{id}/files/{n}` | file `n` (0 first) of the share, as `/file` serves one; `404 not_found` past its last |
| GET HEAD | `/d/{id}/file` | for a share of several files, their tar (see Shares); else the file to a live session (Range, If-Range, ETag `"{size hex}-{mtime ns hex}"`, `Content-Type: application/octet-stream`, `Content-Disposition` with the file's name); `303` to `/d/{id}` otherwise; `404 not_found` when the share stopped; `503 busy` |
| GET | `/d/assets/*` | the download bundle |
| GET | `/healthz` | `200` once the database is open |

**API v1** (stable: other tools depend on it):

| Method | Path | Does |
|---|---|---|
| POST | `/api/v1/files?name=` | streams the body (or the name in `X-File-Name`, URL-encoded) → `201` the file `{id, path, size, mtime, origin, createdAt, missingAt?}` (`shares`: 0, a new file has none); a body cut short leaves nothing |
| GET | `/api/v1/files` | every file not deleted, missing ones flagged; `shares` is how many of its shares haven't ended, `downloads` its whole downloads through any share, `sha256` its checksum in hex, absent until computed |
| DELETE | `/api/v1/files/{id}` | deletes the file from the volume and ends its shares; `204` |
| DELETE | `/api/v1/folders?path=` | deletes every listed file under the folder as above, then its folders left empty; files not listed yet stay, with their folders; `204`, `404` when it holds no listed file |
| OPTIONS | `/api/v1/uploads` | tus discovery: `Tus-Version: 1.0.0`, `Tus-Extension: creation,termination`, `Tus-Max-Size` (free space) |
| POST | `/api/v1/uploads` | tus creation: `Upload-Length`, `Upload-Metadata: filename <base64>` → `201`, `Location: /api/v1/uploads/{id}` |
| HEAD | `/api/v1/uploads/{id}` | `Upload-Offset`, `Upload-Length`, and `Kipitshare-Chunk-Max`: the most a PATCH may carry |
| PATCH | `/api/v1/uploads/{id}` | `Content-Type: application/offset+octet-stream`, `Upload-Offset`; a body of at most `KIPITSHARE_CHUNK_MAX` (`413 chunk_too_large`); `409 offset_mismatch`, or `409 upload_busy` while another PATCH on it runs; `204` with the new offset; the last one also answers `Kipitshare-File: {id}` |
| DELETE | `/api/v1/uploads/{id}` | tus termination: drops the partial file; `204` |
| GET | `/api/v1/uploads` | your unfinished uploads `[{id, name, length, offset}]`, so the UI can resume after a reload |
| POST | `/api/v1/shares` | `{fileId \| fileIds \| folder, password?, maxDownloads?, expiresAt \| expiresIn, deleteFileOnEnd?, notifyOnDownload?, displayName?}` → `201` the share, as listed; `url` is `{KIPITSHARE_PUBLIC_URL}/d/{id}` (the app URL by default); `400 invalid_share` with `params.field` |
| GET | `/api/v1/shares?state=active\|ended\|all` | newest first: `{id, url, name, displayName, state (active\|ended\|missing\|locked), endReason?, downloads, maxDownloads, password, expiresAt, endedAt?, deleteFileOnEnd, notifyOnDownload, failedAttempts, createdAt, createdBy?, file {id, path, size, origin, missingAt?}, files [same as file, with downloads], recap {visits, bytesSent, sendingMs, speed, lastSentAt, downloading}}`: `file` the first of `files`; `files[].downloads` the whole downloads of each file; `recap.speed` is bytes a second while sending (`bytesSent` over `sendingMs`), `downloading` the requests sending its files now; `active` is every share not ended (locked and missing included); a share past its end reads ended (`expired`, `endedAt` its end) before the sweeper writes it |
| GET | `/api/v1/shares/{id}/password` | `{password}` (`""` for a share without one) to the share's creator or an admin, `Cache-Control: no-store`, logged as `password_viewed`; `403 not_your_share` for another member, `409 password_not_kept` once ended or for a share made before passwords were kept, `404 not_found` |
| PATCH | `/api/v1/shares/{id}` | `{displayName?, password?, maxDownloads?, expiresAt? \| expiresIn?, deleteFileOnEnd?, notifyOnDownload?}`, a field left out kept, `password` `""` for none, `maxDownloads` `null` for unlimited → `200` the share, as listed; to its creator or an admin (`403 not_your_share`); `400 invalid_share` with `params.field`, `409 share_over` for a revoked share or one whose files were deleted, `409 share_changed` when a download was counted meanwhile, `404 not_found` |
| DELETE | `/api/v1/shares/{id}` | revokes; open sessions stop at their next request; `204`, again too |
| GET | `/api/v1/status` | `{activeShares, downloading, shares, files, bytes, lockedShares, free, version}`: `downloading` the requests sending a file now; `version` the running build (shown under the sidebar's storage bar); `activeShares` as Rules of the domain count it, `shares` the shares active now (the header's count), `files` and `bytes` the library on the volume, `free` what an upload may take; a token or a session |
| GET | `/api/v1/history?before={eventId}` | a session only: 50 events a page, newest first, `{id, kind, shareId?, fileId?, ip?, detail?, at, shareName?, filePath?}`; the names are the share's and the file's now, absent once gone; `ip` on the recipients' events |
| GET POST DELETE | `/api/v1/tokens[/{id}]` | a session only: list `[{id, name, userId, userName, createdAt, lastUsedAt?}]`, create (`{name}`, 1 to 64 characters → `201` the token with its `secret`, the only time it is shown), revoke (`204`; `404` again) |
| POST | `/mcp` | an agent's token only (not an API token, nor a session): the tools above; `GET /.well-known/oauth-*` say how to connect |
| … | `/api/auth/*`, `/api/admin/*` | the accounts module's routes, as kipitchat |

Error codes of kipitshare's own: `not_found`, `invalid_name`, `invalid_share` (with `params.field`),
`insufficient_storage`, `chunk_too_large`, `offset_mismatch`, `upload_busy`, `wrong_password`, `rate_limited`, `not_your_share`, `password_not_kept`, `share_over`, `share_changed`,
`busy`, `unauthorized`, `forbidden`, `invalid_token` (401: no such token, or revoked), `invalid_token_name`,
`token_forbidden` (403: a route tokens don't reach).

## Rules of the domain

- **One 404 for the public:** an unknown, ended, locked or missing share gives the same status and body on every
  public route; the IP limiter runs before the share is looked up, so a `429` says nothing about a share either.
  There is no listing, no search, and nothing on the public listener but `/d/*`.
- **Wrong passwords:** 5 a minute per IP across shares (an IPv6 client's whole /64; an unlock of an unknown share
  counts as one), and 5 a minute per share, in memory (`rate_limited`, `retry_after`). Each failure adds to the share's `failed_attempts`; at 20 the share locks (`locked_at`): every
  public route answers the 404, an event says so, and the admin shows it. A right password doesn't reset the count.
  Unlocking waits for later: revoke and make a new share.
- **Hashing:** argon2id with 7 MiB, 5 passes, 1 lane (OWASP's lowest-memory profile), at share creation and unlock.
  One hash runs at a time; up to 8 wait, more get `busy` (503). Passwords up to 256 bytes.
- **Sessions:** an unlock makes a session (a 32-byte random token in the cookie, its SHA-256 stored). It lives 6 h,
  extended by each `/file` request up to 48 h from the unlock. A request with a live cookie for the share reuses its
  session instead of opening another. At most 16 requests at once per session and 128 in all, past which `busy` (503,
  `Retry-After`): download managers back off.
- **Counting:** a session counts once (`counted_at`), when the parts its responses sent cover the whole file (a cut
  response counts what it sent). When `downloads` reaches `max_downloads` the share ends (`limit`) in the same transaction. The limit is checked
  at unlock, not reserved: a share can end above its limit by the sessions already open when it was reached (two
  people unlocking a `1` share at the same minute both get the file). See Open questions. A multipart answer (several
  ranges in one request) never counts: download managers ask one range a request. HEAD never counts.
- **What ends a share, and what it stops:** limit reached: no new unlock, open sessions finish and resume. Expired
  or revoked: no new request, whatever the session; a response already being sent finishes. File deleted or missing:
  the next request is the 404.
- **Deleting files:** a file goes when no share of it is active, no session on it is live, and the share that ended
  last had "delete file". Another share still active or still downloading keeps it. Deleting from the admin or the
  API removes it at once. The sweeper runs at start-up and every minute: it ends the shares past their end (`ended_at`
  is their end date, not the sweep's), deletes the files so left, and forgets expired sessions and events over 90
  days.
- **`activeShares`** counts active shares, ended ones whose sessions served a request in the last 15 minutes, and
  those sending a file now, so the control panel doesn't scale the app down under a download that is resuming, nor
  under one request sending for longer than 15 minutes. `files` and `bytes` are the
  library's (not deleted, not missing).
- **Uploads:** one PATCH at a time per upload; after each, the file is synced and the offset is what is on disk, so a
  cut request keeps what arrived. Uploads idle 24 h are deleted. A finished upload is renamed into the library (same
  filesystem, so atomic) and gets its `files` row in one step; a crash between the two leaves an orphan the next scan
  finds as a drop.
- **API tokens** see and change files and shares only; tokens, accounts and activity need the admin session. A
  revoked token is refused at its next request.
- **Start-up** opens the database, migrates, scans the library and sweeps, nothing else: no file is read
  (checksums are computed after, in the background), no certificate fetched. Under 2 s on a library of a thousand files (a test).

## Memory budgets

The app spends its life moving gigabytes through a small pod, so tests hold the numbers (`make bench-memory`, Linux,
`/proc`, the real `wire()` in a process of its own):

Measured 2026-12-06 (Linux, Go 1.26, the test process: the app and the test's own client, so an upper bound):

| | Budget | Measured |
|---|---|---|
| At rest, 1 000 files | 25 MiB RSS | 24.5–24.9 MiB |
| 10 GiB download, plain | 40 MiB RSS, 8 MiB heap | 24.9–25.1 MiB RSS, 2.9 MiB heap (2.7–3.9 s) |
| 10 GiB download, TLS | 40 MiB RSS, 8 MiB heap | 28.6–29.1 MiB RSS, 5.4 MiB heap (7.5–7.9 s) |
| 10 GiB streaming upload | 40 MiB RSS, 8 MiB heap | 25.8–26.0 MiB RSS, 3.1 MiB heap (5.5–5.6 s) |
| Start-up, `wire()` to the first answer, 1 000 files | 2 s | 14 ms |

Since then, on another machine (2026-12-29) where the app before both was 25.9–26.1 MiB at rest, already over: checksums
added about 0.3 MiB, and the MCP SDK about 1.5 to 2 MiB more, agents connected or not (its code and types; the tools'
schemas wait for the first agent). Transfers stay well within their budgets.

At rest is the tightest: the test binary carries `testing` and `httptest` on top of the app. The budgets:

- **At rest:** at most 25 MiB RSS after start-up on a library of 1 000 files.
- **During a 10 GB transfer:** a sparse 10 GB file downloaded over loopback, plain and over TLS, and a 10 GB
  streaming upload: at most 40 MiB RSS and 8 MiB of heap at any point. `TestTransferHeap` does the same with 1 GB in
  every test run.
- **An unlock** adds argon2id's 7 MiB for its tens of milliseconds, one at a time.
- `GOMEMLIMIT` is not needed to stay within these; the README says what to set as a container limit (64 MiB).
- No library goes in for a few lines: the tus server and client, sizes and dates are our own small code with tests.

## Testing

kipitchat's five layers and rules, unchanged (`make cover`, `make e2e`, `make lint` pass before a change is done).
The brief's required tests, and where they live:

| Test | Layer |
|---|---|
| A download resumed or split into ranges counts once; the limit reached blocks a new session, an open one still resumes | `usecase/shares` unit; `cmd/kipitshare/journey_download_test.go` over HTTP with real Range requests |
| Expiry: the sweeper ends the share and deletes the file only if "delete file" is set and no other share needs it | `usecase/shares` unit on a fake clock; journey |
| A dropped file still being copied (size changing, `.part`) is not listed; it appears once settled | `usecase/library` unit on a fake clock and a temp dir |
| Path traversal and a symlink pointing outside the library are refused | `infrastructure/files`; HTTP contract on `/api/v1/files` names |
| Split mode: every admin and API route answers 404 on the public listener | `cmd/kipitshare/routes_test.go`: walks `routeAccess` and asks each route of the public listener |
| Wrong-password limit and locking; the same 404 for unknown, ended and locked shares | HTTP contract: compares status and body byte for byte |
| An upload broken partway leaves nothing in the library and resumes from its offset | `delivery/http` tus contract (a body cut mid-chunk), journey with the streaming `POST` cut short |

Plus: the memory and start-up budgets above; the tus handlers against the protocol's own examples; the UI journeys
(`web/e2e`, WebKit at iPhone size and desktop Chromium): upload with a pause and a resume after a reload, create a
share, open its link in a fresh context, wrong password then right, download, see the count and the activity; the
download page in French. A fake clock (`domain.Clock` port) for everything with a time in it: no sleeps.

## Build order

One PR stack per phase.

0. **Repo** — `kipit-labs/kipitshare` on GitHub (MIT, public), this design doc and a `CLAUDE.md` adapted from
   kipitchat's in the first PR; main's ruleset copied from kipitchat (PR required, the CI checks, rebase only).
1. **Skeleton from kipitchat** — config, ids, sqlite, accounts from the module, kipitid sign-in, middleware and
   headers, the two listeners with split mode and its route test, the two web bundles and their embeds, i18n with
   the missing-key tests, the admin shell in both layouts. Dockerfile (amd64 and arm64), CI, release workflow. The
   colour's slot added to the kipit-labs site.
2. **Library** — first in the kipitidy repo: `FilePicker` (a picker button, a drop zone over an area or the whole
   page, a compact form field; gives `File[]`) and `UploadRow` (name, progress, speed, pause, resume, retry, cancel),
   released and bumped here, as drawn on the design canvas; kipitiny, kipitfit and kipitrek move onto them when they
   like. Then `os.Root` paths, the scanner and settle rule, streaming upload, tus, the files API, the Library page
   with uploads.
3. **Shares and the download** — shares API, argon2id, unlock and sessions, serving and counting, the limiter and
   locking, the sweeper, the Shares page and New share dialog, the download page.
4. **Automation and ops** — API tokens, status, the Activity page, built-in TLS, the memory and start-up budgets,
   the README's Kubernetes example. Release 0.1.0 and the first install.

## Open questions

- **The name** — decided: kipitshare (2026-12-05).
- **The colour** — decided: sky `#38bdf8`, slot 5.
- **tus or our own protocol** — decided: tus 1.0 core, creation and termination, implemented here. tusd's module
  brings its storage backends and hook machinery for four handlers we can write in about 200 lines; an own protocol
  would be as long and known to no other tool, while tus clients (tus-js-client, rclone's or curl scripts following
  the spec) work with ours as they are. The browser side is our own `fetch` loop rather than tus-js-client.
- **Accounts** — decided: the `kipitid/accounts` module alone. It already runs local accounts with kipitid
  optional, and the setup token makes the first admin, which is the "single local admin" a small install wants.
- **fsnotify** — dropped for the 5 s rescan (see Library). Say if drops must appear faster than 15 s.
- **Max downloads as a hard cap?** As written, the limit is checked at unlock and a few sessions open at the same
  time can each finish. Reserving a slot per open session makes it exact, but then an abandoned session holds a
  slot for up to 6 h and blocks the recipient's other device.
