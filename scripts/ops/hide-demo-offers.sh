#!/usr/bin/env bash
# Pause the offers of the demonstration businesses: published listings of a business whose name ends in "(démo)" and
# that has no active owner, admin or manager. Nothing is deleted; the search index follows within seconds.
#
#   scripts/ops/hide-demo-offers.sh                 # count only, changes nothing
#   scripts/ops/hide-demo-offers.sh --apply         # verified backup, pause, keep the list of paused ids
#   scripts/ops/hide-demo-offers.sh --restore FILE  # publish again exactly the ids of that list
set -euo pipefail

CONTAINER="${PG_CONTAINER:-trezutil-postgres-1}"
BACKUP_DIR="${BACKUP_DIR:-./backups}"
sql() { docker exec -i "$CONTAINER" sh -c 'psql -v ON_ERROR_STOP=1 -U "$POSTGRES_USER" -d "$POSTGRES_DB" -qAt'; }

DEMO="l.organization_id IN (SELECT o.id FROM organizations o WHERE o.display_name LIKE '%(démo)'
  AND NOT EXISTS (SELECT 1 FROM organization_members m WHERE m.organization_id = o.id AND m.status = 'active' AND m.membership_role IN ('owner', 'admin', 'manager')))"

case "${1:-}" in
  "")
    echo "SELECT 'would pause: ' || count(*) FROM listings l WHERE l.status = 'published' AND $DEMO;
          SELECT 'would stay published: ' || count(*) FROM listings l WHERE l.status = 'published' AND NOT ($DEMO);" | sql
    ;;
  --apply)
    BACKUP_DIR="$BACKUP_DIR" "$(dirname "$0")/backup.sh"
    list="$BACKUP_DIR/demo-offers-paused-$(date -u +%Y%m%dT%H%M%SZ).txt"
    echo "UPDATE listings l SET status = 'paused', updated_at = NOW() WHERE l.status = 'published' AND $DEMO RETURNING l.id;" | sql >"$list"
    echo "paused: $(wc -l <"$list") (list: $list)"
    ;;
  --restore)
    [ -s "${2:-}" ] || { echo "give the list written by --apply" >&2; exit 1; }
    ids=$(grep -E '^[0-9a-f-]{36}$' "$2" | sed "s/.*/'&'/" | paste -sd, -)
    echo "WITH done AS (UPDATE listings SET status = 'published', updated_at = NOW() WHERE status = 'paused' AND id IN ($ids) RETURNING 1)
          SELECT 'published again: ' || count(*) FROM done;" | sql
    ;;
  *) echo "unknown option $1" >&2; exit 1 ;;
esac
