---
description: Resume work — check whether the current task is finished, continue it if not
---
1. Run `wd2law context`. If a handoff came from someone else or another machine, `git pull` first if the tree is clean, then rerun.
2. Run `wd2law continue` (with the task if the user named one: `wd2law continue <task>`). It keeps the current session, else resumes your latest open or paused one, else starts the next ready task.
3. Check the current task against its acceptance criteria (run the project's tests). Already met → tell the user it is finished and run the `wd2law-done` flow. Not met → continue from the session's `next` items.
4. Checkpoint at milestones of your work: `wd2law session checkpoint -m "progress" --next "a;b"`.
5. In a team, `wd2law continue` does the team's part: a member reads its messages and gets its current task back on its branch; the lead sees the board and what waits on it (see the wd2law-team command).
6. When the session's `next` items — or the task's remaining criteria — are independent, fan them out to your own agent's native subagent tool: one subagent per item, all in the same turn so they run concurrently. Then fold the results back in and `wd2law note` what is now true. Keep one writer per file, and don't parallelize steps that depend on each other.
$ARGUMENTS
