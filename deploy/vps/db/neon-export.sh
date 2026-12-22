#!/usr/bin/env bash
# Gets the data out of Neon. Neon refuses connections while the monthly compute
# quota is used up, so a timer runs this every hour until one dump succeeds.
# It only reads from Neon. Remove it after the move.
set -euo pipefail
umask 077

# The overrides are for testing the script against another database.
vps=/opt/sela-server/deploy/vps
dir=${EXPORT_DIR:-$vps/backups}
# A copy of .env.vps from before the move, so it still points at Neon.
env=${EXPORT_ENV:-/opt/sela-db/neon.env}
net=${EXPORT_NETWORK:-bridge}

if compgen -G "$dir/neon-export-*.dump" >/dev/null; then
  echo "already exported"
  exit 0
fi

stamp=$(date -u +%Y%m%dT%H%M%SZ)
part=neon-export-$stamp.part
trap 'rm -f "$dir/$part"' EXIT

timeout 900 docker run --rm --pull never \
  --network "$net" \
  --env-file "$env" \
  -e PGCONNECT_TIMEOUT=20 \
  -v "$dir:/backups" \
  postgres:17-alpine \
  sh -c 'pg_dump "$DATABASE_URL_UNPOOLED" -Fc -f "/backups/$0" && pg_restore -l "/backups/$0" >/dev/null' "$part"

chmod 600 "$dir/$part" # pg_dump in the container ignores our umask
mv "$dir/$part" "$dir/neon-export-$stamp.dump"
echo "exported neon-export-$stamp.dump"
