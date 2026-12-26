# CLAUDE.md

Washer: laundromat management API (laundromats, machines, machine status). Learning project: prefer simple, readable code over abstraction.

## Simplicity and readability
- Always choose the simplest solution that works. Add no abstraction, helper, or option until it is needed.
- Readability comes first: clear names, short functions, straightforward control flow, comments only for the "why".

## Layout
- `api/`: Go backend (module `washer-api`). `ui/`: React + Vite frontend (plain JS, no router/state library): `src/api.js` (fetch wrapper), `src/App.jsx` (all components), `src/styles.css`.
- `docs/PRD.md` (what), `docs/EDD.md` (how), `docs/STATS.md` (dashboard metrics). Keep them in sync when behavior changes.
- `api/cmd/api/main.go`: wiring (config, DB open with retry, server, graceful shutdown).
- `api/internal/model`: structs, GORM tags, validation. No HTTP or DB calls.
- `api/internal/repository`: GORM queries (`repository.DB`). Maps DB errors to `ErrNotFound` / `ErrDuplicate`. No HTTP.
- `api/internal/handler`: routes, JSON, status codes, middleware. Uses `*repository.DB` directly (no interface). No GORM or SQL here.
- `api/internal/docs`: embedded `openapi.yaml` + Swagger UI (`/docs`).

## Rules
- Routing is stdlib `net/http` only (Go 1.22+ `"GET /laundromats/{id}"` patterns). No gorilla/mux/chi/gin.
- DB access goes through GORM in `repository`. Schema comes from model structs via `AutoMigrate` (no SQL migration files).
- Errors: JSON `{"error":"..."}`; 400 bad id/JSON, 401 login required, 404 not found, 409 duplicate, 422 validation.
- Auth: Google SSO (`handler/auth.go`) or email + password with emailed reset link (`handler/password.go`, `internal/mailer`; dev emails at http://localhost:8025). Both give a DB session token; protected routes are wrapped in `requireLogin` in `handler.New`. Start (QR scan), `status` (scan page countdown), push/SMS subscribe and notification options (customer notification), `qr.png`, `/healthz` and docs are public on purpose. New routes: decide public vs `requireLogin`.
- Ownership: a laundromat belongs to its creator (`laundromats.user_id`). Login routes must scope by `currentUser(r).ID` (repository `...(userID, id)` methods); other users' data is 404, never 403.
- Machine statuses: `available`, `in_use`, `out_of_service` (changed via `PATCH /machines/{id}/status`, `POST /machines/{id}/start` (QR scan: `available` -> `in_use`), and the auto-release job in `main.go` (`in_use` -> `available` after the laundromat's `cycle_seconds`; `CYCLE_SECONDS` is only the default for new laundromats). Each start also records a `usages` row (history).).
- When adding or changing an endpoint, update `api/internal/docs/openapi.yaml` by hand and `docs/EDD.md`.

## Running (everything in Docker, nothing runs locally)
- `make up` / `make down` / `make reset` (wipes DB) / `make logs` / `make vet` / `make test` / `make seed EMAIL=you@gmail.com` (sample data for that user, `scripts/seed.sh`, idempotent) (needs `make`; otherwise use the `docker compose` commands in the Makefile).
- UI at http://localhost:5173 (Vite dev server in Docker, live reload). The browser calls the API directly at `http://<page host>:8080` (`ui/src/api.js`, override with `VITE_API_URL`); no Vite proxy, so the API has a CORS middleware (`handler.go`).
- pgAdmin at http://localhost:5050 to inspect the DB (no login in dev; the `washer (docker)` server is preconfigured from `pgadmin/servers.json`, password `washer`).
- API at http://localhost:8080, Swagger UI at http://localhost:8080/docs.
- If an endpoint or JSON field changes, update `ui/src/api.js` / `App.jsx` too.

## GitHub MCP
- Configured in `.mcp.json` (remote server `https://api.githubcopilot.com/mcp/`). The token is not in the repo: `GITHUB_PERSONAL_ACCESS_TOKEN` is exported in `~/.bashrc`, so launch `claude` from a shell that loaded it.

## Tests
- Every new feature or behavior change comes with tests, in the same change; a bug fix gets a test that would have caught it.
- Pure logic (validation, parsing, helpers): unit test next to the code, no database. Routes (status codes, login, ownership): `api/internal/handler/handler_test.go`, against the real test database.
- Keep them simple: stdlib `testing` only, table tests for several cases.
- Run `make test` and `make vet` before saying the work is done, and curl the running stack. See `docs/EDD.md`, Testing. The UI has no test setup yet.
