---
description: Review current changes against the task's acceptance criteria
argument-hint: "[task-id]"
---
1. `wd2law context` (or `wd2law task show <id>`) for the criteria; `git diff` for the changes.
2. Check each criterion, run tests, and list gaps with file:line.
3. As a team reviewer: pass with `wd2law done "summary"`, or send back with `wd2law team review <task> --changes "<gaps, file:line>"`; then stop here.
4. All met: `wd2law task set <id> --status review --note "review ok"` (or `done` via the wd2law-done flow). Gaps: `wd2law task set <id> --note "<gaps>"` and report them.
$ARGUMENTS
