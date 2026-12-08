---
description: Start a work session on a task
argument-hint: "[task-id ...] [-m intent]"
---
1. Run `wd2law session start $ARGUMENTS` (no task → the next ready task).
2. Read the task brief it prints; resolve any ⚠ warnings (unfinished deps, dirty tree) with the user before coding.
3. In a team: a member gets its assigned task (`wd2law start` joins when wd2law launched you as a member); the lead does not take tasks itself, it assigns them.
4. Work; checkpoint with `wd2law session checkpoint -m "..." --next "..."` before long pauses.
