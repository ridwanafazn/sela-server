#!/usr/bin/env bash
set -euo pipefail

# Run from the repository root:
#   ./deploy/vps/backup.sh
#
# Uses the official postgres image only for pg_dump; the database itself stays
# on Neon. Keep the backups directory off the VPS or copy it to object storage.

cd "$(dirname "$0")"
mkdir -p backups

if [[ ! -f .env.vps ]]; then
  echo "deploy/vps/.env.vps is missing" >&2
  exit 1
fi

stamp="$(date -u +%Y%m%dT%H%M%SZ)"
docker run --rm \
  --env-file .env.vps \
  -v "$PWD/backups:/backups" \
  postgres:17-alpine \
  sh -c 'pg_dump "$DATABASE_URL_UNPOOLED" -Fc -f "/backups/sela-$0.dump"' "$stamp"

echo "backup written: deploy/vps/backups/sela-$stamp.dump"
