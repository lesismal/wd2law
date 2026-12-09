---
description: Install, update or remove wd2law's skills and commands for agents on this machine or in this project
argument-hint: "[--agent a,b] [--project] [--force] [--hooks] [--git-hooks] | uninstall [--agent a,b] [--project] [--git-hooks]"
---
1. Install or update: run `wd2law install --dry-run $ARGUMENTS`, show which agents it will write and how many files change, and on approval run it without `--dry-run`. Add `--verbose` only if the user asks for the file list: the summary is one line per agent. Remove: run `wd2law uninstall <the remaining arguments>` only after the user confirms which agents.
2. Hooks are opt-in; confirm before adding them. `--hooks` adds Claude Code hooks to its settings.json: context at session start, a note in the session log at compaction, and a one-time reminder when files changed outside a session. `--git-hooks` adds git hooks to this repository that put a `Wd2law-Task` trailer on commits and link each commit to the open session. Existing hooks that are not wd2law's are never replaced without `--force`.
3. Run `wd2law doctor` afterwards and report anything it flags.
4. Tell the user that new or changed commands and hooks take effect after restarting the agent or starting a new session. Claude Code and DeepSeek Harness keep a short `/` menu (`/wd2law` plus the daily commands); the other commands still run as `/wd2law <command>`.
5. To upgrade wd2law itself and refresh every install at once, use `/wd2law-update` instead.
