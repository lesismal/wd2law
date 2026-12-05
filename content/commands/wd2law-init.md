---
description: Set up wd2law project management in this repo (asks a few questions)
argument-hint: "[notes]"
---
1. Run `wd2law init --detect` and read the result.
2. Ask the user, in one message, only what detection could not settle: project type (library|service|web-app|cli|monorepo|docs|generic), language for records (zh|en), which agents they use (claude,codex,gemini,cursor,opencode,pi,hermes,dsh), and test/build/branch conventions if missing. Offer the detected values as defaults.
3. Run `wd2law init --type T --lang L --agents a,b [--name N] [--desc D] [--conv test=...] [--conv build=...] [--conv branch=...]`.
4. Existing code (not empty): draft a roadmap from README, TODO/FIXME and git history, show it, and on approval import it with `wd2law plan import -` (format: wd2law skill, references/planning.md).
5. Report what was created in 2-3 lines. $ARGUMENTS
