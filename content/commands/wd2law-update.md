---
description: Update wd2law itself, the agents' skills and commands, and this project's data and rules block
argument-hint: "[--all] [--version vX.Y.Z] [--no-self | --self-only]"
---
1. Run `wd2law update --dry-run $ARGUMENTS` and show the user what it reports: the current and latest version and how the program will be replaced, the agent installs that are outdated, and for each project the steps (`·` lines) and the files they change.
2. If nothing is pending, say so and stop. Otherwise ask before running it; `--all` changes files in other repositories, so name them.
3. Run `wd2law update $ARGUMENTS`. A step listed as `= skipped` has uncommitted changes in its files: tell the user, and offer to run update again once those changes are committed.
4. Changed projects are not committed. In each changed project, review the changes with `git diff` and commit them with `wd2law save "wd2law update"` once the user agrees.
5. Tell the user that updated commands and skills take effect after restarting the agent or starting a new session.
