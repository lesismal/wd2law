---
description: Start a team member with your own agent's native subagent (or a new session) instead of wd2law starting it in the background
argument-hint: "<member|role> [--task ids]"
---
Only the team's lead runs this (`wd2law team` first).

1. Run `wd2law spawn $ARGUMENTS`. A role (impl, review, test…) creates a new member; a member id re-sends an existing one. It prints the member's worktree and its brief.
2. Start it with your own agent's native subagent tool and give it the brief, verbatim, as its prompt — don't open a terminal if the tool exists. DeepSeek Harness: `subagent` with `name` = the member id (the brief's first command `cd`s to the worktree; there is no `cwd` argument). Claude Code: the Agent tool. Codex: subagents. Gemini CLI: subagents (`@generalist`). Hermes: `delegate_task`. Any other agent: its own subagent/task tool, else a new session in the worktree, else a new terminal there. If several members are waiting, start them all in the same turn so they run concurrently.
3. Give it the full agent: the same preset and tools as yourself, and the full brief. It inherits them by default, so do not restrict its tools, model or permissions: a member edits, runs commands, tests and commits in its worktree. Members do their own work: don't ask them to start subagents.
4. When wd2law later says that member has work waiting, message it in your agent (or spawn it again); wd2law cannot wake a member it did not start.
