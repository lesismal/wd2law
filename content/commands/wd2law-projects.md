---
description: List the wd2law projects registered on this machine, with progress and token totals
argument-hint: "[add DIR | scan DIR | remove NAME | prune]"
---
Run `wd2law projects $ARGUMENTS` and relay the table briefly in the user's language: each project's progress, current milestone, open sessions, tokens and last activity. If projects are missing, offer `wd2law projects prune`. If a repo the user expects is absent, offer `wd2law projects add <dir>` or `wd2law projects scan <dir>`. After switching agent app or account, `wd2law load` puts them all into the app (Claude environments, Codex projects, DeepSeek Harness workspaces).
