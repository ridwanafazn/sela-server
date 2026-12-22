#!/usr/bin/env bash
# One-off, part of the move from Neon: fills the empty `sela` database from a
# dump, migrates it, and keeps a baseline dump for merging the Neon data later.
#   fill.sh /opt/sela-server/deploy/vps/backups/<file>.dump
set -euo pipefail
exec </dev/null
umask 077

dump=$1
vps=/opt/sela-server/deploy/vps
pg=sela-db-postgres-1
. /opt/sela-db/.env

q() { docker exec "$pg" psql -v ON_ERROR_STOP=1 -U sela_owner -d sela -Atc "$1"; }

tables=$(q "select count(*) from pg_tables where schemaname='public'")
if [ "$tables" != 0 ]; then
  echo "database sela already has $tables tables, not restoring" >&2
  exit 1
fi

docker cp "$dump" "$pg:/tmp/fill.dump"
docker exec -u root "$pg" chmod 644 /tmp/fill.dump
docker exec "$pg" pg_restore --single-transaction --exit-on-error \
  --no-owner --no-acl --no-comments -U sela_owner -d sela /tmp/fill.dump
docker exec -u root "$pg" rm -f /tmp/fill.dump
echo "restore ok"

export DATABASE_URL="postgres://sela_owner:$SELA_DB_PASSWORD@sela-postgres:5432/sela?sslmode=disable"
export DATABASE_URL_UNPOOLED=$DATABASE_URL
timeout 300 docker run --rm --network sela-db --env-file "$vps/.env.vps" \
  -e DATABASE_URL -e DATABASE_URL_UNPOOLED \
  --entrypoint /usr/local/bin/sela-migrate sela-server:vps up 2>&1 | tail -1
echo "schema: $(q 'select * from schema_migrations')"

stamp=$(date -u +%Y%m%dT%H%M%SZ)
docker exec "$pg" pg_dump -U postgres -d sela -Fc >"$vps/backups/baseline-vps-$stamp.dump"
echo "baseline: baseline-vps-$stamp.dump"

echo "--- jobs"
q "select job_type, status, count(*) from scheduled_jobs group by 1,2 order by 1,2" || q "\\d scheduled_jobs"
echo "--- schedules"
q "select * from insight_schedules limit 0" >/dev/null && q "select count(*) from insight_schedules"
