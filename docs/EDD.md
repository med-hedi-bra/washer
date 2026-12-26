# Washer: EDD (engineering design)

## Stack
- Go 1.25 (pgx requires it; method+wildcard patterns in `http.ServeMux`, e.g. `"GET /laundromats/{id}"`, read with `r.PathValue("id")`).
- GORM (`gorm.io/gorm` + `gorm.io/driver/postgres`) for DB access and schema management (`AutoMigrate`). Third-party deps are limited to these; routing stays stdlib `net/http`.
- API docs: hand-written OpenAPI 3 spec (`api/internal/docs/openapi.yaml`, embedded with `go:embed`), served at `/openapi.yaml`, with Swagger UI at `/docs` (UI assets load from the unpkg CDN, so the browser needs internet).
- `log/slog` for logging, `encoding/json`.
- Docker Compose for Postgres + API; all commands run through `make` (Docker).

## Layout
```
washer-api/                    # repo root
  docker-compose.yml           # db + api + ui + pgadmin (+ api-dev tools profile)
  pgadmin/servers.json         # pre-registered DB connection for pgAdmin
  Makefile                     # docker-based: up, down, reset, logs, build, vet
  docs/PRD.md  docs/EDD.md
  CLAUDE.md                    # guidance for Claude Code
  ui/                          # React + Vite frontend (Dockerfile, src/App.jsx, src/api.js)
  api/
    Dockerfile  go.mod  go.sum
    cmd/api/main.go            # config, db open, server start, graceful shutdown
    internal/
      config/config.go         # env: PORT, DATABASE_URL
      repository/repository.go # GORM DB layer (Open + AutoMigrate, queries)
      docs/                    # openapi.yaml + Swagger UI handlers
      handler/                 # http handlers + routes + json helpers + middleware
      model/model.go           # Laundromat, Machine, Status types + validation
```
Layers: handler → repository → Postgres. The handler holds a `*repository.DB` directly (no interface, kept simple on purpose; an interface can be added later when tests need a fake).

## Runtime (Docker only)
- `docker compose` services: `db` (postgres:16-alpine), `api` (built from `api/Dockerfile`, multi-stage, static binary).
- `api-dev` (profile `tools`): `golang` image with `./api` mounted, used by `make vet` so no local Go is needed.
- Schema: created/updated by GORM `AutoMigrate` on API startup (no SQL migration files). The API retries the DB connection at startup. `make reset` wipes the volume.
- `ui` service: `node:22-alpine` running the Vite dev server on `5173` (`./ui` mounted for live reload). Dev-only setup; a production build would serve `vite build` output from nginx.
- `pgadmin` service: `dpage/pgadmin4` on `5050`, dev-only, runs without a login screen. It registers the `db` server from `pgadmin/servers.json`; enter the DB password (`washer`) when connecting. Its state (saved password, settings) persists in the `pgadmin_data` volume (wiped by `make reset`). Takes ~1 min to start.
- Ports: UI `5173`, API `8080`, Postgres `5432`, pgAdmin `5050`.
- The browser calls the Go API directly (`ui/src/api.js`: `http://<page host>:8080`, i.e. `localhost:8080` on the dev PC; override with `VITE_API_URL`). There is no Vite proxy. The API therefore has a CORS middleware (`cors` in `handler.go`, `Access-Control-Allow-Origin: *`, dev only: auth uses a Bearer header, not cookies; restrict before going public).

