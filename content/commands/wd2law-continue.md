---
description: Resume work — check whether the current task is finished, continue it if not
---
1. Run `wd2law context`. If a handoff came from someone else or another machine, `git pull` first if the tree is clean, then rerun.
2. Session open elsewhere and none current here: `wd2law session resume <id>`. None at all: `wd2law session start` (picks the next ready task) unless the user named one: `wd2law session start <task>`.
3. Check the current task against its acceptance criteria (run the project's tests). Already met → tell the user it is finished and run the `wd2law-done` flow. Not met → continue from the session's `next` items.
4. Checkpoint at milestones of your work: `wd2law session checkpoint -m "progress" --next "a;b"`.
$ARGUMENTS
