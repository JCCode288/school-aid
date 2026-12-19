#!/bin/sh
# Writes .env and secrets/master.key for the school server. Run once on the server, from anywhere.
# Usage: scripts/prod-env.sh <domain> [google maps key]
# It never overwrites an existing .env or master key: the database is locked with both.
set -eu

domain="${1:?usage: scripts/prod-env.sh <domain, for example bantuan.sekolah.sch.id> [google maps key]}"
maps_key="${2:-}"
root=$(cd "$(dirname "$0")/.." && pwd)

secret() { head -c 24 /dev/urandom | base64 | tr -d '+/=\n' | cut -c1-32; }

if [ -e "$root/.env" ]; then
  echo ".env exists. Edit it by hand, or move it away first. A new password does not change a database that already exists." >&2
  exit 1
fi
if [ -e "$root/secrets/master.key" ]; then
  echo "secrets/master.key exists. Replacing it makes the data already stored unreadable." >&2
  exit 1
fi

mkdir -p "$root/secrets" "$root/backups"
head -c 32 /dev/urandom | od -An -tx1 | tr -d ' \n' > "$root/secrets/master.key"
chmod 600 "$root/secrets/master.key"

umask 077
cat > "$root/.env" <<EOF
AID_ENV=school
AID_DOMAIN=$domain
AID_PUBLIC_ORIGIN=https://$domain

AID_OWNER_DB_PASSWORD=$(secret)
AID_SERVER_DB_PASSWORD=$(secret)
AID_S3_ACCESS_KEY=$(secret)
AID_S3_SECRET_KEY=$(secret)
AID_S3_BUCKET=aid

AID_BACKUP_DIR=./backups
AID_BACKUP_KEEP_DAYS=30

AID_GOOGLE_MAPS_KEY=$maps_key
EOF

echo ".env and secrets/master.key written for https://$domain"
echo "Copy secrets/master.key somewhere safe outside this server now. Without it the database cannot be read."
