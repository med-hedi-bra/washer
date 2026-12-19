#!/usr/bin/env bash
# Seeds sample data through the API. Usage: scripts/seed.sh [base_url]
# Run it once on an empty DB (a second run gets 409 on duplicate machine names).
set -euo pipefail
API="${1:-http://localhost:8080}"

post() { curl -sf -X POST "$API$1" -H 'Content-Type: application/json' -d "$2"; }
# prints the "id" of the JSON response
id() { sed -E 's/.*"id":([0-9]+).*/\1/'; }

laundromat() { post /laundromats "{\"name\":\"$1\",\"address\":\"$2\",\"city\":\"$3\"}" | id; }
machine()    { post "/laundromats/$1/machines" "{\"name\":\"$2\",\"type\":\"$3\",\"capacity_kg\":$4}" | id; }
status()     { curl -sf -X PATCH "$API/machines/$1/status" -H 'Content-Type: application/json' -d "{\"status\":\"$2\"}" >/dev/null; }

L1=$(laundromat "Laverie Bastille" "12 Rue de la Roquette" "Paris")
L2=$(laundromat "Lavomatic Vieux-Port" "5 Quai du Port" "Marseille")
L3=$(laundromat "Laverie Part-Dieu" "88 Cours Lafayette" "Lyon")

machine "$L1" "Washer 1" washer 8  >/dev/null
W2=$(machine "$L1" "Washer 2" washer 10)
machine "$L1" "Washer 3" washer 14 >/dev/null
D1=$(machine "$L1" "Dryer 1" dryer 10)
machine "$L1" "Dryer 2" dryer 14 >/dev/null

machine "$L2" "Washer 1" washer 7  >/dev/null
W2b=$(machine "$L2" "Washer 2" washer 12)
machine "$L2" "Dryer 1" dryer 12 >/dev/null

machine "$L3" "Washer 1" washer 9  >/dev/null
D1c=$(machine "$L3" "Dryer 1" dryer 9)

status "$W2" in_use
status "$D1" out_of_service
status "$W2b" in_use
status "$D1c" in_use

echo "Seeded 3 laundromats and 9 machines."
