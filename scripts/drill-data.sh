#!/usr/bin/env bash
# Helper for the backup/restore drill (docs/ops-drill.md): writes recognisable
# data through the real HTTP API and later checks that it is all still there.
#
#   scripts/drill-data.sh seed  <base-url>   register alice and bob and give them data
#   scripts/drill-data.sh check <base-url>   log in again and verify the data
#   scripts/drill-data.sh empty <base-url>   verify that neither user can log in
set -euo pipefail

mode="${1:?usage: drill-data.sh seed|check|empty <base-url>}"
base="${2:?usage: drill-data.sh seed|check|empty <base-url>}"
# Passwords are throw-away values for the drill only.
alice_pw='drill-alice-S3cret!'
bob_pw='drill-bob-S3cret!'
jar_dir="$(mktemp -d)"
trap 'rm -rf "$jar_dir"' EXIT

# req <jar> <method> <path> [json]  -> prints "<status> <body>"
req() {
  local jar="$jar_dir/$1" method="$2" path="$3" body="${4:-}"
  local args=(-s -m 20 -b "$jar" -c "$jar" -X "$method" -H 'X-Requested-With: XMLHttpRequest' -w ' %{http_code}')
  [ -n "$body" ] && args+=(-H 'Content-Type: application/json' --data "$body")
  curl "${args[@]}" "$base$path"
}
status() { echo "${1##* }"; }
body() { echo "${1% *}"; }
fail() { echo "FAIL: $*" >&2; exit 1; }
ok() { echo "ok: $*"; }
id_of() { grep -o '"id":[0-9]*' <<<"$1" | head -1 | cut -d: -f2; }

want_status() { # <expected> <response> <what>
  [ "$(status "$2")" = "$1" ] || fail "$3: HTTP $(status "$2"), want $1 ($(body "$2"))"
}

seed_user() { # <user> <password> <list> <tag> <todo title> <notes> <due>
  local user="$1" pw="$2" r list tag todo
  r="$(req "$user" POST /api/auth/register "{\"username\":\"$user\",\"password\":\"$pw\"}")"
  want_status 201 "$r" "register $user"
  r="$(req "$user" POST /api/lists "{\"name\":\"$3\"}")"; want_status 201 "$r" "create list"; list="$(id_of "$r")"
  r="$(req "$user" POST /api/tags "{\"name\":\"$4\"}")"; want_status 201 "$r" "create tag"; tag="$(id_of "$r")"
  r="$(req "$user" POST "/api/lists/$list/todos" "{\"title\":\"$5\",\"notes\":\"$6\",\"due_at\":\"$7\",\"tag_ids\":[$tag]}")"
  want_status 201 "$r" "create todo"
  r="$(req "$user" POST "/api/lists/$list/todos" "{\"title\":\"$5 (已完成)\"}")"; want_status 201 "$r" "create todo 2"
  r="$(req "$user" PATCH "/api/todos/$(id_of "$r")" '{"done":true}')"; want_status 200 "$r" "complete todo"
  ok "seeded $user"
}

login_user() { # <user> <password>
  local r; r="$(req "$1" POST /api/auth/login "{\"username\":\"$1\",\"password\":\"$2\"}")"
  want_status 200 "$r" "login $1"
}

case "$mode" in
seed)
  seed_user alice "$alice_pw" '工作 💼' '紧急 🔥' '写周报 📝' '周五之前交给老板 ✅' '2030-01-01T10:00:00Z'
  seed_user bob "$bob_pw" 'Bob private' 'bob-only' 'Bob secret plan' 'nobody else may read this' '2030-02-02T10:00:00Z'
  ;;
check)
  login_user alice "$alice_pw"; login_user bob "$bob_pw"
  a="$(req alice GET /api/todos)"; want_status 200 "$a" "alice todos"
  for want in '写周报 📝' '周五之前交给老板 ✅' '紧急 🔥' '2030-01-01T10:00:00Z' '写周报 📝 (已完成)'; do
    grep -qF -- "$want" <<<"$a" || fail "alice's data lost or damaged: missing '$want'"
  done
  grep -q '"done":true' <<<"$a" || fail "alice's completed todo lost its state"
  r="$(req alice GET /api/lists)"; grep -qF '工作 💼' <<<"$r" || fail "alice's list lost"
  grep -qF 'Bob' <<<"$a$r" && fail "alice can see bob's data"
  ok "alice's todos, tags, list, due time, completion and emoji are intact"
  b="$(req bob GET /api/todos)"; want_status 200 "$b" "bob todos"
  grep -qF 'Bob secret plan' <<<"$b" || fail "bob's data lost"
  grep -qF '写周报' <<<"$b" && fail "bob can see alice's data"
  ok "bob's data is intact and isolated from alice's"
  bob_todo="$(id_of "$(body "$b")")"
  r="$(req alice GET "/api/todos/$bob_todo")"; want_status 404 "$r" "alice reading bob's todo"
  ok "alice cannot open bob's todo (404)"
  ;;
empty)
  for pair in "alice:$alice_pw" "bob:$bob_pw"; do
    r="$(req "${pair%%:*}" POST /api/auth/login "{\"username\":\"${pair%%:*}\",\"password\":\"${pair#*:}\"}")"
    want_status 401 "$r" "login ${pair%%:*} on the empty system"
  done
  ok "the system is empty: neither user can log in"
  ;;
*) fail "unknown mode $mode" ;;
esac
