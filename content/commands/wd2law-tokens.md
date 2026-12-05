---
description: Show token usage by person, agent, model, module, milestone, task or day
argument-hint: "[--by person,module] [--since D] [--ms M]"
---
Run `wd2law tokens $ARGUMENTS` (it syncs new usage from Claude Code, Codex, DeepSeek Harness and Hermes logs first) and relay the totals and the top items per dimension in a few lines, in the project's language. For an agent without local logs, record usage with `wd2law tokens add --in N --out N [--model M] [--task ID]`.
