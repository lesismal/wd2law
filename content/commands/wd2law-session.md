---
description: Show or manage work sessions — the current session's progress, the list, pause/resume/close
argument-hint: "[show [id] | list [--archived] | pause | resume <id> | close [-m summary]]"
---
Run `wd2law session` with the user's arguments, if any: $ARGUMENTS
With no arguments, run `wd2law session show` (the current session in this checkout).
- show: relay its task(s), intent, latest checkpoint, `next` items and blockers in a few lines. No current session: run `wd2law session list` and offer `resume <id>` or `/wd2law-start`.
- list: one line per session (id, owner, agent, branch, state, intent).
- pause / resume / close: run it and confirm the result in one line. Use `/wd2law-start`, `/wd2law-checkpoint` and `/wd2law-done` for starting, saving progress and finishing.
Reply in the project's language. Do not read `.wd2law/` files.
