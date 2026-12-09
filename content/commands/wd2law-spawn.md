---
description: Start a team member with your own agent (sub-agent or new session) instead of wd2law starting it in the background
argument-hint: "<member|role> [--task ids]"
---
Only the team's lead runs this (`wd2law team` first).

1. Run `wd2law spawn $ARGUMENTS`. A role (impl, review, test…) creates a new member; a member id re-sends an existing one. It prints the member's worktree and its brief.
2. Start a sub-session of your own whose working directory is that worktree — DeepSeek Harness: the `subagent` tool with `cwd` = the worktree and `name` = the member id; Claude Code: a subagent (or a new session) there; any other agent: a new terminal there — and give it the brief, verbatim, as its prompt.
3. Give it the full agent: the same preset and tools as yourself, and no trimmed brief. It inherits them by default, so do not restrict its tools, model or permissions: a member edits, runs commands, tests and commits in its worktree. A sub-agent cannot start sub-agents of its own (the depth cap), so it does its own work.
4. When wd2law later says that member has work waiting, message it in your agent (or spawn it again); wd2law cannot wake a member it did not start.
