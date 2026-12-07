---
description: Resume work — check whether the current task is finished, continue it if not
---
1. Run `wd2law context`. If a handoff came from someone else or another machine, `git pull` first if the tree is clean, then rerun.
2. Run `wd2law continue` (with the task if the user named one: `wd2law continue <task>`). It keeps the current session, else resumes your latest open or paused one, else starts the next ready task.
3. Check the current task against its acceptance criteria (run the project's tests). Already met → tell the user it is finished and run the `wd2law-done` flow. Not met → continue from the session's `next` items.
4. Checkpoint at milestones of your work: `wd2law session checkpoint -m "progress" --next "a;b"`.
$ARGUMENTS
