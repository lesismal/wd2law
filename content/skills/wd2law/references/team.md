# Teams: a lead session and member sessions

`wd2law team [M|task...] ["goal"]` makes the current session the team's **lead**. Members are other agent sessions, each in its own git worktree and branch, each with a **role** that is a stage of the team's pipeline (default `impl → review`; `--pipeline impl,review,test`; `--mode router` = `impl` only, for independent tasks). Every task flows through the stages, then waits for the lead to merge it.

## Lead
- Plan: tasks need acceptance criteria and real `deps`; split first, then `wd2law team M<n>`.
- Staff from the tasks: `wd2law team staff` builds the members the ready tasks need — worktree, branch, assignment, brief — one per ready task, for every pipeline stage with work and no member; `team --roles impl:2,review` (or `team staff --roles …`) sets how many each stage keeps, `team_max_parallel` (default 3) caps the members waiting to start, and a second run adds only what is missing. It starts no agent.
- Start them yourself, with your agent's **native subagent tool**: for every brief `team staff` prints, start a subagent in the same turn, so they run concurrently — don't wait for one to finish before starting the next, and don't open a terminal when the tool exists. Give each the brief verbatim and the whole agent — same preset, same tools, nothing trimmed — so it edits, tests and commits on its branch. Vendor tools: DeepSeek Harness `subagent`, `name` = the member id (the brief's first command `cd`s to the worktree; there is no `cwd` argument); Claude Code's Agent tool; Codex subagents; Gemini CLI subagents (`@generalist`); Hermes `delegate_task(tasks=[...])`, one task per brief; any other agent its subagent/task tool, else a new session in the worktree. Members do their own work: don't ask them to start further subagents. `wd2law spawn <role|member>` does the same for one member by hand, and re-prints its brief.
- Staff again when work appears: a task that reached review, or a milestone that grew, shows up as a stage with no member; run `team staff` again and start only the new briefs. Members you started are subagents of your session: their completion notices wake you (DeepSeek Harness also has `send_message` / `wait_agent` with the member id), and wd2law's `team msg` / `team inbox` work in every agent. `team add` still works for a member you want wd2law to start in the background (`team_launch`, at most `team_max_parallel`).
- Watch: `wd2law` / `wd2law team status` show members, task stages and what waits on you. `wd2law team inbox --wait 10m` blocks until something does. Messages between members are copied to you (`conventions.team_cc=false` turns that off).
- Steer: `wd2law team msg <member|@all> "..."`, `wd2law team assign <task> <member> [--stage S]` (reassigning hands over the previous owner's last note), `wd2law team review <task> --approve|--changes "..."`, `wd2law team stop <member>`, `wd2law team wake <member>`.
- Merge: `wd2law team merge [--dry-run]` — `git merge --no-ff` in dependency order, then build/test (`conventions.verify`). Conflict or failure: that merge is undone and the task goes back to its implementer with the reason. Merged tasks become done.
- Finish: `wd2law done "summary"` closes the team: members stopped, their sessions, events and token usage imported, worktrees and merged branches removed, the team record (`.wd2law/teams/TMn.md`) gets the summary and the messages, then a save. `--force` closes with unmerged tasks (they go back to todo; their branches stay).
- You are the only writer of `.wd2law/` plans: members' updates reach your records whenever wd2law runs in your checkout.

## Member
- Start: `cd <worktree> && wd2law team join <TM> <member>` (or `wd2law start` / `wd2law continue` when launched by wd2law). It shows unread messages and the current task, and checks out its branch `team/<TM>/<task>`.
- Work and commit on the task branch only. Never commit `.wd2law/`, never merge into the integration branch, never push.
- `wd2law note "..." [--to lead]` records progress (shown on the lead's board).
- `wd2law done "summary" [--check all]` ends your stage: clean tree, commits ahead (first stage), acceptance confirmed (first stage), build/test pass; the task moves to the next stage's member (or the merge queue) and you get your next task. Reviewer/tester: `wd2law done` passes the task, `wd2law team review <task> --changes "what to fix"` sends it back.
- `wd2law team msg <member|lead> "..."`, `wd2law team inbox`. No task left: `wd2law team inbox --wait 10m` once, then stop.

## Roles
A member is a full agent in its own worktree — the lead's preset and tools — and works one task stage at a time. Roles differ only in what the stage demands:
- impl: implement with tests until every acceptance criterion holds.
- review: read `git diff <integration>...HEAD` on the task branch; correctness, tests, readability, scope. Do not rewrite; pass or send back with concrete file:line notes.
- test: add tests for the criteria and edge cases on the task branch, run them, commit them; pass or send back with the failing case.
- Others: `conventions.team_role_<name>: "what this role does"`, and put the name in `--pipeline`.

## Loop (a team with no lead agent)
- `wd2law loop [M|task...] ["goal"]` creates an open team on `loop/TM<n>` (the checkout switches to it) and drives it: each tick applies members' work, records queued requirements, takes tasks of linked requirements into the team, merges what passed every stage, adds a member for each pipeline role that has work (`--roles impl:2,review` keeps more), and starts agents that have work. Tasks of high-priority requirements are picked first.
- Each self-launched member does one task stage per process, then stops; the loop starts the next turn with a fresh brief (`conventions.team_turn_tasks=many` keeps the old behaviour). A turn with no submit, verdict, note or message is failed: retried after `team_retry` (1m, doubling); after `team_crash_limit` (3) failed turns the member is stopped, its task freed, and the role gets no new member until `wd2law loop resume`. A turn past `team_turn_timeout` (45m) is stopped.
- There is no lead agent in a loop, so nothing can hand native subagents a brief: wd2law starts each member's agent itself (`team_launch_<agent>`; built in for claude-code and codex). When an agent session is present and the work suits native subagents, use `wd2law team` + `team staff` instead. An agent can still drive the loop's ticks from its own loop (Claude Code `/loop`, a DSH schedule, cron): `wd2law loop --once`.
- It runs in the foreground (terminal, tmux, nohup) and waits without tokens; `--once` runs one tick, for cron or an agent's loop. One driver per team (`--once` included). `--for 8h` / `--until 08:00` stop it.
- `wd2law loop status`, `pause`, `resume`, `stop [--now]`, `land [--into B]` (merge `loop/TM<n>` into the base branch in a temporary worktree, no push; only when the user says so).
- What the loop cannot decide comes to the lead's inbox: requirements to split (`wd2law want link R<n> <tasks>`), members' questions, halted roles, a dirty lead checkout that blocks merging.
- Requirements: `wd2law want "..." [--prio high]`, `want list`, `want link R<n> <tasks>`; members' `want` is queued and recorded by the loop.
