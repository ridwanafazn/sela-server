#!/usr/bin/env bash
# Daily dump of the VPS database, kept 14 days. It sits on the same disk as the
# database, so copy dumps off the VPS as well.
set -euo pipefail
exec </dev/null
umask 077

dir=/opt/sela-server/deploy/vps/backups
pg=sela-db-postgres-1
out=$dir/daily-$(date -u +%Y%m%dT%H%M%SZ).dump
trap 'rm -f "$out.part"' EXIT

docker exec "$pg" pg_dump -U postgres -d sela -Fc >"$out.part"
docker exec -i "$pg" pg_restore -l <"$out.part" >/dev/null
mv "$out.part" "$out"
find "$dir" -name 'daily-*.dump' -mtime +14 -delete
echo "backup written: $out"
