#!/usr/bin/env bash
# Logical backup of the whole database (mysqldump) into one gzip file.
#
#   scripts/backup.sh [output-file]      default: backups/todolist-YYYYmmdd-HHMMSS.sql.gz
#
# Run it from anywhere; it works on the Compose project in the repository
# directory that contains this script. The database container must be running.
# The root password is passed inside the container through the MYSQL_PWD
# variable, so it is on no command line and not in this script's output.
set -euo pipefail

cd "$(dirname "${BASH_SOURCE[0]}")/.."

out="${1:-backups/todolist-$(date -u +%Y%m%d-%H%M%S).sql.gz}"
mkdir -p "$(dirname "$out")"
tmp="$(mktemp "${out}.XXXXXX")"
trap 'rm -f "$tmp"' EXIT

# --single-transaction: consistent snapshot without locking the running app.
# --default-character-set=utf8mb4: Chinese text and emoji survive the round trip.
# --set-gtid-purged=OFF: the dump replays on any server, not only on a replica of this one.
docker compose exec -T db sh -c \
  'MYSQL_PWD="$MYSQL_ROOT_PASSWORD" exec mysqldump --user=root \
     --single-transaction --routines --triggers --events \
     --default-character-set=utf8mb4 --set-gtid-purged=OFF \
     "$MYSQL_DATABASE"' | gzip -9 > "$tmp"

# A dump that failed half way would still be a valid-looking gzip file: demand the trailer mysqldump writes last.
if ! gzip -dc "$tmp" | tail -n 5 | grep -q -- '-- Dump completed'; then
  echo "backup failed: the dump is incomplete" >&2
  exit 1
fi

chmod 600 "$tmp" # the backup holds password hashes
mv "$tmp" "$out"
trap - EXIT
echo "backup written to $out ($(wc -c < "$out") bytes)"
