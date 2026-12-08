---
description: Lead a team — this session becomes the lead; members implement, review and test tasks in their own worktrees, and the lead merges
argument-hint: "[M|task ...] [goal]"
---
You become the team's lead: you plan, assign, coordinate and merge; members do the task work. Read `references/team.md` of the wd2law skill once.

1. Run `wd2law team $ARGUMENTS` (no argument: the milestone of the next ready task; add `--pipeline impl,review,test` for more stages, `--mode router` for independent tasks each member finishes alone, `--auto` to let idle members take ready tasks). If the scope has no tasks yet, split the work first (`wd2law task add` / `wd2law plan import`), then `wd2law team M<n>`.
2. Add members from the suggested roster: `wd2law team add impl --task <ids>`, `wd2law team add review`… wd2law creates each one's worktree and branch and starts its agent in the background. To start a member with your own agent instead (a sub-agent or a new session), use `wd2law spawn <role|member>` (the wd2law-spawn command) and hand the brief it prints to that sub-session.
3. Coordinate: `wd2law` (board and what waits on you), `wd2law team inbox [--wait 10m]`, `wd2law team msg <member|@all> "..."`, `wd2law team assign <task> <member>`, `wd2law team review <task> --changes "..."` when you disagree with a stage.
4. Merge what passed every stage: `wd2law team merge` (no-ff, dependency order; a conflict or a failed build/test undoes that merge and sends the task back). Do not edit members' branches yourself.
5. When every task is merged: `wd2law done "summary"` closes the team (members stopped, worktrees removed, records imported, handoff saved). Push only when the user says so (`wd2law save --push`).
