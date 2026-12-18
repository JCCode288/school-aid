#!/usr/bin/env sh
# Development tasks for macOS and Linux; the same tasks as scripts/dev.ps1, plus e2e and drill.
#
#   setup    first time: .env with random passwords, a development master key, web packages
#   up       start the database and the file storage in Docker
#   migrate  apply the database scripts
#   seed     fill the empty database with mock data (two schools)
#   reset    remove the database and files, then up, migrate and seed again
#   server   run the Go server on this machine (http://localhost:8080)
#   web      run the web app on this machine (http://localhost:5173)
#   dev      up + migrate, then the server in the background and the web app here
#   spec     regenerate api/openapi.json and the app's API types
#   test     server and app tests (needs the database up)
#   check    format, vet, build both, and check the spec is current
#   stack    build the images and run them like the school server, over http
#   e2e      Playwright tests against the running stack (start it with: stack, then seed)
#   drill    dump the database, restore it to a scratch database and compare row counts
#   down     stop the containers (data is kept)
#   psql     open psql on the development database
set -eu
ROOT=$(cd "$(dirname "$0")/.." && pwd)
COMPOSE="docker compose -f $ROOT/compose.yaml"
TASK=${1:-help}
[ $# -gt 0 ] && shift

load_env() {
  [ -f "$ROOT/.env" ] || { echo ".env is missing: run scripts/dev.sh setup" >&2; exit 1; }
  set -a; . "$ROOT/.env"; set +a
  export AID_DATABASE_URL="postgres://aid_server:${AID_SERVER_DB_PASSWORD}@localhost:${AID_DB_PORT:-5432}/aid?sslmode=disable"
  export AID_OWNER_DATABASE_URL="postgres://aid_owner:${AID_OWNER_DB_PASSWORD}@localhost:${AID_DB_PORT:-5432}/aid?sslmode=disable"
  export AID_S3_ENDPOINT="http://localhost:${AID_S3_PORT:-8333}"
  export AID_MASTER_KEY_FILE="$ROOT/secrets/master.key"
  [ -f "$ROOT/deploy/tiles/area.pmtiles" ] && export AID_TILES_DIR="$ROOT/deploy/tiles"
  return 0
}
secret() { head -c 24 /dev/urandom | base64 | tr -d '+/=' | cut -c1-32; }
server() { (cd "$ROOT/server" && go run ./cmd/server "$@"); }
need() { command -v "$1" >/dev/null 2>&1 || { echo "$1 is not installed" >&2; exit 1; }; }
wait_db() {
  i=0
  until [ "$($COMPOSE ps -q db | xargs -r docker inspect --format '{{.State.Health.Status}}' 2>/dev/null)" = healthy ]; do
    i=$((i+1)); [ $i -gt 60 ] && { echo "the database did not become ready" >&2; exit 1; }; sleep 1
  done
}
psql_owner() { $COMPOSE exec -T -e PGPASSWORD="$AID_OWNER_DB_PASSWORD" db psql -U aid_owner "$@"; }

case "$TASK" in
  setup)
    need go; need node; need npm; need docker
    if [ ! -f "$ROOT/.env" ]; then
      cp "$ROOT/.env.example" "$ROOT/.env"
      for k in AID_OWNER_DB_PASSWORD AID_SERVER_DB_PASSWORD AID_S3_ACCESS_KEY AID_S3_SECRET_KEY; do
        sed -i.bak "s|^$k=.*|$k=$(secret)|" "$ROOT/.env"
      done
      rm -f "$ROOT/.env.bak"; echo ".env written with random passwords"
    fi
    if [ ! -f "$ROOT/secrets/master.key" ]; then
      mkdir -p "$ROOT/secrets"; server key new > "$ROOT/secrets/master.key"
      chmod 600 "$ROOT/secrets/master.key"
      echo "development master key written to secrets/master.key (never commit it)"
    fi
    (cd "$ROOT/web" && npm install --no-audit --no-fund) ;;
  up) load_env; $COMPOSE up -d db files; wait_db ;;
  migrate) load_env; server migrate ;;
  seed) load_env; server seed "$@" ;;
  reset) load_env; $COMPOSE down -v; $COMPOSE up -d db files; wait_db; server migrate; server seed ;;
  server) load_env; server serve ;;
  web) cd "$ROOT/web" && npm run dev ;;
  dev)
    load_env; $COMPOSE up -d db files; wait_db; server migrate
    (cd "$ROOT/server" && go run ./cmd/server serve) &
    api=$!
    trap 'kill $api 2>/dev/null || true' EXIT INT TERM
    cd "$ROOT/web" && npm run dev ;;
  spec) load_env; server spec; (cd "$ROOT/web" && npm run gen) ;;
  test) load_env; export AID_TEST_OWNER_URL="$AID_OWNER_DATABASE_URL"; (cd "$ROOT/server" && go test ./...); (cd "$ROOT/web" && npm test) ;;
  check)
    load_env
    out=$(gofmt -l "$ROOT/server"); [ -z "$out" ] || { echo "not formatted with gofmt:"; echo "$out"; exit 1; }
    (cd "$ROOT/server" && go vet ./... && go run ./cmd/server spec --check); (cd "$ROOT/web" && npm run build) ;;
  stack) load_env; $COMPOSE --profile stack up -d --build
    echo "running on http://localhost:${AID_HTTP_PORT:-8080}. Mock data: docker compose run --rm server seed" ;;
  e2e)
    load_env
    cd "$ROOT/web"
    npx playwright install --with-deps chromium
    E2E_BASE_URL="${E2E_BASE_URL:-http://localhost:${AID_HTTP_PORT:-8080}}" npx playwright test "$@" ;;
  drill)
    load_env
    $COMPOSE exec -T -e PGPASSWORD="$AID_OWNER_DB_PASSWORD" db sh -c \
      'pg_dump -U aid_owner --format=custom --file=/tmp/aid.dump aid && dropdb -U aid_owner --if-exists aid_restore && createdb -U aid_owner aid_restore && pg_restore -U aid_owner --no-owner --role=aid_owner -d aid_restore /tmp/aid.dump'
    counts="select 'application', count(*) from application union all select 'document', count(*) from document union all select 'event', count(*) from application_event union all select 'nik_enc', count(nik_enc) from application union all select 'keys', count(*) from encryption_key"
    live=$(psql_owner -d aid -t -A -c "$counts"); copy=$(psql_owner -d aid_restore -t -A -c "$counts")
    $COMPOSE exec -T -e PGPASSWORD="$AID_OWNER_DB_PASSWORD" db sh -c 'dropdb -U aid_owner aid_restore; rm -f /tmp/aid.dump'
    if [ "$live" = "$copy" ]; then echo "restore matches:"; echo "$live"; else echo "restore differs" >&2; echo "live:"; echo "$live"; echo "copy:"; echo "$copy"; exit 1; fi ;;
  down) $COMPOSE --profile stack --profile school down ;;
  psql) load_env; $COMPOSE exec db psql -U aid_owner -d aid ;;
  *) sed -n '2,20p' "$0" ;;
esac
