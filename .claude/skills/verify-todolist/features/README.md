# Todo List verification map

This directory is the maintained source for verifying what a user can do in the Todo List app. Read this index, then use the matching feature file as the recipe. Launch, doctor, evidence and cleanup are in `../SKILL.md`.

## Baseline preconditions

- A run launched by `scripts/launch.sh` (empty database, then seeded), `doctor.sh` all `ok`.
- Baseline users: `alice` / `drill-alice-S3cret!` and `bob` / `drill-bob-S3cret!` with the data in `../SKILL.md`. Registration journeys use `launch.sh --no-seed`, or register a new username.
- `$R` is the RUN_ID, `$URL` the printed URL, `$V` the scripts dir, `$EVIDENCE` the evidence dir.
- Never drive an instance this run did not launch.

## Driving conventions

- Two harnesses: **Browser** (chrome-devtools MCP, act by accessible name from `take_snapshot`) and **API** (`$V/api.sh`). Each feature file labels its recipes `[UI]` or `[API]`.
- A `[UI]` entry point is only verified by driving the UI. If no browser is reachable (doctor does not check; `new_page` fails), report those entry points as **not verified** with the error, and report what the `[API]` recipes proved separately.
- Native `confirm()` dialogs block the page until `handle_dialog`.
- "Today" and "overdue" are decided by the browser clock and time zone. Build due times from `date -u`.
- Mutations leave state behind; start the next journey from a fresh launch when it needs the baseline.

## Proof and skip reporting

- Capture the action and the resulting state, plus a read-only second view (reload, GET, or DB peek).
- UI proof: snapshot text plus a screenshot saved under `$EVIDENCE`. API proof: the `$EVIDENCE/<FEATURE>.transcript` file.
- Record the feature ID and the entry point used with every artifact.
- Report an unreachable path with the attempted command and the unmet precondition. Do not report a skipped entry point as verified through a different path.

## Feature entry contract

Each feature file starts with an H1 and one paragraph describing user-visible behavior, then exactly four H2 sections: `Sub-features`, `How to get to it (user POV)`, `Driving it with browser and api.sh`, `Gotchas`.

## Features

- [Sign up, log in, log out](./auth-session.md): registration rules, login errors, lockout, session after reload, logout.
- [Lists](./lists.md): create, rename, delete (with confirmation), inbox protection.
- [Todos](./todos.md): create, edit, complete, move, delete, length limits, due time.
- [Tags](./tags.md): create, rename, delete, attach to todos.
- [Filter, sort, overdue marks](./filter-sort-overdue.md): list/tag/status filters, due-time order, overdue and today badges, empty states, cross-user ids.
- [Settings and account](./account.md): font size, change password, delete account, admin password reset.
