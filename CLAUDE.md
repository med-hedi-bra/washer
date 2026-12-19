# CLAUDE.md

Washer: laundromat management API (laundromats, machines, machine status). Learning project: prefer simple, readable code over abstraction.

## Layout
- `api/`: Go backend (module `washer-api`). `ui/`: React + Vite frontend (plain JS, no router/state library): `src/api.js` (fetch wrapper), `src/App.jsx` (all components), `src/styles.css`.
- `docs/PRD.md` (what), `docs/EDD.md` (how). Keep them in sync when behavior changes.
- `api/cmd/api/main.go`: wiring (config, DB open with retry, server, graceful shutdown).
- `api/internal/model`: structs, GORM tags, validation. No HTTP or DB calls.
- `api/internal/repository`: GORM queries (`repository.DB`). Maps DB errors to `ErrNotFound` / `ErrDuplicate`. No HTTP.
- `api/internal/handler`: routes, JSON, status codes, middleware. Uses `*repository.DB` directly (no interface). No GORM or SQL here.
- `api/internal/docs`: embedded `openapi.yaml` + Swagger UI (`/docs`).

## Rules
- Routing is stdlib `net/http` only (Go 1.22+ `"GET /laundromats/{id}"` patterns). No gorilla/mux/chi/gin.
- DB access goes through GORM in `repository`. Schema comes from model structs via `AutoMigrate` (no SQL migration files).
- Errors: JSON `{"error":"..."}`; 400 bad id/JSON, 404 not found, 409 duplicate, 422 validation.
- Machine statuses: `available`, `in_use`, `out_of_service` (changed via `PATCH /machines/{id}/status`, `POST /machines/{id}/start` (QR scan: `available` -> `in_use`), and the auto-release job in `main.go` (`in_use` -> `available` after `CYCLE_SECONDS`)).
- When adding or changing an endpoint, update `api/internal/docs/openapi.yaml` by hand and `docs/EDD.md`.

## Running (everything in Docker, nothing runs locally)
- `make up` / `make down` / `make reset` (wipes DB) / `make logs` / `make vet` (needs `make`; otherwise use the `docker compose` commands in the Makefile).
- UI at http://localhost:5173 (Vite dev server in Docker, live reload). It calls `/api/...`, which Vite proxies to `api:8080` with the `/api` prefix stripped (`ui/vite.config.js`), so the Go API needs no CORS.
- pgAdmin at http://localhost:5050 to inspect the DB (no login in dev; the `washer (docker)` server is preconfigured from `pgadmin/servers.json`, password `washer`).
- API at http://localhost:8080, Swagger UI at http://localhost:8080/docs.
- If an endpoint or JSON field changes, update `ui/src/api.js` / `App.jsx` too.

## Tests
No automated tests yet, on purpose. They are a TODO in `docs/EDD.md`. Do not add tests unless asked. Verify changes with `make vet` and curl against the running stack.
