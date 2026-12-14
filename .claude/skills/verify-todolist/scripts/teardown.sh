#!/usr/bin/env bash
# Remove ONE instance created by launch.sh: containers, network, data volume, copied tree.
# The evidence directory is kept on purpose.   teardown.sh <RUN_ID>
set -uo pipefail
run_id="${1:?usage: teardown.sh <RUN_ID>}"
root="/tmp/todolist-verify/$run_id"
[ -r "$root/state.env" ] || { echo "nothing to tear down for $run_id"; exit 0; }
# shellcheck disable=SC1090
. "$root/state.env"
(cd "$ROOT" && docker compose down -v --remove-orphans) 2>&1 | tail -n 3
rm -rf "$root"
echo "torn down $run_id; evidence kept in $EVIDENCE"
