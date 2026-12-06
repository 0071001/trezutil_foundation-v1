#!/usr/bin/env bash
# Turn the delivery engine on: make sure app.env holds a handover-code secret, and recreate the two services that use it.
#
#   enable-delivery.sh            adds HANDOVER_CODE_SECRET (32 random bytes) when missing, keeps an existing one
#
# The secret derives the 4-digit handover codes (HMAC); changing it later would change every code still to be given,
# so an existing secret is never replaced. A copy of app.env is kept first. Run it after the new images are deployed
# (deploy.sh), from the VPS:  bash trezutil/scripts/ops/enable-delivery.sh
set -euo pipefail

cd "$(dirname "$0")/../.."
ENV_FILE="${ENV_FILE:-deployments/docker/app.env}"
COMPOSE=(docker compose -p trezutil -f deployments/docker/docker-compose.app.yml -f deployments/docker/docker-compose.vps.yml --env-file "$ENV_FILE")
[ -f "$ENV_FILE" ] || { echo "ERROR: $ENV_FILE is missing" >&2; exit 1; }

current="$(grep -E '^HANDOVER_CODE_SECRET=' "$ENV_FILE" | tail -1 | cut -d= -f2- || true)"
if [ "${#current}" -ge 16 ]; then
  echo "== HANDOVER_CODE_SECRET is already set (kept)"
else
  cp "$ENV_FILE" "$ENV_FILE.bak-delivery-$(date +%Y%m%d%H%M%S)"
  secret="$(head -c 32 /dev/urandom | od -An -tx1 | tr -d ' \n')"
  sed -i '/^HANDOVER_CODE_SECRET=/d' "$ENV_FILE"
  printf 'HANDOVER_CODE_SECRET=%s\n' "$secret" >> "$ENV_FILE"
  echo "== HANDOVER_CODE_SECRET created (a copy of the previous app.env was kept)"
fi
grep -q '^DELIVERY_COMMISSION_BPS=' "$ENV_FILE" || printf 'DELIVERY_COMMISSION_BPS=1000\n' >> "$ENV_FILE"

"${COMPOSE[@]}" config -q
"${COMPOSE[@]}" up -d --no-deps order-service conversation-service
sleep 8
for s in order-service conversation-service; do
  if docker logs --since 1m "trezutil-$s-1" 2>&1 | grep -q 'delivery engine is off'; then echo "ERROR: $s still has the delivery engine off" >&2; exit 1; fi
done
curl -fsS -o /dev/null http://127.0.0.1:18080/readyz && echo "== Delivery engine on. Add the delivery zones: /admin/delivery, or seed-delivery-zones.sh"
