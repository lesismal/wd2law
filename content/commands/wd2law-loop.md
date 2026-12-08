---
description: Run a long-lived team with no lead agent — wd2law merges, keeps roles staffed and restarts agents; each agent process does one task stage
argument-hint: "[M|task ...] [goal] [--for 8h]"
---
`wd2law loop` drives a team by itself: each tick it applies what members did, records requirements, merges what passed every stage, adds members for roles that have work, and starts their agents, one task stage per process. It costs no tokens while it waits. Read the Loop section of `references/team.md` of the wd2law skill once.

1. Make sure there is work: tasks with acceptance criteria, or requirements linked to tasks (`wd2law want "..."`, split, `wd2law want link R<n> <tasks>`).
2. Start it where it can keep running — it is a foreground process; tell the user to run it in a terminal, tmux or nohup:
   `wd2law loop $ARGUMENTS` (options: `--roles impl:2,review`, `--for 8h` / `--until 08:00`, `--agent codex`, `--model M`). It creates an open team on a new branch `loop/TM<n>` and switches this checkout to it. Without a terminal of its own, `wd2law loop --once` runs one tick (for cron or an agent's own loop).
3. Watch: `wd2law loop status`, `wd2law` (what waits on you: questions, halted roles, requirements to split). Answer members with `wd2law team msg`.
4. `wd2law loop pause|resume`, `wd2law loop stop [--now]`.
5. Bring the work into the base branch only when the user says so: `wd2law loop land` (a no-ff merge in a temporary worktree; never pushes).
