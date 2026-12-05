# Planning

- Milestone = a shippable outcome with a due date and one owner. 3-8 tasks each.
- Task = one session of work (hours to ~2 days), verifiable. Title starts with a verb.
- Every task gets acceptance criteria: observable checks ("`go test ./store` passes", "page shows X"), not activities.
- Set `deps` only for real ordering constraints; set `due` on anything someone waits for.
- Unsure about scope? Add a short spike task instead of guessing.

## `wd2law plan import -` format

```
# M1 Storage layer | due 2026-12-20 | start 2026-12-10 | owner alice
- Define record schema | due 2026-12-12 | owner alice | est 4h
  - schema doc reviewed
  - round-trip test passes
- [x] Already finished task
- Event log | deps M1-T01 | assignee bob,carol
```

`#` heading = milestone (`M<n>` optional; an existing id appends to it). `-` line = task; indented `-` lines = acceptance criteria. Attributes after `|`: due, start, owner, assignee, reviewer, est, budget, deps, status. `[x]` marks done. Re-running is safe for lines that carry ids.
