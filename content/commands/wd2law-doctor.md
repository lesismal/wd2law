---
description: Check wd2law data, rules blocks and agent installs; fix problems
---
Run `wd2law doctor`. For each problem (✗) it reports, apply the fix it suggests (or `wd2law doctor --fix`), then rerun until clean. Record-quality warnings (⚠ L01–L07) do not fail the check: fix the ones that are real through the CLI (`decide set D --title`, `task set ID --accept`, `--due`, `task adopt`), and leave the rest to the user. $ARGUMENTS
