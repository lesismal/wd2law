---
description: Break a milestone into tasks (the dev-plan)
argument-hint: "<milestone> [notes]"
---
1. Run `wd2law ms show <M>` (or `wd2law ms list` if none given).
2. Draft tasks following the wd2law skill's references/planning.md: small, verifiable, with acceptance criteria, owner, dates and deps. Show the draft; wait for approval.
3. Import in one call: `wd2law plan import -` with the outline on stdin. Then `wd2law ms show <M>` to confirm.
$ARGUMENTS
