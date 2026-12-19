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
    make down     # stop (make reset also wipes the DB)

## Endpoints
    POST   /laundromats                      {name,address,city}
    GET    /laundromats | /laundromats/{id}
    POST   /laundromats/{id}/machines        {name,type: washer|dryer,capacity_kg?}
    GET    /laundromats/{id}/machines?status=available|in_use|out_of_service
    GET    /machines/{id}
    PATCH  /machines/{id}/status        {status}
    GET    /healthz
    GET    /docs          Swagger UI (spec at /openapi.yaml)

Design: `docs/PRD.md`, `docs/EDD.md`. Note: automated tests are not written yet (TODO, see EDD).
