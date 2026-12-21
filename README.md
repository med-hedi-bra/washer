# washer

Laundromat management: laundromats, machines, machine status.

```
api/   Go (net/http) + GORM + PostgreSQL backend
ui/    React (Vite) frontend
docs/  PRD + EDD
```

Everything runs in Docker; no local Go or Postgres needed.

## Run
    make up       # db + api + ui
                  #   UI  -> http://localhost:5173
                  #   API -> http://localhost:8080  (Swagger: /docs)
                  #   pgAdmin -> http://localhost:5050  (DB password: washer)
    make logs
    make seed EMAIL=you@gmail.com   # 5 sample laundromats + 27 machines owned by that user (safe to run again)
    make down     # stop (make reset also wipes the DB)

## Google login
Put your OAuth Web client ID in a `.env` file next to `docker-compose.yml` (see `docs/EDD.md`, "Google login flow"):

    GOOGLE_CLIENT_ID=1234-abc.apps.googleusercontent.com

## Endpoints
All except `/auth/google`, `/machines/{id}/start`, `/machines/{id}/qr.png`, `/healthz` and `/docs` need `Authorization: Bearer <token>` (from `POST /auth/google`).

    POST   /auth/google                      {credential}  Google ID token -> {token,user}
    POST   /auth/logout
    POST   /laundromats                      {name,address,city,cycle_seconds?,price_cents?}
    GET    /laundromats | /laundromats/{id}
    PUT    /laundromats/{id}                 {name,address,city,cycle_seconds,price_cents}
    DELETE /laundromats/{id}                 also deletes its machines and history
    GET    /laundromats/{id}/usages          usage history (24 h totals + latest 100 cycles)
    POST   /laundromats/{id}/machines        {name,type: washer|dryer,capacity_kg?}
    GET    /laundromats/{id}/machines?status=available|in_use|out_of_service
    GET    /machines/{id}
    PATCH  /machines/{id}/status        {status}
    PUT    /machines/{id}               {name,type,capacity_kg?}
    POST   /machines/{id}/start         QR scan: available -> in_use, auto-free after the laundromat's cycle
    GET    /machines/{id}/status        public: name, status, seconds left (scan page countdown)
    GET    /machines/{id}/qr.png        QR code (phones need PUBLIC_URL=http://<LAN-IP>:5173)
    GET    /healthz
    GET    /docs          Swagger UI (spec at /openapi.yaml)

Design: `docs/PRD.md`, `docs/EDD.md`. Note: automated tests are not written yet (TODO, see EDD).
