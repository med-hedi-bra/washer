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

## "Your machine is done" notifications
Customers tap "Notify me" on the scan page (Web Push). Generate a key pair once and put it in `.env`:

    docker compose run --rm ui npx --yes web-push generate-vapid-keys

    VAPID_PUBLIC_KEY=...
    VAPID_PRIVATE_KEY=...
    VAPID_SUBJECT=you@example.com     # contact given to the push services; use a real one

Then `make up`. On the PC it works at `http://localhost:5173/?scan=<machine id>`.

A phone needs HTTPS. To try it, open two tunnels with [cloudflared](https://developers.cloudflare.com/cloudflare-one/connections/connect-networks/downloads/) (the UI cannot call an HTTP API from an HTTPS page):

    cloudflared tunnel --url http://localhost:5173     # UI
    cloudflared tunnel --url http://localhost:8080     # API, in another terminal
    PUBLIC_URL=https://<ui tunnel> VITE_API_URL=https://<api tunnel> docker compose up -d api ui

Stop the tunnels afterwards: they expose your dev API to the internet. On iPhone, the page must first be added to the home screen (Share > Add to Home Screen).

### SMS
Customers can choose SMS instead. It uses [Twilio](https://www.twilio.com) (paid per message); add to `.env`, then `make up`:

    TWILIO_ACCOUNT_SID=...
    TWILIO_AUTH_TOKEN=...
    TWILIO_FROM=+1...

To try it for free, set only `SMS_LOG_ONLY=true`: the message shows up in `make logs`. Limits: 3 SMS a day per number, 100 in total.

## Endpoints
All except `/auth/google`, `/auth/register`, `/auth/login`, `/auth/forgot-password`, `/auth/reset-password`, `/machines/{id}/start`, `/machines/{id}/qr.png`, `/machines/{id}/status` (GET), `/machines/{id}/push`, `/machines/{id}/sms`, `/notification-options`, `/healthz` and `/docs` need `Authorization: Bearer <token>` (from `/auth/google`, `/auth/register` or `/auth/login`).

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
    POST   /machines/{id}/start         QR scan: available -> in_use, auto-free after the laundromat's cycle
    GET    /machines/{id}/status        public: name, status, seconds left (scan page countdown)
    GET    /notification-options        public: {push_key, sms}
    POST   /machines/{id}/sms           public: {phone}  text me when the cycle ends
    POST   /machines/{id}/push          public: {endpoint,p256dh,auth}  notify me when the cycle ends
    GET    /machines/{id}/qr.png        QR code (phones need PUBLIC_URL=http://<LAN-IP>:5173)
    GET    /healthz
    GET    /docs          Swagger UI (spec at /openapi.yaml)

Design: `docs/PRD.md`, `docs/EDD.md`. Dashboard metrics: `docs/STATS.md`. Run the API tests with `make test`.
