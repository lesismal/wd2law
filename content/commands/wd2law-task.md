---
description: Look up or update tasks — show one, list, the next ready task, change status or notes
argument-hint: "[show ID | list [--ms M] [--status S] [--member who] | next | set ID --status S [--note T] | add M \"title\" ...]"
---
Run `wd2law task` with the user's arguments, if any: $ARGUMENTS
With no arguments, run `wd2law task list --status doing` and `wd2law task next`.
- show / list / next: relay status, owner, due date, deps and acceptance criteria briefly.
- set: confirm what changed. Do not set `done` here; finish a task with `/wd2law-done` so it is verified and cleaned up.
- add: single tasks only; for several, or to break down a milestone, use `/wd2law-plan`.
Reply in the project's language. Do not read `.wd2law/` files.
