---
description: Load every wd2law project on this machine into the agent apps — Claude environments, Codex projects, DeepSeek Harness workspaces and T3 Code projects — after switching agent or account
argument-hint: "[--agent claude,codex,dsh] [--dry-run]"
---
Use this after the user switches to another agent app, or signs in to another account of the same one, so that every project registered with wd2law shows up there again.

1. Run `wd2law load $ARGUMENTS`. It adds each registered project that is missing to the Claude desktop app's environments (for the account signed in now), the Codex app's projects and DeepSeek Harness's workspaces. It only adds: it never changes or removes an entry. Apps that are not installed are skipped.
2. Relay briefly, in the user's language, what each app got and what was already there. If a project the user expects is missing from the output, it is not registered: offer `wd2law projects add <dir>` or `wd2law projects scan <dir>`, then run this again.
3. If something was added to Claude or DeepSeek Harness while that app was open, tell the user to restart the app to see it; if it is still missing after the restart, run `wd2law load` once more.
