#!/usr/bin/env bash
# Screenshot a page of a launched instance with the Windows Chrome of a WSL machine
# (headless, throw-away profile, closed afterwards), optionally logged in as a baseline user
# and with a given font-size step / colour scheme / width. For machines without a browser
# reachable from Linux. It only looks; for clicking use the chrome-devtools MCP when it works.
#
#   shot.sh <RUN_ID> <alice|bob|anon> <out.png> [path=/] [fontStep=1] [light|dark] [width=1280] [height=900]
#   fontStep indexes 87.5 100 112.5 125 137.5 150 (percent of the browser default).
#   Extra: set EVAL='js expression' and RELOAD=1 to run JS (awaited) and reload before the shot.
set -euo pipefail
run_id="${1:?usage: shot.sh <RUN_ID> <user> <out.png> [path] [step] [scheme] [w] [h]}"; user="$2"; out="$3"
path="${4:-/}"; step="${5:-1}"; scheme="${6:-light}"; w="${7:-1280}"; h="${8:-900}"
# shellcheck disable=SC1090
. "/tmp/todolist-verify/$run_id/state.env"
cookie=""
[ "$user" != anon ] && cookie="$(awk '$6=="session"{print $7}' "$ROOT/jar-$user")"
tmp="/mnt/c/Windows/Temp"
cp "$(dirname "${BASH_SOURCE[0]}")/shot.ps1" "$tmp/todolist-shot.ps1"
args=(-Url "$URL/" -Out "C:\\Windows\\Temp\\todolist-shot.png" -Step "$step" -W "$w" -H "$h" -Scheme "$scheme" -Path "$path")
[ -n "$cookie" ] && args+=(-Cookie "$cookie")
[ -n "${EVAL:-}" ] && args+=(-Eval "$EVAL")
[ -n "${RELOAD:-}" ] && args+=(-Reload)
powershell.exe -NoProfile -ExecutionPolicy Bypass -File 'C:\Windows\Temp\todolist-shot.ps1' "${args[@]}" 2>&1 | grep -E '^(eval|after reload|saved)' || true
mkdir -p "$(dirname "$out")"
cp "$tmp/todolist-shot.png" "$out"; rm -f "$tmp/todolist-shot.png" "$tmp/todolist-shot.ps1"
echo "screenshot: $out"
