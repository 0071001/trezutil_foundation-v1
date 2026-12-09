#!/usr/bin/env bash
# The security regression suite that needs no database: runs on a laptop or in CI in about a minute.
# Scenarios and the tests that prove them: docs/security/SECURITY_TEST_REPORT.md.
# Add -tags/integration packages separately (they need PostgreSQL: TREZUTIL_TEST_PG_PORT).
set -euo pipefail
cd "$(dirname "$0")/../.."
go test -count=1 \
  ./internal/gateway/ \
  ./packages/auth/ \
  ./packages/common/ \
  ./internal/application/botguard/ \
  ./internal/application/identity/ \
  ./internal/application/payment/ \
  ./internal/domain/ \
  ./internal/infrastructure/whatsapp/ \
  ./internal/infrastructure/payment/... \
  ./internal/api/ \
  ./infrastructure/prometheus/ \
  ./api/openapi/
echo "security regression tests passed"
