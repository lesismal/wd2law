---
description: Add a requirement to the queue, list it, or link it to the tasks it was split into
argument-hint: "\"requirement\" [--prio high|normal|low] | list | link R<n> <tasks>"
---
The requirement queue feeds `wd2law loop`.

1. `wd2law want $ARGUMENTS` — no subcommand adds a requirement (`--prio`, `--kind`, `--ms`, `--body` or `--file` for details). In a team member's checkout it is queued for the lead.
2. Split a new requirement into tasks with acceptance criteria and deps (`wd2law task add M<n> "..." --accept "..."`, or `wd2law plan import`), then `wd2law want link R<n> <task ids>`. A running loop takes linked tasks into its team; the requirement is done when they all are.
3. `wd2law want list [--status S]`, `wd2law want show R<n>`, `wd2law want prio|park|drop|reopen R<n>`.
