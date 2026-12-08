---
description: Finish the current task — verify, mark done, clean up, archive the session
argument-hint: "[task-id] [summary]"
---
1. Check each acceptance criterion (`wd2law task show <id>`) against the work. Note the numbers of those met.
2. Run `wd2law done [<task-id>] -m "<one-line summary>" --check <met numbers, or all>`. When the project sets `conventions.verify`, it runs the build and tests first. If they fail, it exits non-zero and the task stays open: fix and retry, and do not mark it done some other way. Criteria not checked send the task to review. Use `--no-verify --reason "<why>"` only when verification truly does not apply (for example docs-only work); the reason is recorded.
3. Do every cleanup item it prints that applies (commit work, merge/delete branches, remove worktrees, stashes and temp files). Ask before deleting anything the user might want.
4. In a team, `done` means something else. A member: this stage of its task is done (commit first; it verifies, hands the task to the next stage or the merge queue, and gives you your next task; a reviewer's `done` approves). The lead: it closes the team once every task is merged (`--force` closes anyway).
5. `done` already ran `wd2law save` (handoff written, `.wd2law/` committed). Run `wd2law save` again only if the cleanup changed wd2law state, `wd2law save --all` to commit what is left with it, or `wd2law save --push` if others should continue.
$ARGUMENTS
