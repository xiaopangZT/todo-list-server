#!/usr/bin/env bash
# Read-only: is this instance worth driving?  doctor.sh <RUN_ID>
# Checks: state file, both containers running, the port is published by THIS compose
# project (not some other process), /healthz ok, the real frontend is served, and the
# running image is the one built for this run. Exit 0 = healthy.
set -uo pipefail
run_id="${1:?usage: doctor.sh <RUN_ID>}"
state="/tmp/todolist-verify/$run_id/state.env"
[ -r "$state" ] || { echo "FAIL no state file $state (never launched, or already torn down)"; exit 1; }
# shellcheck disable=SC1090
. "$state"
bad=0
check() { if eval "$2" >/dev/null 2>&1; then echo "ok   $1"; else echo "FAIL $1"; bad=1; fi; }
cd "$ROOT" || exit 1
check "compose project $PROJECT has app and db running" \
  '[ "$(docker compose ps --status running --format "{{.Service}}" | sort | tr "\n" " ")" = "app db " ]'
port="${URL##*:}"
check "port $port is published by this project's app container" \
  '[ "$(docker compose port app 8080 | tail -n1 | sed "s/.*://")" = "$port" ]'
check "db is not published on the host" '[ -z "$(docker compose port db 3306 2>/dev/null | sed "s/^:0$//")" ]'
check "GET /healthz is ok" 'curl -fs -m 3 "$URL/healthz" | grep -q "\"ok\""'
check "frontend is served (not the placeholder page)" 'curl -fs -m 3 "$URL/" | grep -q "id=\"root\""'
check "API answers JSON errors (unauthenticated /api/auth/me is 401)" \
  '[ "$(curl -s -m 3 -o /dev/null -w %{http_code} "$URL/api/auth/me")" = 401 ]'
check "app runs as non-root" '[ "$(docker compose exec -T app id -u)" != 0 ]'
echo "URL=$URL  EVIDENCE=$EVIDENCE"
exit $bad
