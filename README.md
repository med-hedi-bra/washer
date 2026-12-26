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

## Email and password
Sign up, sign in and "Forgot password?" work out of the box. In dev, reset emails are caught by Mailpit: http://localhost:8025. For real emails, add to `.env`:

    SMTP_ADDR=smtp.example.com:587
    SMTP_USER=...
    SMTP_PASSWORD=...
    SMTP_FROM=no-reply@example.com

## Endpoints
All except `/auth/google`, `/auth/register`, `/auth/login`, `/auth/forgot-password`, `/auth/reset-password`, `/machines/{id}/start`, `/machines/{id}/status`, `/healthz` and `/docs` need `Authorization: Bearer <token>` (from `/auth/google`, `/auth/register` or `/auth/login`).

    POST   /auth/google                      {credential}  Google ID token -> {token,user}
    POST   /auth/register                    {email,password} -> {token,user}
    POST   /auth/login                       {email,password} -> {token,user}
    POST   /auth/forgot-password             {email}  emails a reset link
    POST   /auth/reset-password              {token,password}
    POST   /auth/logout
    GET    /stats?days=7&tz=Europe/Paris     dashboard figures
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
    POST   /machines/{id}/start?token=  QR scan: available -> in_use, auto-free after the laundromat's cycle
    GET    /machines/{id}/status        public: name, status, seconds left (scan page countdown)
    GET    /machines/{id}/qr.png        owner only: QR code with the start token, valid 90 days (phones need PUBLIC_URL=http://<LAN-IP>:5173)
    GET    /healthz
    GET    /docs          Swagger UI (spec at /openapi.yaml)

Design: `docs/PRD.md`, `docs/EDD.md`. Dashboard metrics: `docs/STATS.md`. Note: automated tests are not written yet (TODO, see EDD).
