# Session lifecycle

1. Start: `wd2law session start <task>` — one session per focused piece of work; it marks the task doing and records who/agent/device/branch/time.
2. During: checkpoint after each meaningful step, before a pause, before context compaction, and before switching agent or device.
3. Pause without finishing: `wd2law session pause -m "..."`; resume later (any device): `wd2law session resume <id>`.
4. Finish: `wd2law done -m "summary"` marks the session's tasks done, closes and archives the session, and prints a cleanup list.
5. Cleanup is mandatory: commit or discard changes, merge/PR and delete feature branches, remove worktrees, stashes, temp files and debug output you created. Ask before deleting user data.
6. Hand off: `wd2law save` (adds `handoff.md`, commits `.wd2law/`); `--push` to share.
7. Abandoned sessions: `wd2law clean` archives sessions idle for 14 days.

Never leave a session open at the end of a work block without a checkpoint.
