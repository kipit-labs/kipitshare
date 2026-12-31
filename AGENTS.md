# kipitshare

Design doc: `docs/design.md` — read before architectural changes. Roadmap in "Build order". The UI as drawn:
https://claude.ai/artifact/BAR8QcQG1hu3uB5qLDVE7p (the owner's design canvas).

## Rules
- ONE process with one SQLite file: no Postgres/Redis/worker containers for its own state. No Node at runtime.
- Files live on the volume only: `/data/library/` and `/data/.incoming/`. Never read a file into memory: stream it
  (`io.Copy`, `http.ServeContent`). Every path in the library goes through the `os.Root` in
  `internal/infrastructure/files`: never `filepath.Join` a client's name onto `/data`.
- Small is the point: RAM budgets are in `docs/design.md` (Memory budgets). No dependency for a few lines, Go or web
  (the tus server and client are our own code).
- Clean architecture, dependencies point inward: `internal/domain` (entities, ports, coded errors, rules several use
  cases share) has no framework imports; `internal/usecase/<area>` holds the logic, one `Service` per area; the
  accounts (sign-in, sessions, passkeys, second factors, invites, members, audit) come from
  `github.com/kipit-labs/kipitid/accounts`, mounted with `accountshttp`; `internal/infrastructure` the adapters
  (SQLite, the volume, argon2id for share passwords, kipitid's people sync; the accounts' passkeys, SMTP and crypto are
  the module's own packages); `internal/delivery/http` the handlers, `internal/delivery/mcp` the AI agents' tools. Wiring only in `cmd/kipitshare/main.go` (`wire()`). Handlers never touch SQL. depguard in
  `.golangci.yml` enforces it: never `//nolint` it, fix the dependency.
- AI agents reach the app through `/mcp` alone: thin tools over the use cases, their rules in
  `internal/usecase/shares/agents.go`. A tool never gives a password, a share's id (it is the link: use `shares.Ref`) or
  an IP address, and never deletes a file, even by ending a share. Nothing about accounts or admin.
- Interfaces only where the code meets the outside (database, volume, hashing, mail, clock), declared as ports in
  `domain`. A use case that needs another takes its `*Service`: no interface for code with one implementation inside
  the app.
- Files stay under 500 lines (revive, oxlint); split by concern, not by size.
- Persistence only through the `domain` repositories, all implemented by `sqlite.Store`, which maps its own bun models
  (`models.go`) to the entities; keep SQL portable. STRICT tables, TEXT ULID ids (`internal/ids`; share ids are 128
  random bits, base64url), times as UTC TEXT, goose migrations in `internal/infrastructure/sqlite/migrations` (never
  edit a released one, add the next).
- Two listeners when `KIPITSHARE_ADMIN_ADDR` is set: each builds its own mux from its own route list. A route is
  public (`/d/*`) or admin, never both; `cmd/kipitshare/routes_test.go` (`routeAccess`) checks every admin route is a
  404 on the public listener.
- The public routes give one 404 for unknown, ended, locked and missing shares, byte for byte. Nothing on the public
  listener lists or names anything.
- User-facing errors are `domain.Error` values with a stable `code` (`domain.Coded(...)`, declared by the use case that
  returns them, or in `domain` when several do); the API adds its own in `apiCodes`
  (`internal/delivery/http/api.go`). Every code of kipitshare's needs `errors.<code>` in both
  `web/src/locales/en.json` and `fr.json` — a Go test fails otherwise; the accounts module's codes are translated by
  `@kipit-labs/accounts`. `/api/v1` is used by other tools: never rename or remove a field, route or code.
- Every UI string goes through i18next, in both catalogs. French plurals need `_one`, `_many` and `_other`; the vitest
  catalog test fails on a missing key or a variable mismatch.
- UI primitives come from `@kipit-labs/kipitidy`, imported per file (`@kipit-labs/kipitidy/button`). Kit first: a
  component any app could use goes into the kipitidy repo (change, release, bump here), not into `web/src`. The file
  picker and upload rows are kipitidy's `FilePicker` and `UploadRow`.
- Two bundles: the admin app (`web/src`, `vite.config.ts`) and the download page (`web/download`,
  `vite.download.config.ts`, base `/d/`). The public listener serves the download bundle only; it stays under 100 KB
  gzipped.
- The homepage (`web/home.html`, `web/src/home`) is what `/` serves the signed out, on the admin side only: static HTML,
  prerendered by `pnpm build` (`scripts/prerender.mjs`), no script. `web/home.go` serves it, `API.Visitor` says to whom.
  Its copy states what the code does: change it with the feature. The signed-out app's sign-in page is `/login`.
- Web pages and the logic only they use live in `web/src/features/<area>/`; `web/src/lib` holds what several features
  share (API client, tus client, errors, formats).
- The admin app is designed for phones and desktops alike (phone 390×844, desktop from 1024 px: the layouts of
  `docs/design.md` Screens); the download page is phone first. Theme via kipitidy's `theme.css`; the only overrides
  are the sky `--primary` and `--sidebar-primary` (kipitshare's kipit-labs colour, slot 5) in the CSS entry files. Connected, kipitid's theme may
  replace them (`features/layout/Theme.tsx`): a colour comes from a token, never written in a component.
- Account pages (sign-in, sign-up, account, sessions, passkeys, second factors, members, invites, audit log) come from
  `@kipit-labs/accounts`. Don't rebuild one in `web/src`: change the package in the kipitid repo.
- Sign-up is invite-only unless the hoster sets `KIPITSHARE_REGISTRATION_ENABLED`. The first account always needs the
  setup token.
- The website's demo is this server built for WebAssembly (`cmd/kipitshare/demo_js.go`, `web/src/demo`): everything `wire()`
  reaches must build with `GOOS=js GOARCH=wasm` (`make demo`). Never fake a route for it: its made-up files and shares go
  in through the API (`web/src/demo/seed.ts`).

## Testing
The tests are the safety net that lets agents change code: a change is done when `make cover`, `make e2e` and
`make lint` pass, run, not assumed. Five layers, each one required for what it covers:

| Layer | Where | Covers |
|---|---|---|
| Unit | `internal/usecase/*/*_test.go`; `internal/domain` | business rules, edge cases |
| Adapter integration | `internal/infrastructure/sqlite/*_test.go` (real SQLite, `accountstest.Run`), `files` (a temp dir), `argon2` | SQL, the volume, hashing |
| HTTP contract | `internal/delivery/http/*_test.go` (on the real SQLite store), `cmd/kipitshare/routes_test.go` (`routeAccess`) | status and error codes, cookies, Range, tus, who may call each route, on which listener |
| API end to end | `cmd/kipitshare/journey*_test.go`: the real `wire()` over HTTP on SQLite | user journeys across every layer |
| UI end to end | `web/e2e/*.e2e.ts` (Playwright): the real binary on a fresh database, WebKit at iPhone size and desktop Chromium | user journeys in a browser, both layouts, uncaught page errors |

- A new route goes into `routeAccess`; a new user-facing flow adds or extends a journey in both end-to-end suites
  (API, and UI for what users tap).
- UI tests find elements by role and label, as users and screen readers do, never by CSS class or test id: an element
  a test cannot find by name is an accessibility bug. They wait on state or responses, never on timeouts. Any
  uncaught page error fails the test (`e2e/fixtures.ts`). Each run starts on a fresh database and library.
- Write the test first and watch it fail for the right reason: a test that never failed proves nothing. For a bug,
  the failing test is the reproduction.
- Never weaken, skip or delete a test, add `//nolint`, or lower `COVERAGE_FLOOR` to get green. If a test is wrong,
  fix it in its own commit and say why in the PR.
- A refactor keeps the end-to-end, route and handler tests unchanged: editing one means behavior changed, and the
  PR says so.
- Tests are deterministic: no sleeps, no real network; time through the `domain.Clock` port. Big files are sparse
  (`os.Truncate`), never written out.
- `COVERAGE_FLOOR` only goes up: raise it when coverage does.
- Frontend logic gets vitest tests next to it.
- A new test runs repeated before it is trusted: `make e2e ARGS="--repeat-each 5"`. A flaky test is a bug, never
  retried away (`retries: 0`).

## Commands
`make dev-api` / `make dev-web` / `make demo` / `make e2e-demo` / `make test` / `make cover` / `make e2e` / `make lint` / `make build` / `make docker`.
`go:embed` needs `web/dist`; make targets stub it via `ui-stub`. Run oxlint with `--threads 1` if it runs out of
memory.
