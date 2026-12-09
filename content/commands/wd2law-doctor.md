---
description: Check wd2law data, rules blocks and agent installs; fix problems
---
Run `wd2law doctor`. Install problems are grouped by agent (`claude@global: 12 outdated`): fix them with `wd2law install` (or `wd2law doctor --fix`); add `--verbose` only when you need the file names. For every other problem (✗), apply the fix it suggests, then rerun until clean. Record-quality warnings (⚠ L01–L08) do not fail the check: fix the ones that are real through the CLI (`decide set D --title`, `task set ID --accept`, `--due`, `task adopt`), and leave the rest to the user. $ARGUMENTS
