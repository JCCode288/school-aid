#!/bin/sh
# Copies the database every hour and the files every night, keeping AID_BACKUP_KEEP_DAYS days.
# The master key is never in these copies; its sealed copy is kept elsewhere.
set -eu
mkdir -p /backups/db /backups/files
while true; do
  stamp=$(date +%Y%m%d-%H%M)
  pg_dump --format=custom --file="/backups/db/aid-$stamp.dump" && echo "database copied: $stamp"
  if [ "$(date +%H)" = "01" ]; then
    tar -czf "/backups/files/files-$stamp.tar.gz" -C /files . && echo "files copied: $stamp"
  fi
  find /backups -type f -mtime +"${AID_BACKUP_KEEP_DAYS:-30}" -delete
  sleep 3600
done
