#!/usr/bin/env bash
# The "move to another server" drill, end to end, on this machine. It never
# touches your real deployment: it copies the source tree into fresh temporary
# directories, gives each copy its own Compose project name, port and passwords,
# and removes everything it created when it finishes.
#
#   scripts/drill.sh
#
# Phase A (disaster on the same server)
#   fresh dir -> up from zero -> seed data through the API -> backup
#   -> `down -v` (wipes the data volume) -> up again (empty) -> restore -> verify
# Phase B (move to a new server)
#   another fresh dir, different passwords -> up from zero -> restore the same
#   backup file -> verify
#
# Needs Docker with Compose, curl, git and tar. The first run builds the image.
set -euo pipefail

repo="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
work="$(mktemp -d)"
port_a="${DRILL_PORT_A:-18081}" port_b="${DRILL_PORT_B:-18082}"
backup="$work/transfer/todolist-drill.sql.gz" # the file you would carry to the new server

say() { printf '\n== %s\n' "$*"; }
rand() { head -c 18 /dev/urandom | base64 | tr -dc 'A-Za-z0-9' | head -c 24; }

new_site() { # <name> <port> : fresh directory with a fresh .env, as a new server would have
  local dir="$work/$1"
  mkdir -p "$dir"
  (cd "$repo" && git ls-files -co --exclude-standard | grep -v -e '^\.scratch/' -e '^docs/' | tar -T - -cf -) | tar -C "$dir" -xf -
  cp "$dir/.env.example" "$dir/.env"
  sed -i \
    -e "s/CHANGE_ME_app_password/$(rand)/" \
    -e "s/CHANGE_ME_root_password/$(rand)/" \
    -e "s/^APP_PORT=.*/APP_PORT=$2/" "$dir/.env"
  echo "COMPOSE_PROJECT_NAME=drill-$1" >> "$dir/.env"
  echo "$dir"
}

wait_ready() { # <port>
  for _ in $(seq 1 90); do
    curl -fs -m 2 "http://127.0.0.1:$1/healthz" >/dev/null 2>&1 && return 0
    sleep 2
  done
  echo "the app did not become healthy" >&2
  return 1
}

cleanup() {
  for d in a b; do
    [ -d "$work/$d" ] && (cd "$work/$d" && docker compose down -v --remove-orphans >/dev/null 2>&1 || true)
  done
  rm -rf "$work"
}
trap cleanup EXIT

say "Phase A: fresh directory, from zero"
a="$(new_site a "$port_a")"
cd "$a"
docker compose up -d --build 2>&1 | tail -n 3
wait_ready "$port_a"
"$a/scripts/drill-data.sh" empty "http://127.0.0.1:$port_a"

say "Phase A: write data through the API, then back up"
"$a/scripts/drill-data.sh" seed "http://127.0.0.1:$port_a"
"$a/scripts/drill-data.sh" check "http://127.0.0.1:$port_a"
mkdir -p "$work/transfer"
"$a/scripts/backup.sh" "$backup"

say "Phase A: wipe the data volume (docker compose down -v) and start again"
docker compose down -v 2>&1 | tail -n 2
docker compose up -d 2>&1 | tail -n 2
wait_ready "$port_a"
"$a/scripts/drill-data.sh" empty "http://127.0.0.1:$port_a"

say "Phase A: restore"
"$a/scripts/restore.sh" "$backup"
wait_ready "$port_a"
"$a/scripts/drill-data.sh" check "http://127.0.0.1:$port_a"

say "Phase A: restoring over live data is refused without --force"
if "$a/scripts/restore.sh" "$backup" 2>/dev/null; then echo "FAIL: restore did not refuse" >&2; exit 1; fi
wait_ready "$port_a"
echo "ok: refused, app still running"
docker compose down -v 2>&1 | tail -n 1

say "Phase B: a new server (another fresh directory, different passwords)"
b="$(new_site b "$port_b")"
cd "$b"
docker compose up -d --build 2>&1 | tail -n 3
wait_ready "$port_b"
"$b/scripts/drill-data.sh" empty "http://127.0.0.1:$port_b"
"$b/scripts/restore.sh" "$backup"
wait_ready "$port_b"
"$b/scripts/drill-data.sh" check "http://127.0.0.1:$port_b"

say "Drill passed"