## Data model (GORM structs in `api/internal/model/model.go`; equivalent SQL shown for reference)
```sql
CREATE TABLE laundromats (
  id         BIGSERIAL PRIMARY KEY,
  name       TEXT NOT NULL,
  address    TEXT NOT NULL,
  city       TEXT NOT NULL,
  cycle_seconds INT NOT NULL DEFAULT 10 CHECK (cycle_seconds > 0),  -- how long a scan keeps a machine in_use
  price_cents   INT NOT NULL DEFAULT 0 CHECK (price_cents >= 0),    -- price of one cycle, EUR cents (informational)
  user_id    BIGINT,                   -- owner (creator). NULL = created before logins existed: nobody sees it
  created_at TIMESTAMPTZ NOT NULL DEFAULT now()
);
CREATE TABLE machines (
  id          BIGSERIAL PRIMARY KEY,
  laundromat_id    BIGINT NOT NULL REFERENCES laundromats(id) ON DELETE CASCADE,
  name        TEXT NOT NULL,
  type        TEXT NOT NULL CHECK (type IN ('washer','dryer')),
  capacity_kg INT CHECK (capacity_kg > 0),
  status      TEXT NOT NULL DEFAULT 'available'
              CHECK (status IN ('available','in_use','out_of_service')),
  status_updated_at TIMESTAMPTZ NOT NULL DEFAULT now(),
  in_use_until TIMESTAMPTZ,            -- set by /start, cleared on release or manual status change
  created_at  TIMESTAMPTZ NOT NULL DEFAULT now(),
  UNIQUE (laundromat_id, name)
);
CREATE INDEX machines_laundromat_status_idx ON machines(laundromat_id, status);
CREATE TABLE usages (                 -- one row per cycle started by a scan
  id BIGSERIAL PRIMARY KEY,
  machine_id BIGINT NOT NULL REFERENCES machines(id) ON DELETE CASCADE,
  laundromat_id BIGINT NOT NULL,
  started_at TIMESTAMPTZ NOT NULL,
  duration_seconds INT NOT NULL,      -- copied from the laundromat at that moment,
  price_cents INT NOT NULL            -- so editing the settings never rewrites history
);
CREATE INDEX idx_usage_laundromat_started ON usages(laundromat_id, started_at);
CREATE TABLE push_subscriptions (     -- who to notify when the running cycle ends
  machine_id BIGINT PRIMARY KEY REFERENCES machines(id) ON DELETE CASCADE,
  endpoint TEXT NOT NULL,             -- the browser's push service URL
  p256dh TEXT NOT NULL,
  auth TEXT NOT NULL,
  phone TEXT NOT NULL DEFAULT ''     -- SMS instead of push
);
CREATE TABLE sms_logs (               -- SMS asked in the last 24 h, for the limits
  id BIGSERIAL PRIMARY KEY,
  phone_hash TEXT NOT NULL,
  created_at TIMESTAMPTZ NOT NULL
);
CREATE TABLE users (
  id BIGSERIAL PRIMARY KEY,
  email TEXT NOT NULL UNIQUE,
  name TEXT,
  password_hash TEXT NOT NULL DEFAULT '',         -- bcrypt; empty = Google only
  email_verified BOOLEAN NOT NULL DEFAULT false,  -- proved by Google login or a reset link
  created_at TIMESTAMPTZ NOT NULL DEFAULT now()
);
CREATE TABLE password_resets (        -- pending "forgot password" links
  token_hash TEXT PRIMARY KEY,        -- SHA-256 of the emailed token
  user_id BIGINT NOT NULL,
  expires_at TIMESTAMPTZ NOT NULL     -- 1 hour; single use
);
CREATE TABLE sessions (               -- one row per login
  token TEXT PRIMARY KEY,             -- random, sent by the UI as a Bearer token
  user_id BIGINT NOT NULL,
  expires_at TIMESTAMPTZ NOT NULL     -- 7 days; expired rows are ignored (never purged in v1)
);
```
AutoMigrate only adds tables/columns/indexes; it never drops or alters existing columns. Adopt a versioned migration tool before changing the schema in production.

## API
"Login" = `Authorization: Bearer <token>` from `POST /auth/google`, `/auth/register` or `/auth/login`; without it you get 401. Login routes only see the caller's own laundromats and machines (404 for others'). Public: `/auth/google`, `/auth/register`, `/auth/login`, `/auth/forgot-password`, `/auth/reset-password`, `/machines/{id}/start`, `/machines/{id}/status`, `/notification-options`, `/machines/{id}/push`, `/machines/{id}/sms`, `/machines/{id}/qr.png` (opened as a plain link, so it cannot send a header), `/healthz`, `/docs`, `/openapi.yaml`.

