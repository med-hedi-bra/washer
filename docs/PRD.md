# Washer: PRD (product requirements)

## Context
Laundromat (laverie) owners need a small backend to register their laundromats, register the washers/dryers in each laundromat, and see each machine's status. The repo is split into `api/` (Go backend) and `ui/` (React frontend). Everything runs in Docker. This document is the PRD (what); see `EDD.md` for the engineering design (how).

---

## Problem
Operators have no single place to see which machines in which laundromat are free, running, or broken.

## Goals
- Add a laundromat.
- Add a machine to a laundromat.
- Read a machine's status, and update it.
- List laundromats and a laundromat's machines (with status).

## Non-goals (v1)
Roles/permissions, payments (the price is informational), reservations, real IoT/hardware integration, multi-tenant, pagination, status history.

## Users
Admins sign in with Google or with an email and password to manage laundromats and machines. Customers scan a QR code and start a machine without an account.

## Functional requirements
| ID | Requirement |
|----|-------------|
| F1 | Create a laundromat (name, address, city) |
| F2 | List laundromats / get one laundromat |
| F3 | Create a machine in a laundromat (name, type `washer`/`dryer`, optional capacity_kg) |
| F4 | List machines of a laundromat, optional `?status=` filter |
| F5 | Get one machine incl. current status |
| F6 | Update machine status: `available`, `in_use`, `out_of_service` |
| F7 | `GET /healthz` checks the API and DB |
| F8 | Edit a machine (name, type, capacity_kg); status stays changeable only via F6 |
| F9 | QR code per machine; scanning it starts the machine (`available` -> `in_use`). The code holds a secret token, so the machine id alone cannot start it. The token expires after 90 days; the owner then prints a new code |
| F10 | A started machine returns to `available` automatically after its laundromat's cycle length (F14) |
| F11 | Sign in with Google; all management endpoints require login (QR start, scan page status and health stay public; the QR image is for the owner only) |
| F12 | A laundromat belongs to the user who created it; each user sees and edits only their own laundromats and machines |
| F13 | Edit and delete a laundromat (deleting also removes its machines and usage history) |
| F14 | Per-laundromat settings: cycle length (seconds) and price per cycle |
| F15 | Usage history: every cycle started by a QR scan is recorded (machine, time, duration, price); the dashboard shows the last 24 h totals and the latest cycles |
| F16 | Light and dark theme (follows the system by default, switchable, remembered) |
| F17 | The scan page shows the machine name, a live countdown while it runs, and a "done" message when the cycle ends (while the page is open) |
| F18 | Sign up and sign in with email and password |
| F19 | Reset a forgotten password through an emailed link (1 hour, single use) |
| F20 | Dashboard organised as Overview (key figures, cycles per hour, recent activity, live machine status), Machines (search and filter), History and Settings pages, usable on a phone |
| F21 | Print a machine's QR code as a label |
| F22 | Dashboard over all the user's laundromats: cycles, estimated revenue, machine status, per day and per laundromat (definitions in `STATS.md`) |

## Non-functional
- Go stdlib `net/http` only for routing (no gorilla/mux/chi).
- PostgreSQL storage.
- JSON in/out, consistent error shape `{"error":"..."}`.
- Input validation, proper status codes (201, 400, 404, 409, 422).
- p95 < 100 ms at small scale; graceful shutdown.

## Success criteria
All endpoints work end-to-end against a real Postgres. `docker compose up` gives a running API.

> **TODO:** automated tests are deferred; implement them later (see `EDD.md` > Testing).
