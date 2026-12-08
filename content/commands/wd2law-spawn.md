---
description: Start a team member with your own agent (sub-agent or new session) instead of wd2law starting it in the background
argument-hint: "<member|role> [--task ids]"
---
Only the team's lead runs this (`wd2law team` first).

1. Run `wd2law spawn $ARGUMENTS`. A role (impl, review, test…) creates a new member; a member id re-sends an existing one. It prints the member's worktree and its brief.
2. Start a sub-session of your own whose working directory is that worktree — Claude Code: a subagent (or a new session) there; DeepSeek Harness: a sub-agent; any other agent: a new terminal there — and give it the brief, verbatim, as its prompt.
3. When wd2law later says that member has work waiting, message it in your agent (or spawn it again); wd2law cannot wake a member it did not start.
