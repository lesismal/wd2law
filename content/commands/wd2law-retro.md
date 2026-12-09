---
description: Look back over a period and propose project rules from what actually happened
---
Run `wd2law retro $ARGUMENTS` (add `--since YYYY-MM-DD` for a longer period). Relay the numbers briefly: tasks done, median cycle, overdue, verify failures/skips, commits outside tasks, record findings. Then present each proposed rule with its evidence (S01–S09) and ask the user which to keep; only after they agree run `wd2law retro --apply`, which writes the rules into `.wd2law/rules/project.md` and syncs the managed block in CLAUDE.md / AGENTS.md / GEMINI.md. Never apply rules the user has not agreed to.
