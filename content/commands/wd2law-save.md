---
description: Write a handoff and commit wd2law state so another person, agent or machine can continue
argument-hint: "[note]"
---
1. If a session is open: `wd2law session checkpoint -m "<where things stand>" --next "<next steps>"`.
2. Run `wd2law save -m "<short handoff note>"`. Add `--code` only if the user wants code committed too, `--push` only if they want it pushed.
3. Tell the user what was committed and whether it was pushed. $ARGUMENTS
