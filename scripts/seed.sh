#!/usr/bin/env bash
# Seeds sample laundromats and machines for one user, through the API.
# Usage: scripts/seed.sh you@gmail.com [base_url]     (or: make seed EMAIL=you@gmail.com)
#
# - Use the email you sign in with: the data is owned by that user, so only they see it.
# - Safe to run again: a laundromat or machine that already exists (same name) is reused, and the
#   statuses and settings below are only applied to what this run creates. A laundromat that has no
#   usage history yet gets some (random cycles over the last 7 days), written straight to the DB.
# - How it logs in: it creates the user if needed and a 10 minute session straight in the DB
#   (needs the stack up: `make up`), uses that token for the API calls, and deletes it when done.
set -euo pipefail
cd "$(dirname "$0")/.."

EMAIL="${1:?usage: scripts/seed.sh you@gmail.com [base_url]}"
API="${2:-http://localhost:8080}"
[[ "$EMAIL" =~ ^[A-Za-z0-9._+-]+@[A-Za-z0-9.-]+$ ]] || { echo "invalid email: $EMAIL" >&2; exit 1; }

# ---- login ----

db_sql() { docker compose exec -T db psql -U washer -d washer -qtAX -c "$1"; }

TOKEN="seed-$(cat /proc/sys/kernel/random/uuid)"
cleanup() { db_sql "DELETE FROM sessions WHERE token = '$TOKEN'" >/dev/null || true; }
trap cleanup EXIT

db_sql "INSERT INTO users (email, name, created_at) VALUES ('$EMAIL', split_part('$EMAIL', '@', 1), now()) ON CONFLICT (email) DO NOTHING;
        INSERT INTO sessions (token, user_id, expires_at) SELECT '$TOKEN', id, now() + interval '10 minutes' FROM users WHERE email = '$EMAIL';"

# ---- helpers ----

call() { curl -sf -H "Authorization: Bearer $TOKEN" -H 'Content-Type: application/json' "$@"; }

# first "id" of a JSON object in $1 whose "name" is $2 (the API lists objects as {"id":1,...,"name":"X",...})
find_id() { grep -o "\"id\":[0-9]*,[^{}]*\"name\":\"$2\"" <<<"$1" | head -1 | sed -E 's/^"id":([0-9]+),.*/\1/' || true; }
# "id" of a freshly created object: {"id":7,...}
created_id() { sed -E 's/^\{"id":([0-9]+),.*/\1/'; }

# laundromat_id NAME ADDRESS CITY CYCLE_SECONDS PRICE_CENTS: prints the id, creating the laundromat if it does not exist yet
laundromat_id() {
  local id
  id=$(find_id "$(call "$API/laundromats")" "$1")
  if [[ -z $id ]]; then
    id=$(call -X POST "$API/laundromats" \
      -d "{\"name\":\"$1\",\"address\":\"$2\",\"city\":\"$3\",\"cycle_seconds\":$4,\"price_cents\":$5}" | created_id)
  fi
  echo "$id"
}

# add_machine LAUNDROMAT_ID "name:type:capacity_kg[:status]": creates the machine unless it exists.
# A status other than available is set only on creation. Statuses set this way never auto-release
# (like any manual status change); scan a machine's QR code to see a real cycle.
add_machine() {
  local laundromat=$1 name type kg status id
  IFS=: read -r name type kg status <<<"$2"
  id=$(find_id "$(call "$API/laundromats/$laundromat/machines")" "$name")
  [[ -z $id ]] || return 0
  id=$(call -X POST "$API/laundromats/$laundromat/machines" -d "{\"name\":\"$name\",\"type\":\"$type\",\"capacity_kg\":$kg}" | created_id)
  if [[ -n $status ]]; then
    call -X PATCH "$API/machines/$id/status" -d "{\"status\":\"$status\"}" >/dev/null
  fi
}

# add_history LAUNDROMAT_ID: 6 random past cycles per machine, unless the laundromat already has history.
# (Real usages are only created by a QR scan, which is always "now", so the past is written to the DB.)
add_history() {
  db_sql "INSERT INTO usages (machine_id, laundromat_id, started_at, duration_seconds, price_cents)
          SELECT m.id, l.id, now() - random() * interval '7 days', l.cycle_seconds, l.price_cents
          FROM machines m JOIN laundromats l ON l.id = m.laundromat_id, generate_series(1, 6)
          WHERE l.id = $1 AND NOT EXISTS (SELECT 1 FROM usages WHERE laundromat_id = l.id)"
}

# seed NAME ADDRESS CITY CYCLE_SECONDS PRICE_CENTS MACHINE...
seed() {
  local name=$1 city=$3 laundromat machine
  laundromat=$(laundromat_id "$1" "$2" "$3" "$4" "$5")
  shift 5
  for machine in "$@"; do add_machine "$laundromat" "$machine"; done
  add_history "$laundromat"
  echo "  $name ($city): $# machines"
}

# ---- data ----

echo "Seeding $API for $EMAIL"

seed "Laverie Bastille" "12 Rue de la Roquette" "Paris" 2700 450 \
  "Washer 1:washer:8" "Washer 2:washer:10:in_use" "Washer 3:washer:14" "Washer 4:washer:18" \
  "Dryer 1:dryer:10:out_of_service" "Dryer 2:dryer:14" "Dryer 3:dryer:14:in_use"

seed "Lavomatic Vieux-Port" "5 Quai du Port" "Marseille" 2400 400 \
  "Washer 1:washer:7" "Washer 2:washer:12:in_use" "Washer 3:washer:12" \
  "Dryer 1:dryer:12" "Dryer 2:dryer:16:out_of_service"

seed "Laverie Part-Dieu" "88 Cours Lafayette" "Lyon" 3000 500 \
  "Washer 1:washer:9" "Washer 2:washer:9:in_use" "Washer 3:washer:16" "Dryer 1:dryer:9:in_use" "Dryer 2:dryer:9"

# short cycle (20 s) so you can scan a QR code and watch the machine free itself
seed "Bulle Express" "3 Place du Capitole" "Toulouse" 20 350 \
  "Washer 1:washer:8" "Washer 2:washer:8" "Washer 3:washer:11:out_of_service" "Dryer 1:dryer:11" "Dryer 2:dryer:11"

seed "Eco Lavage Chartrons" "41 Cours du Chapeau Rouge" "Bordeaux" 3600 600 \
  "Washer 1:washer:7" "Washer 2:washer:10:in_use" "Washer 3:washer:14" "Washer 4:washer:20" "Dryer 1:dryer:12"

echo "Done. Sign in as $EMAIL to see it."
