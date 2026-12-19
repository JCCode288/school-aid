#!/bin/sh
# Runs on the school server (the GCP VM) from the repository folder.
# Usage: deploy/deploy.sh <git sha>
# .env and secrets/master.key already exist on the server and are never touched here.
set -eu

sha="${1:?usage: deploy/deploy.sh <git sha>}"
cd "$(dirname "$0")/.."

git fetch --quiet origin main
git checkout --quiet --force "$sha"

version="$(git rev-parse --short "$sha")"
compose="sudo AID_APP_VERSION=$version docker compose --profile school"
$compose build
$compose up -d --remove-orphans

port="$(grep -E '^AID_HTTP_PORT=' .env | cut -d= -f2 || true)"
port="${port:-8080}"
for i in $(seq 1 30); do
  if curl -fsS "http://127.0.0.1:${port}/api/health" >/dev/null; then
    echo "deployed $version"
    sudo docker image prune -f >/dev/null
    exit 0
  fi
  sleep 2
done

echo "server did not answer /api/health after deploy of $version" >&2
$compose logs --tail 50 server >&2
exit 1
