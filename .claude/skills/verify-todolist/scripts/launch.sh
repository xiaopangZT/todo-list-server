#!/usr/bin/env bash
# Start an isolated Todo List instance (Go app + MySQL 8.4 in Docker Compose) from the
# CURRENT working tree, with its own project name, port, volume and random passwords.
# Never touches a deployment started with the repo's own .env.
#
#   .claude/skills/verify-todolist/scripts/launch.sh [--no-seed]
#
# Prints (last lines):  RUN_ID=<id>  URL=http://127.0.0.1:<port>  EVIDENCE=<dir>
# Pass the RUN_ID to doctor.sh / teardown.sh. By default the baseline users alice and
# bob are seeded through the HTTP API (see features/README.md).
set -euo pipefail

repo="$(cd "$(dirname "${BASH_SOURCE[0]}")/../../../.." && pwd)"
seed=true; [ "${1:-}" = "--no-seed" ] && seed=false
run_id="v$(date +%H%M%S)$RANDOM"
root="/tmp/todolist-verify/$run_id"
evidence="/tmp/todolist-verify-evidence/$run_id"
mkdir -p "$root" "$evidence"

rand() { head -c 18 /dev/urandom | base64 | tr -dc 'A-Za-z0-9' | head -c 24; }
port=""
for p in $(seq 18100 18199); do
  if ! ss -ltn "sport = :$p" | grep -q LISTEN; then port="$p"; break; fi
done
[ -n "$port" ] || { echo "no free port in 18100-18199" >&2; exit 1; }

# Copy the working tree (tracked + untracked, minus ignored files and scratch dirs):
# uncommitted changes are exactly what you want to verify.
(cd "$repo" && git ls-files -co --exclude-standard | grep -v -e '^\.scratch/' -e '^docs/' -e '^\.claude/' | tar -T - -cf -) | tar -C "$root" -xf -
cp "$root/.env.example" "$root/.env"
sed -i -e "s/CHANGE_ME_app_password/$(rand)/" -e "s/CHANGE_ME_root_password/$(rand)/" -e "s/^APP_PORT=.*/APP_PORT=$port/" "$root/.env"
echo "COMPOSE_PROJECT_NAME=todolist-$run_id" >> "$root/.env"
printf 'RUN_ID=%s\nROOT=%s\nEVIDENCE=%s\nURL=http://127.0.0.1:%s\nPROJECT=todolist-%s\n' \
  "$run_id" "$root" "$evidence" "$port" "$run_id" > "$root/state.env"

cd "$root"
# First build downloads npm/Go modules (minutes); later builds are cached.
if ! docker compose up -d --build > "$evidence/launch.log" 2>&1; then
  tail -n 20 "$evidence/launch.log" >&2
  echo "launch failed; cleaning up" >&2
  docker compose down -v --remove-orphans >/dev/null 2>&1 || true
  cd / && rm -rf "$root"
  exit 1
fi

# Ready = /healthz answers AND the real frontend (not the placeholder page) is served,
# which means MySQL is healthy and migrations have been applied (the app exits otherwise).
for _ in $(seq 1 90); do
  if curl -fs -m 2 "http://127.0.0.1:$port/healthz" >/dev/null 2>&1 \
     && curl -fs -m 2 "http://127.0.0.1:$port/" | grep -q 'id="root"'; then ready=1; break; fi
  sleep 2
done
[ "${ready:-}" = 1 ] || { echo "app did not become ready; see $evidence/launch.log" >&2; "$(dirname "${BASH_SOURCE[0]}")/teardown.sh" "$run_id" || true; exit 1; }

if [ "$seed" = true ]; then
  "$root/scripts/drill-data.sh" seed "http://127.0.0.1:$port" | tee "$evidence/seed.log"
fi
cat "$root/state.env" | grep -E '^(RUN_ID|URL|EVIDENCE)='
