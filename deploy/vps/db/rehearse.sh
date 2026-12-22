#!/usr/bin/env bash
# Restores a dump into a throwaway database, migrates it, and starts the API
# against it (no worker, no scheduler, no published port). Cleans up after.
#   rehearse.sh /opt/sela-server/deploy/vps/backups/<file>.dump
set -euo pipefail
exec </dev/null

dump=$1
env=/opt/sela-server/deploy/vps/.env.vps
pg=sela-db-postgres-1
db=sela_rehearsal
api=sela-rehearsal-api
. /opt/sela-db/.env

psql_() { docker exec "$pg" psql -v ON_ERROR_STOP=1 -U "$1" -d "$2" -Atc "$3"; }
cleanup() {
  docker rm -f "$api" >/dev/null 2>&1 || true
  docker exec "$pg" rm -f /tmp/rehearsal.dump || true
  docker exec "$pg" dropdb -U postgres --force --if-exists "$db" || true
}
trap cleanup EXIT
cleanup

psql_ postgres postgres "CREATE DATABASE $db OWNER sela_owner"
psql_ postgres "$db" "CREATE EXTENSION citext; CREATE EXTENSION vector"
docker cp "$dump" "$pg:/tmp/rehearsal.dump"
docker exec -u root "$pg" chmod 644 /tmp/rehearsal.dump
docker exec "$pg" pg_restore --exit-on-error --no-owner --no-acl --no-comments \
  -U sela_owner -d "$db" /tmp/rehearsal.dump
echo "restore ok"
echo "schema before migrate: $(psql_ sela_owner "$db" 'select * from schema_migrations')"

export DATABASE_URL="postgres://sela_owner:$SELA_DB_PASSWORD@sela-postgres:5432/$db?sslmode=disable"
export DATABASE_URL_UNPOOLED=$DATABASE_URL
run=(--network sela-db --env-file "$env" -e DATABASE_URL -e DATABASE_URL_UNPOOLED)

timeout 300 docker run --rm "${run[@]}" \
  --entrypoint /usr/local/bin/sela-migrate sela-server:vps up 2>&1 | tail -3
echo "schema after migrate: $(psql_ sela_owner "$db" 'select * from schema_migrations')"

docker run -d --name "$api" "${run[@]}" sela-server:vps >/dev/null
ready=
for _ in $(seq 1 20); do
  sleep 3
  ready=$(docker exec "$pg" bash -c "exec 3<>/dev/tcp/$api/8080 && printf 'GET /api/v1/health/ready HTTP/1.0\r\nHost: api\r\n\r\n' >&3 && cat <&3" 2>/dev/null) && break
done
echo "--- ready"
echo "$ready" | grep -E '^HTTP|status'
echo "--- api errors"
docker logs "$api" 2>&1 | grep -E '"level":"(ERROR|WARN)"' | tail -5 | cut -c1-300 || true
echo "--- rows"
for t in users journals messages conversations personal_memories insights trackers tracker_events steps; do
  echo "$t $(psql_ sela_owner "$db" "select count(*) from $t")"
done
