#!/usr/bin/env bash
# Drive the real HTTP API as a logged-in "browser" (one cookie jar per user name) and
# keep a transcript as evidence.
#
#   api.sh <RUN_ID> <user> login                      log in as alice or bob (baseline passwords)
#   api.sh <RUN_ID> <user> <METHOD> <path> [json]     e.g.  api.sh $R alice GET '/api/todos?done=false'
#
# Prints "<http status>  <body>" and appends the request, status and body to
# $EVIDENCE/<FEATURE>.transcript (FEATURE env var, default "api"). The CSRF header the
# real frontend sends is added on every non-GET request. Use user "anon" for no login.
set -euo pipefail
run_id="${1:?usage: api.sh <RUN_ID> <user> login | <METHOD> <path> [json]}"; user="${2:?}"; shift 2
# shellcheck disable=SC1090
. "/tmp/todolist-verify/$run_id/state.env"
jar="$ROOT/jar-$user"
feature="${FEATURE:-api}"
if [ "$1" = login ]; then
  case "$user" in alice) pw='drill-alice-S3cret!' ;; bob) pw='drill-bob-S3cret!' ;; *) echo "baseline users are alice and bob" >&2; exit 2 ;; esac
  set -- POST /api/auth/login "{\"username\":\"$user\",\"password\":\"$pw\"}"
fi
method="$1"; path="$2"; json="${3:-}"
args=(-s -m 20 -b "$jar" -c "$jar" -X "$method" -H 'X-Requested-With: XMLHttpRequest' -w '\n%{http_code}')
[ -n "$json" ] && args+=(-H 'Content-Type: application/json' --data "$json")
out="$(curl "${args[@]}" "$URL$path")"
code="${out##*$'\n'}"; body="${out%$'\n'*}"
printf '%s  %s\n' "$code" "$body"
{ printf '$ %s %s %s  (as %s)\n' "$method" "$path" "${json//$'\n'/ }" "$user"; printf '%s  %s\n\n' "$code" "$body"; } >> "$EVIDENCE/$feature.transcript"
