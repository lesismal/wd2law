---
description: Create or change milestones (the roadmap)
argument-hint: "[what to change]"
---
1. Run `wd2law ms list`.
2. Propose the change (new milestones with goal, due date and owner; or edits) and wait for the user's approval.
3. Apply: `wd2law ms add "<title>" --due YYYY-MM-DD --owner <who> --desc "<goal>"` or `wd2law ms set <M> [--status S] [--due D] [--title T]`. Several at once: `wd2law plan import -` (wd2law skill, references/planning.md).
$ARGUMENTS
