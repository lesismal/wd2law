---
description: Set up wd2law project management in this repo (asks a few questions)
argument-hint: "[notes]"
---
1. Run `wd2law init --detect` and read the result.
2. Ask the user, in one message, only what detection could not settle: project type (library|service|web-app|cli|monorepo|docs|generic), language for records (zh|en), which agents they use (claude,codex,gemini,cursor,opencode,pi,hermes,dsh,t3), and test/build/branch conventions if missing. Offer the detected values as defaults.
3. Run `wd2law init --type T --lang L --agents a,b [--name N] [--desc D] [--conv test=...] [--conv build=...] [--conv branch=...]`.
4. Empty repo: stop here, or draft a roadmap with the user and import it.
5. Repo with history (`commits` > 0), joining midway. Past work gets its real dates and people from git:
   a. `wd2law plan draft > <file>`, writing to a temporary file outside the repository. It has one milestone per tag (or per month with `--by month`; only recent work: `--since v1.0` or `--since 2026-06-01`), one task per merged PR, and other commits grouped by author and week. Every task carries `commits`.
   b. Read the files listed on its `> docs:` line (ROADMAP, DEVPLAN, TODO, CHANGELOG) and the README. If `github:` was detected and `gh` works, also read `gh api repos/<o>/<r>/milestones?state=all` and `gh issue list --state all --limit 200`.
   c. Edit the draft. Give milestones and tasks real names. Merge or split tasks by moving hashes between `commits` lists, and keep every hash. Unfinished work with commits: drop `[x]` (it becomes doing). Planned work from the documents and issues: add todo tasks and future milestones with `due` and `owner`, plus acceptance criteria. Work done outside git: use `finished YYYY-MM-DD` (and `started`). Issues go in `refs #12`. Do not add `owner` where commits already say who did the work.
   d. Show the user the outline and wait for approval. Then run `wd2law plan import --dry-run <file>`, check its dates and owners, and run `wd2law plan import <file>`.
   e. Run `wd2law status` and check the milestones against the repository.
   Several repos: repeat steps 1-5 in each repo, then use `wd2law projects` and `wd2law report --all`.
6. Report what was created in 2-3 lines. $ARGUMENTS
