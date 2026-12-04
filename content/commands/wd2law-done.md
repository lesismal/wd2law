---
description: Finish the current task — verify, mark done, clean up, archive the session
argument-hint: "[task-id] [summary]"
---
1. Verify the acceptance criteria (`wd2law task show <id>`) and run the project's tests. If anything fails, stop and report; do not mark done.
2. Run `wd2law done [<task-id>] -m "<one-line summary>"`.
3. Do every cleanup item it prints that applies (commit work, merge/delete branches, remove worktrees, stashes and temp files). Ask before deleting anything the user might want.
4. Run `wd2law save -m "<summary>"`; mention `--push` if other devices should continue.
$ARGUMENTS
