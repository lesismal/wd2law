# Session lifecycle

1. Start: `wd2law session start <task>` — one session per focused piece of work; it marks the task doing and records who/agent/branch/time.
2. During: checkpoint after each meaningful step, before a pause, before context compaction, and before switching agent or machine.
3. Pause without finishing: `wd2law session pause -m "..."`; resume later (anywhere): `wd2law session resume <id>`.
4. Finish: `wd2law done -m "summary" --check all` (or the numbers of the acceptance criteria met). With `conventions.verify` on, it runs build and test first and refuses on failure. Unchecked criteria put the task in review. It closes and archives the session, runs `wd2law save` (writes the handoff and commits `.wd2law/`) and prints a cleanup list. `--no-verify --reason "..."` only when verification does not apply.
5. Cleanup is mandatory: commit or discard changes, merge/PR and delete feature branches, remove worktrees, stashes, temp files and debug output you created. Ask before deleting user data.
6. Hand off: `wd2law save` (adds `handoff.md`, commits `.wd2law/`); `--push` to share.
7. Abandoned sessions: `wd2law clean` archives sessions idle for 14 days.
8. Parallel agents: `session start` claims its tasks; another agent's live claim blocks the start (pick another task with `task next`, or `--steal` when the user says so). Work in separate git worktrees: they see each other's claims.
9. Commits: commits made during a session are linked to its tasks. Commits made outside any session show up in `wd2law context`; record them with `wd2law task adopt <commit|a..b|--untracked> --ms M "title"`.

Never leave a session open at the end of a work block without a checkpoint.
