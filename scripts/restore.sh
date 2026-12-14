#!/usr/bin/env bash
# Restore a backup made by scripts/backup.sh into the running database.
#
#   scripts/restore.sh <backup-file> [--force]
#
# The backup replaces the tables it contains. To keep you from overwriting live
# data by accident, the script refuses to run when the database already has
# users, unless --force is given. The app is stopped during the restore and
# started again afterwards (it re-applies any newer migrations on start).
set -euo pipefail

cd "$(dirname "${BASH_SOURCE[0]}")/.."

file="" force=false
for arg in "$@"; do
  case "$arg" in
    --force) force=true ;;
    -*) echo "unknown option: $arg" >&2; exit 2 ;;
    *) file="$arg" ;;
  esac
done
if [ -z "$file" ] || [ ! -r "$file" ]; then
  echo "usage: scripts/restore.sh <backup-file> [--force]" >&2
  exit 2
fi
gzip -t "$file" # fail early on a damaged file

mysql_in_db() { docker compose exec -T db sh -c \
  'MYSQL_PWD="$MYSQL_ROOT_PASSWORD" exec mysql --user=root --default-character-set=utf8mb4 "$MYSQL_DATABASE" '"$1"; }

docker compose stop app >/dev/null

# Count users; a database the app has never migrated has no users table at all (count 0).
existing="$(mysql_in_db '--batch --skip-column-names -e "SELECT COUNT(*) FROM users" 2>/dev/null' || echo 0)"
if [ "${existing:-0}" != "0" ] && [ "$force" != true ]; then
  echo "refusing to restore: the database already has $existing user(s)." >&2
  echo "Restoring replaces that data. Re-run with --force if that is what you want." >&2
  docker compose start app >/dev/null
  exit 1
fi

gzip -dc "$file" | mysql_in_db ''
docker compose start app >/dev/null
echo "restored $file; the app is starting again"
