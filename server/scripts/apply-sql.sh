#!/bin/sh
# Applies every migration file in order with psql. Used to check the schema scripts without the server.
set -e
for f in "$1"/*.sql; do
  echo "== $f"
  psql -U "${PGUSER:-postgres}" -d "${PGDATABASE:-postgres}" -v ON_ERROR_STOP=1 -q -f "$f"
done
