#!/usr/bin/env sh
# Development tasks for macOS and Linux; the same tasks as scripts/dev.ps1.
#   setup up migrate seed reset server web dev spec test check stack down psql
set -eu
ROOT=$(cd "$(dirname "$0")/.." && pwd)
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
wait_db() {
  i=0
  until [ "$(docker inspect --format '{{.State.Health.Status}}' "$(docker compose -f "$ROOT/compose.yaml" ps -q db)")" = healthy ]; do
    i=$((i+1)); [ $i -gt 60 ] && { echo "the database did not become ready" >&2; exit 1; }; sleep 1
  done
}

case "$TASK" in
  setup)
    if [ ! -f "$ROOT/.env" ]; then
      cp "$ROOT/.env.example" "$ROOT/.env"
      for k in AID_OWNER_DB_PASSWORD AID_SERVER_DB_PASSWORD AID_S3_ACCESS_KEY AID_S3_SECRET_KEY; do
        sed -i.bak "s|^$k=.*|$k=$(secret)|" "$ROOT/.env"
      done
      rm -f "$ROOT/.env.bak"; echo ".env written with random passwords"
    fi
    if [ ! -f "$ROOT/secrets/master.key" ]; then
      mkdir -p "$ROOT/secrets"; server key new > "$ROOT/secrets/master.key"
      echo "development master key written to secrets/master.key (never commit it)"
    fi
    (cd "$ROOT/web" && npm install --no-audit --no-fund) ;;
  up) load_env; docker compose -f "$ROOT/compose.yaml" up -d db files; wait_db ;;
  migrate) load_env; server migrate ;;
  seed) load_env; server seed "$@" ;;
  reset) load_env; docker compose -f "$ROOT/compose.yaml" down -v; docker compose -f "$ROOT/compose.yaml" up -d db files; wait_db; server migrate; server seed ;;
  server) load_env; server serve ;;
  web) cd "$ROOT/web" && npm run dev ;;
  dev) load_env; docker compose -f "$ROOT/compose.yaml" up -d db files; wait_db; server migrate; (server serve &) ; cd "$ROOT/web" && npm run dev ;;
  spec) load_env; server spec; (cd "$ROOT/web" && npm run gen) ;;
  test) load_env; export AID_TEST_OWNER_URL="$AID_OWNER_DATABASE_URL"; (cd "$ROOT/server" && go test ./...); (cd "$ROOT/web" && npm test) ;;
  check)
    load_env
    out=$(gofmt -l "$ROOT/server"); [ -z "$out" ] || { echo "not formatted with gofmt:"; echo "$out"; exit 1; }
    (cd "$ROOT/server" && go vet ./... && go run ./cmd/server spec --check); (cd "$ROOT/web" && npm run build) ;;
  stack) load_env; docker compose -f "$ROOT/compose.yaml" --profile stack up -d --build
    echo "running on http://localhost:${AID_HTTP_PORT:-8080}. Mock data: docker compose run --rm server seed" ;;
  down) docker compose -f "$ROOT/compose.yaml" --profile stack --profile school down ;;
  psql) load_env; docker compose -f "$ROOT/compose.yaml" exec db psql -U aid_owner -d aid ;;
  *) sed -n '2,3p' "$0" ;;
esac
