#!/usr/bin/env bash
# Create the platform delivery zones (the ones every seller without its own zones uses).
#
#   seed-delivery-zones.sh USD "Gombe=5" "Limete=7" "Ngaliema=6.5"
#
# The first argument is the currency of the fees (a seller's goods and its delivery fee must share one currency), the
# others are Name=fee in that currency's major unit. A zone that already exists (same name, platform scope) is
# updated, never duplicated. The fees are the owner's decision: nothing is invented here.
set -euo pipefail

cd "$(dirname "$0")/../.."
ENV_FILE="${ENV_FILE:-deployments/docker/app.env}"
get() { grep -E "^$1=" "$ENV_FILE" | tail -1 | cut -d= -f2- || true; }
currency="${1:-}"; shift || true
[ "${#currency}" = 3 ] && [ "$#" -ge 1 ] || { echo "usage: $0 USD|CDF \"Zone=fee\" ..." >&2; exit 2; }
currency="$(printf '%s' "$currency" | tr a-z A-Z)"

sql="BEGIN;"
n=0
for pair in "$@"; do
  name="${pair%%=*}"; fee="${pair#*=}"
  [[ "$name" != "$pair" && "$fee" =~ ^[0-9]+([.][0-9]{1,2})?$ ]] || { echo "ERROR: '$pair' is not Name=fee" >&2; exit 2; }
  name="${name//\'/\'\'}"
  n=$((n + 1))
  minor="$(awk -v f="$fee" 'BEGIN { printf "%d", f * 100 + 0.5 }')"
  sql+=" UPDATE delivery_zones SET fee_minor=$minor, currency='$currency', active=true WHERE organization_id IS NULL AND name='$name';"
  sql+=" INSERT INTO delivery_zones (id, organization_id, name, fee_minor, currency, active, sort) SELECT gen_random_uuid()::text, NULL, '$name', $minor, '$currency', true, $n WHERE NOT EXISTS (SELECT 1 FROM delivery_zones WHERE organization_id IS NULL AND name='$name');"
done
sql+=" COMMIT; SELECT name, fee_minor, currency, active FROM delivery_zones WHERE organization_id IS NULL ORDER BY sort, name;"
printf '%s\n' "$sql" | docker exec -i "${PG_CONTAINER:-trezutil-postgres-1}" psql -U "$(get POSTGRES_USER)" -d "$(get POSTGRES_DB)" -v ON_ERROR_STOP=1 -tA -F ' | '
