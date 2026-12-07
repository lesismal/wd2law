# Planning

- Milestone = a shippable outcome with a due date and one owner. 3-8 tasks each.
- Task = one session of work (hours to ~2 days), verifiable. Title starts with a verb.
- Every task gets acceptance criteria: observable checks ("`go test ./store` passes", "page shows X"), not activities.
- Set `deps` only for real ordering constraints; set `due` on anything someone waits for.
- Unsure about scope? Add a short spike task instead of guessing.

## `wd2law plan import <file|-> [--dry-run]` format

```
# M1 Storage layer | due 2026-12-20 | start 2026-12-10 | owner alice
- Define record schema | due 2026-12-12 | owner alice | est 4h
  - schema doc reviewed
  - round-trip test passes
- [x] Already finished task | commits a1b2c3d..e4f5a6b
- Event log | deps M1-T01 | assignee bob,carol
# v0.2 | tag v0.2
- [x] Storage layer | commits 9f8e7d6^1..9f8e7d6 | refs #3
- [x] Design review | finished 2026-09-14
```

- `#` heading = milestone (`M<n>` optional). `-` line = task. Indented `-` lines = acceptance criteria. Lines starting with `>` are ignored.
- Attributes after `|`: due, start, owner, assignee, reviewer, est, budget, deps, status, refs, plus the history attributes:

| attribute | on | effect |
|---|---|---|
| `commits a..b` / `commits rev` / `commits h1,h2` | task | records the commits. `started_at` is the first commit's time; a done task's `finished_at` is the last one's. Owner = the author with most commits, assignees = all authors, unless `owner`/`assignee` is given |
| `tag v0.2` | milestone | a done milestone finishes at the tag's date |
| `started D` / `finished D` | both | dates from outside git (changelog, issue closed); they win over git |

- Status: `[x]` or `status done` → done. `commits` without `[x]` → doing. Otherwise todo.
- A new milestone's status, start, finish and owner follow its tasks (a done milestone finishes at its `tag` date when it has one).
- Past work is credited to its authors at the time it was done: in the report's contributions, `--since/--until` and `wd2law log`.
- Re-running is safe. Existing records are never changed. A heading whose id, title or tag matches an existing milestone appends to it. A task is skipped when its id exists, its title exists in that milestone, or one of its commits is already recorded. A bad date, status, revision or tag stops the import before anything is written.

## Joining a project midway

`wd2law plan draft [--since REV|DATE] [--by tag|month]` prints the git history in this format and writes nothing. It makes one milestone per tag (else per month), one task per merged or squashed PR, and groups other commits by author and week. Commits already on tasks are left out, so a later draft shows only new work. Rename, regroup, drop `[x]` from unfinished work, add the planned work from the project's documents, then `--dry-run` and import. Steps: the `wd2law-init` command.