| Method & path | Body | Success | Errors |
|---|---|---|---|
| `POST /auth/google` | `{credential}` (Google ID token) | 200 `{token, user}` | 400, 401 bad token, 503 `GOOGLE_CLIENT_ID` unset |
| `POST /auth/register` | `{email,password}` (password 8-72) | 201 `{token, user}` | 400, 409 email taken, 422 |
| `POST /auth/login` | `{email,password}` | 200 `{token, user}` | 400, 401 wrong email or password |
| `POST /auth/forgot-password` | `{email}` | 204 (also for unknown emails) | 400 |
| `POST /auth/reset-password` | `{token,password}` | 204 | 400, 422 bad/expired link or password |
| `POST /auth/logout` (login) | | 204 | 401 |
| `GET /stats?days=&tz=` (login) | | 200 dashboard figures (see `STATS.md`) | 422 |
| `POST /laundromats` (login) | `{name,address,city,cycle_seconds?,price_cents?}` (`cycle_seconds` defaults to `CYCLE_SECONDS`) | 201 laundromat | 400, 422 |
| `GET /laundromats` (login) | | 200 `[laundromat]` | |
| `GET /laundromats/{id}` (login) | | 200 laundromat | 404 |
| `PUT /laundromats/{id}` (login) | `{name,address,city,cycle_seconds,price_cents}` (full replace) | 200 laundromat | 404, 422 |
| `DELETE /laundromats/{id}` (login) | | 204 (machines and usages go with it) | 404 |
| `GET /laundromats/{id}/usages` (login) | | 200 `{cycles_24h, revenue_24h_cents, usages:[usage]}` (100 latest) | 404 |
| `POST /laundromats/{id}/machines` (login) | `{name,type,capacity_kg?}` | 201 machine | 404 laundromat, 409 duplicate name, 422 |
| `GET /laundromats/{id}/machines?status=` (login) | | 200 `[machine]` | 404, 422 bad status |
| `GET /machines/{id}` (login) | | 200 machine | 404 |
| `PUT /machines/{id}` (login) | `{name,type,capacity_kg?}` (full replace; status untouched) | 200 machine | 404, 409 duplicate name, 422 |
| `PATCH /machines/{id}/status` (login) | `{status}` | 200 machine | 404, 422 |
| `POST /machines/{id}/start` | | 200 machine (`in_use`, `in_use_until` set) | 404, 409 not `available` |
| `GET /machines/{id}/status` | | 200 `{name, status, seconds_left}` (public, for the scan page) | 404 |
| `GET /notification-options` | | 200 `{push_key, sms}` | |
| `POST /machines/{id}/sms` | `{phone}` (international) | 204 | 404, 409, 422, 429 daily limit, 503 |
| `POST /machines/{id}/push` | `{endpoint,p256dh,auth}` | 204 | 404, 409 no running cycle or already subscribed, 422, 503 |
| `GET /machines/{id}/qr.png` | | 200 PNG | 404 |
| `GET /healthz` | | 200 `{"status":"ok"}` | 503 |
| `GET /docs` | | Swagger UI | |
| `GET /openapi.yaml` | | OpenAPI spec | |

Laundromat JSON: `{id, name, address, city, cycle_seconds, price_cents, created_at}`. Usage JSON: `{id, machine_id, machine_name, laundromat_id, started_at, duration_seconds, price_cents}`. "Revenue" is only price x cycles: there are no payments yet.

Machine JSON: `{id, laundromat_id, name, type, capacity_kg, status, status_updated_at, in_use_until, created_at}`.

