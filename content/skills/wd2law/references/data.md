# Data layout (for debugging; use the CLI for everything else)

```
.wd2law/project.yaml              name, type, language, members, agents, conventions, brand
.wd2law/plans/M1/_milestone.md    milestone frontmatter + description
.wd2law/plans/M1/T01.md           task M1-T01: frontmatter + "## Acceptance" + notes
.wd2law/sessions/active/S*.md     open/paused sessions; archive/YYYY-MM/ when closed
.wd2law/decisions/D001-*.md       ADRs
.wd2law/handoff.md                last handoff
.wd2law/events/YYYY-MM.jsonl      append-only events {ts,by,actor,branch,kind,id,from,to,note,meta}
.wd2law/README.md                 generated overview (do not edit)
.wd2law/local/, reports/          not committed
```

A workspace, one level above projects, is a directory with `.wd2law/workspace.yaml` (name, language, members[] of name + path relative to the workspace root) and a git-ignored `reports/`. It has no plans of its own: each member is a full project with its own `.wd2law/`.

Every record carries: id, title, status, owner, assignees, reviewer, planned_start, due, started_at, finished_at, estimate, actual, refs, created_at/by, updated_at/by. Times are RFC 3339 with offset. Members are humans (`alice`) or agents (`agent:claude-code`).
