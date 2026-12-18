#!/usr/bin/env sh
# Resets the development database, then migrate and seed; prints only the last lines.
set -eu
ROOT=$(cd "$(dirname "$0")/.." && pwd)
"$ROOT/scripts/dev.sh" reset 2>&1 | tail -n 25
