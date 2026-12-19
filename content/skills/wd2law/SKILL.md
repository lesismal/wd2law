---
name: wd2law
description: Project management through the wd2law CLI — roadmap, milestones, tasks, work sessions, handoffs between people/agents, progress. Use when the repo has a .wd2law/ directory, or the user mentions wd2law, roadmap, dev-plan, milestones, progress, handoff, or continuing previous work.
---
# wd2law

State lives in `.wd2law/` and changes only through the `wd2law` CLI. Never read or edit those files directly: the CLI prints exactly what you need, compactly. Reply to the user in the project's language (`wd2law context` shows the project).

Typed as `/wd2law [command] [args]` (Claude's main menu entry): with no command, run `wd2law` and relay the context in a few lines. With one (`init`, `report`, `decide`, `plan M2`…), follow the `wd2law-<command>` command with the rest as its arguments: invoke it if your agent has it (hidden from the menu, still callable), else read `commands/<command>.md`. A command with no such file is a CLI command: run `wd2law <command> [args]`.

In a team (`wd2law` shows `team TM…` or `TM…/<member>`), the daily commands act for the team: see references/team.md.

When a command hands you several independent briefs or next steps (`team staff` briefs, `spawn`, independent `continue` items), start them with **your own agent's native subagent tool** — all in the same turn, so they run concurrently — not one after another, and not a new terminal. DeepSeek Harness: `subagent`, one call per member, `name` = the member id (the brief's first command is `cd <worktree>`; the tool has no `cwd` argument). Claude Code: the Agent tool. Codex: subagents. Gemini CLI: subagents (`@generalist`). Hermes: `delegate_task(tasks=[...])`. Use a new session or terminal, or wd2law's own background launch (`team add`, `loop`), only when the agent has no native subagent or the run must be unattended.

Flow: `wd2law` (the context) → `wd2law start [task]` (or `wd2law continue` to pick up an open or paused session) → work → `wd2law note "progress"` → `wd2law done "summary" --check all` (runs build/test when enabled, then saves the handoff itself; do its cleanup list) → `wd2law save` only to save again or `--push`. These are short forms of `context`, `session start`, `session checkpoint -m`; the full commands keep every flag (`--next`, `--blocker`, `--steal`…), listed by `wd2law help all`.

| need | command |
|---|---|
| where are we / resume | `wd2law context`, `wd2law status`, `wd2law continue [task]` |
| sessions | `wd2law session show [id]`, `session list`, `session pause`, `session resume ID`, `session close` |
| milestones | `wd2law ms add "T" --due D --owner who`, `ms set M --status S`, `ms show M` |
| tasks | `wd2law task add M "T" --due D --accept "..." [--budget 2M] [--deps api:M1-T03]`, `task set ID --status S --note "..."`, `task show ID`, `task next` |
| work done outside a session | `wd2law task adopt <commit\|a..b\|--untracked> --ms M "T"` |
| many at once | `wd2law plan import - [--dry-run]` (outline on stdin) |
| joining a repo with history | `wd2law plan draft > plan.md` → edit → `plan import --dry-run plan.md` → `plan import plan.md` (references/planning.md) |
| decisions | `wd2law decide "T" --context .. --decision .. --consequences ..`, `decide list`, `decide rm <D>` (a mistaken record) |
| history | `wd2law log -n 20 [--id X]` |
| retro / rules | `wd2law retro [--since D]` proposes project rules from what happened (verify, acceptance, evidence, commits, overdue); show them to the user and, once agreed, `wd2law retro --apply` writes them to the project rules and syncs the block |
| token usage | `wd2law tokens [--by person,agent,model,module,ms,task,day]`, `tokens add --in N --out N` |
| report / slides | `wd2law report` (see the wd2law-report skill) |
| team of agents | `wd2law team [M\|task] ["goal"]` (this session leads), `wd2law team staff` (builds the members the ready tasks need), your own agent's native subagent tool starts each brief — all staffed briefs in the same turn, concurrently (`wd2law spawn <role>` re-prints one), `team status`, `team msg`, `team inbox [--wait]`, `team merge`, `done` closes it; a task waiting on another repo (`--deps api:M1-T03`) becomes ready by itself when that repo finishes, and `team status` names the command for it — references/team.md |
| long-running team, requirement queue | `wd2law want "..." [--prio high]`, `want link R<n> <tasks>`, `wd2law loop [M] ["goal"] [--for 8h]` (no lead agent: wd2law merges, staffs and restarts; `--once` for one tick), `loop status/pause/stop/land` — references/team.md (Loop) |
| other agent app or account | `wd2law load [--agent claude,codex,dsh] [--dry-run]`: after switching, adds every registered project to Claude desktop environments, Codex projects and DeepSeek Harness workspaces (only adds) |
| several repos as one | in a directory of repos, `wd2law workspace init --name acme`, `workspace add <dir>...` (each a wd2law project), then `status` / `context` / `workspace show` view them together and `wd2law start <member>[:<task>]` starts work inside that member; `report` writes a portfolio deck; `workspace remove`; `workspace loop [M...] [--for 8h]` starts one loop per repo as each gets ready work (`--land` merges each finished one), `workspace loop status/stop`. A task may wait on another repo: `task add M0 "T" --deps api:M0-T02` |
| installs, checks | `wd2law install [--agent a,b] [--dry-run] [--hooks] [--git-hooks]`, `uninstall`, `update [--dry-run] [--all]` (upgrade wd2law, refresh installs, migrate and refresh this project; when `wd2law` says the project needs it), `doctor` (✗ problems, ⚠ L01–L08 record quality), `security` (secrets S01–S10, dependency scanners V01; a fix task per new finding, `wd2law:allow` marks a false positive) |

Statuses — milestone: planned active done dropped; task: todo doing review done blocked dropped. Dates are YYYY-MM-DD. People: a name or `me`; agents are detected automatically (override `--agent <name>`).

Read only when needed:
- `references/planning.md` — splitting work, acceptance criteria, `plan import` format, joining midway (`plan draft`)
- `references/session.md` — session lifecycle and cleanup rules
- `references/handoff.md` — what a good checkpoint/handoff contains
- `references/team.md` — leading a team, or working as a member (when `wd2law` shows a team)
- `references/data.md` — file layout and fields (debugging only), including the optional workspace layer above projects
- `commands/<name>.md` — when the user types `wd2law-<name>` and your agent has no slash command for it