### QR scan flow
1. `GET /machines/{id}/qr.png` encodes `PUBLIC_URL/?scan={id}` (the UI, not the API: a scan is a browser GET, and a GET must not change state).
2. The UI sees `?scan=` and shows a customer page driven by the public `GET /machines/{id}/status` (polled every 5 s, and when the phone is unlocked again): a "Start" button when the machine is `available`; clicking it calls `POST /machines/{id}/start` (nothing is sent just by opening the page). While `in_use` it shows a countdown (the API returns `seconds_left`, so the phone's clock does not matter; the page ticks locally between polls) and a progress bar. When the cycle started from this page ends, it shows "done", vibrates (if supported), changes the tab title and stops polling (reloading the page forgets that it started the cycle). A second person scanning a running machine sees the same countdown, then the "Start" button. The alarm (three beeps, prepared by the Start or Notify tap) and the "done" screen only work while the page is open; for a locked or closed phone there is Web Push (below).
3. `start` is one atomic `UPDATE ... WHERE status='available'`: `available` -> `in_use`, `in_use_until = now + the laundromat's cycle_seconds`, and a `usages` row is inserted in the same transaction. Busy or `out_of_service` machines give 409.
4. `releaseLoop` (goroutine in `main.go`, every 1 s) sets `in_use` machines with `in_use_until <= now` back to `available`. State is in the DB, so restarts just catch up. A manual `PATCH /status` clears `in_use_until`, so a machine an operator sets to `in_use` is never auto-released.
5. The admin pages poll every 2 s to show scans and releases.
- Notification (Web Push): while a timed cycle runs, "Notify me when it's done" subscribes the browser (service worker `ui/public/sw.js`) and sends the subscription to `POST /machines/{id}/push`. `releaseLoop` deletes it when it frees the machine and sends the message through `internal/push`, without retry. Starting a machine or changing its status by hand deletes a leftover one.
  - One subscription per cycle, first come first served: customers are anonymous, so the API cannot tell who started the machine.
  - The API only posts to the known browser push services, never to an arbitrary URL.
  - Needs VAPID keys (README) and HTTPS (or `localhost`). On iPhone it works only for a page added to the home screen (`manifest.webmanifest`, iOS 16.4+).
- SMS: the scan page offers "Notification" or "SMS" (only what `GET /notification-options` says is configured). `POST /machines/{id}/sms` stores the number in the same one-per-cycle row; `releaseLoop` sends it through `internal/sms` (Twilio HTTP API, no SDK). The number is deleted when the cycle ends. Because anyone can type any number, there are at most 3 SMS a day per number and 100 in total (`sms_logs`, numbers hashed). Numbers are not verified: add a confirmation code or captcha before going public.
- Starting a machine is public (customers have no account): anyone who knows a machine id can start it. A per-machine token in the QR URL is the fix if needed.
- Phones cannot reach `localhost`: set `PUBLIC_URL` to the PC's LAN address (`PUBLIC_URL=http://192.168.x.x:5173 docker compose up -d api`) and use the same Wi-Fi.

### Ownership
- A laundromat belongs to the user who created it (`laundromats.user_id`); its machines belong to the same user through the laundromat.
- Every login-protected route only sees the caller's data: lists are filtered by `user_id`, and a laundromat or machine of someone else (or unknown) gives **404**, not 403, so ids of other users do not leak. Repository: `GetLaundromat(userID, id)`, `ListLaundromats(userID)`, `GetMachineOfUser(userID, id)`; handlers get the user from `currentUser(r)` (set by `requireLogin`).
- Public routes (`start`, `qr.png`) use the unscoped `GetMachine`: customers are not owners.
- Laundromats created before this feature have `user_id NULL` and are hidden. Claim one with SQL in pgAdmin: `UPDATE laundromats SET user_id = (SELECT id FROM users WHERE email = 'you@gmail.com') WHERE user_id IS NULL;`

### Google login flow
1. The UI (`Login` in `App.jsx`) shows Google's "Sign in with Google" button (Google Identity Services script in `index.html`, client ID from `VITE_GOOGLE_CLIENT_ID`). Google gives the browser an ID token (JWT).
2. The UI sends it to `POST /auth/google`. The API (`handler/auth.go`) asks Google's `tokeninfo` endpoint to validate signature and expiry, then checks `aud == GOOGLE_CLIENT_ID` and `email_verified`.
3. The API upserts the user by email, creates a `sessions` row (random 32-byte token, 7 days) and returns `{token, user}`.
4. The UI keeps it in `localStorage` (`washer_session`) and sends `Authorization: Bearer <token>`. `requireLogin` wraps protected routes and looks the token up in `sessions`. On a 401 the UI clears the session and shows the login again.
- Any Google account can sign in (no allowlist yet). Session tokens are stored as-is (not hashed). `tokeninfo` costs one HTTP call per login; fine at this scale.
- Config: `GOOGLE_CLIENT_ID` (set in `.env` next to `docker-compose.yml`; compose passes it to the API and, as `VITE_GOOGLE_CLIENT_ID`, to the UI).

### Email and password
- `handler/password.go`. Emails are lowercased; passwords are 8-72 characters, stored as bcrypt hashes. Register and login create the same kind of session as Google.
- One account per email: Google and password sign in to the same user. A Google user adds a password through "Forgot password?".
- Registering does not verify the email. So that nobody can register someone else's address and wait, the first Google login on an unverified account removes its password and closes its sessions.
- Reset: `forgot-password` stores a hashed random token and emails `PUBLIC_URL/?reset=<token>` (in the background, always answering 204). `reset-password` uses the token once, sets the password, marks the email verified and deletes all the user's sessions.
- Email: `internal/mailer` (stdlib `net/smtp`). Env `SMTP_ADDR`, `SMTP_USER`, `SMTP_PASSWORD`, `SMTP_FROM`. In dev the `mailpit` service catches everything: http://localhost:8025. For real emails set those variables in `.env`.
- Not done: rate limiting on login and forgot-password (needed before going public).

## Key implementation notes
- `routes.go` builds one `*http.ServeMux`, wrapped by middleware: request logging, panic recovery, `http.MaxBytesReader` (1 MB), and `Content-Type: application/json`.
- Helpers: `writeJSON(w, code, v)`, `writeError(w, code, msg)`, `decodeJSON` with `DisallowUnknownFields`.
- Every DB call uses `r.Context()` and a query timeout. Queries are parameterized.
- GORM is opened with `TranslateError: true`: `gorm.ErrDuplicatedKey` → 409, `gorm.ErrForeignKeyViolated` / `gorm.ErrRecordNotFound` → 404.
- `http.Server` has Read/Write/Idle timeouts. `main` handles SIGINT/SIGTERM with `server.Shutdown`.
- Config from env: `TWILIO_ACCOUNT_SID`, `TWILIO_AUTH_TOKEN`, `TWILIO_FROM` (SMS off without them), `SMS_LOG_ONLY`, `VAPID_PUBLIC_KEY`, `VAPID_PRIVATE_KEY` (both empty = notifications off), `VAPID_SUBJECT` (contact email or `https:` URL, no `mailto:`), `PORT` (default 8080), `DATABASE_URL`, `PUBLIC_URL` (default `http://localhost:5173`), `CYCLE_SECONDS` (default 10): the cycle length given to a new laundromat that does not specify one. The real value lives on each laundromat (`cycle_seconds`).

## Testing
`make test` recreates a `washer_test` database in the compose Postgres and runs `go test ./...` (stdlib `testing` only).
- `model/model_test.go`: validation and email normalization.
- `handler/unit_test.go`: stats parameters and day filling, id and JSON parsing, error mapping, CORS preflight (no database).
- `config/config_test.go`: `CYCLE_SECONDS` fallback.
- `handler/handler_test.go`: real routes through `httptest` against that database: login/logout, ownership (404), starting a machine. Skipped without `TEST_DATABASE_URL`.

Not covered yet: update routes, stats, password reset, Google login, auto-release, the UI.

## Status
- Done: api (all v1 endpoints), GORM, OpenAPI + Swagger UI, Docker setup, `api/` + `ui/` split.
- UI done: Google / email login screens; app shell with a sidebar (laundromat switcher, navigation, account, theme toggle) and four pages kept in React state (no router): Overview (24 h revenue and cycles, occupancy, out-of-service count, cycles-per-hour bar chart, recent activity, live machine tiles), Machines (search, status filter, status dropdown, inline edit, printable QR label), History (latest cycles), Settings (laundromat details, cycle and price, delete with confirmation). Onboarding and empty states, success/error toasts, mobile layout, dark mode (saved in `localStorage` as `washer_theme`, defaults to the system setting, applied by an inline script in `index.html` before first paint); customer scan page (`/?scan=ID`) with a Start button. Plain CSS (`styles.css`: light tokens in `:root`, dark overrides in `[data-theme='dark']`), no UI or chart libraries. Machines are fetched whole every 2 s and filtered client-side; usages refresh every 5 s. The hourly chart is computed in the browser from the latest 100 usages (and says so when that is not the whole day).
- Basic API tests (see Testing). Not started: UI tests, UI production build.

## Verification
1. `make up`, then `make vet`.
2. Walk through:
```
curl -XPOST localhost:8080/laundromats -d '{"name":"Laverie Centre","address":"1 rue X","city":"Lyon"}'
curl -XPOST localhost:8080/laundromats/1/machines -d '{"name":"W1","type":"washer","capacity_kg":8}'
curl localhost:8080/machines/1                      # status: available
curl -XPATCH localhost:8080/machines/1/status -d '{"status":"in_use"}'
curl 'localhost:8080/laundromats/1/machines?status=in_use'
```
3. Open http://localhost:8080/docs and try the endpoints from Swagger UI.
4. Error cases: bad status → 422, unknown id → 404, duplicate machine name → 409.
5. `make down` (or `make reset` to wipe data).

## Open assumptions (change if wrong)
- Auth is Google SSO or email + password (anyone can sign up); the single status field is the whole "status" concept (no history).
- Delete of laundromats and machines, and update of laundromats, are out of scope for v1. Machines can be edited (name/type/capacity) via `PUT /machines/{id}`.
