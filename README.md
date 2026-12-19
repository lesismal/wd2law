# wd2law

**English** | [简体中文](README.zh-CN.md)

**w**or**d** **to** **law** — project management for AI coding agents. A small Go CLI plus a few skills and slash commands that give Claude Code, Codex, Gemini CLI, Cursor, OpenCode, pi, Hermes and DeepSeek Harness the same workflow: roadmap → dev-plan → work sessions → handoff → done → report.

**Docs:** [lesismal.github.io/wd2law](https://lesismal.github.io/wd2law/) — install, commands, FAQ, the data spec.

- **Plain files in your repo.** `.wd2law/` holds milestones, tasks, sessions, decisions and an event log as Markdown/YAML/JSONL. Commit it and continue on another machine, or git-ignore it to keep it local.
- **Who, when, where.** Every record and event carries times, the human, the agent and the branch, never a machine name or a personal path.
- **Rules that hold.** `wd2law done` runs the project's build and tests and asks which acceptance criteria are met before it marks a task done. `wd2law doctor` flags records that parse but make no sense, such as a status word as a title or a task done with no session, and reports agent installs that drifted as one line per agent (`--verbose` lists the files). Optional Claude Code hooks bring the context into each new session and catch work done outside a session.
- **Work and code stay linked.** Sessions record the commits made in them. Commits made outside any session show up in `wd2law context`, and `wd2law task adopt` records them. Parallel agents claim tasks, and a claim is visible across git worktrees, so two agents do not pick the same task. Tasks and milestones can carry token budgets.
- **Token accounting.** `wd2law tokens` reads Claude Code, Codex, DeepSeek Harness and Hermes logs on your machine (counts only, never content). It breaks usage down by person, agent, model, code module, milestone, task and day, with optional cost estimates.
- **Several repos as one.** A workspace (`wd2law workspace`) lists member repos, so `status`, `context` and `report` view them together and `wd2law start <member>` starts work in one of them from the workspace root.
- **Cheap on tokens.** About 5 lines of workflow rules, 2 skills that load details only when needed, and short command prompts. The CLI prints only what the agent needs (`wd2law context`), and it computes all numbers and charts itself.
- **Slide-ready reports.** `wd2law report` writes a 16:9 HTML deck with these pages:
  - cover: period, scope and overall completion
  - executive summary: the conclusion, four KPIs, the remaining-work sparkline and next steps
  - milestone scorecard: status, progress, delivery and slip for every milestone
  - current milestone schedule: due date versus actual completion, one row per task
  - delivery table: open work plus the most recent completions
  - team and spend: contributors, open sessions, and tokens by agent, module and day
  - risks and next steps: what needs attention, and a closing takeaway
  - team pages (`wd2law team`) when there is team data: pipeline, where tasks stand, and each member's time, hand-offs, reviews and tokens
  - period comparison (`--compare`) as deltas on the summary page

  It also writes each chart as an SVG for PowerPoint, the deck itself as a native `.pptx` with editable shapes (`--format pptx`), plus Markdown/Mermaid and CSV.

  **Weekly and monthly reports.** `--period weekly|monthly` picks the last complete week or month and `--compare` puts the period before it next to it, in the deck, the Markdown and the JSON. A cron job therefore needs no dates:

  ```bash
  0 8 * * 1  cd ~/work/acme && wd2law report --period weekly  --compare --commit
  0 8 1 * *  cd ~/work/acme && wd2law report --period monthly --compare --commit
  ```

## Install

```bash
git clone https://github.com/lesismal/wd2law && cd wd2law && sh install.sh
```

The script builds the CLI with Go 1.25+ and runs `wd2law install`. That command finds the agents on your machine and installs skills and commands for each. Pick agents explicitly with `wd2law install --agent claude,codex`, or install into a single repo with `--project`. Claude Code and DeepSeek Harness keep the `/` menu short: `/wd2law` plus the daily commands (`start`, `note`, `save`, `continue`, `done`, `status`, `clean`, `team`, `spawn`, `loop`, `want`, `load`); every other command runs as `/wd2law <command>`. `wd2law uninstall` removes only the files wd2law wrote. Hooks are opt-in: `wd2law install --agent claude --hooks` adds Claude Code hooks, and `wd2law install --git-hooks` (run inside a repo) adds a `Wd2law-Task` commit trailer and links each commit to the open session.

| agent | commands | skills |
|---|---|---|
| Claude Code | `/wd2law-*` | `~/.claude/skills` |
| Codex | `/prompts:wd2law-*` | `~/.codex/skills` |
| Gemini CLI | `/wd2law-*` (TOML) | via `~/.wd2law/skills` |
| Cursor, OpenCode | `/wd2law-*` | via `~/.wd2law/skills` |
| pi | `/wd2law-*` | `~/.pi/agent/skills` |
| Hermes | say `wd2law-<name>` | `~/.hermes/skills/wd2law` |
| DeepSeek Harness (CLI and Desktop) | `/wd2law` + daily commands; the rest run as `/wd2law <command>` | `~/.dsh/skills` |
| T3 Code | `/wd2law-<name>` — every command is a skill the composer suggests | `~/.gemini/config/skills` (what its Antigravity threads load); `wd2law load --agent t3` adds its projects |

### Update

Once wd2law is installed, it updates itself:

```bash
wd2law update               # newest release, agent files, and this project
wd2law update --all         # … and every project registered on this machine
wd2law update --dry-run     # show what would change, write nothing
```

`update` does three things:
1. **The CLI.** It asks GitHub which release is the latest and replaces the program the way it was installed: a release archive is downloaded and checked against `SHA256SUMS`; a `go install` build is rebuilt with `go install …@vX.Y.Z` into the same folder; a build from a clone is left alone (pull and rebuild it). The new program then does steps 2 and 3, so they always run the new version's code. `--version vX.Y.Z` picks a release; `--no-self` skips this step.
2. **Agent files.** Every install recorded in `~/.wd2law/installed.json`, global or single-repo, is refreshed: changed files are overwritten, files no longer shipped are removed, and your own files at the same paths are skipped.
3. **Projects.** In the current project (`--all`: every registered one) it migrates `.wd2law/` when a release changes the data format and refreshes the rules block in `CLAUDE.md`/`AGENTS.md`/`GEMINI.md`. A file with uncommitted changes is skipped and listed. Nothing is committed: run `wd2law save "wd2law update"` in each changed project. `--self-only` skips this step.

`wd2law` and the session-start hook mention it, without going online, when the current project needs `wd2law update`.

From a clone you can also pull and run the installer again (`cd wd2law && git pull && sh install.sh`). Run outside a clone (for example piped from curl), the installer installs the newest `vX.Y.Z` tag with `go install`; set `WD2LAW_VERSION=v1.2.0` to install a given release.

## Use

Day to day you need eleven commands (`wd2law help`); everything else is in `wd2law help all`:

```bash
wd2law                       # where you are and what is next
wd2law start [task]          # start working; no task = the next ready one
wd2law note "progress"       # record progress
wd2law save ["note"]         # write the handoff and commit it; --all: every change, --proj: whole-project progress
wd2law continue [task]       # pick work back up: current session, your latest open/paused one, or the next ready task
wd2law done ["summary"]      # verify and finish the task, save the handoff, list cleanup
wd2law status                # progress overview
wd2law clean                 # archive closed and stale sessions, remove temp files
wd2law team [M|task] ["goal"]  # lead a team: this session becomes the lead of member sessions
wd2law spawn <member|role>   # in a team: your own agent's native subagent starts a member instead of wd2law
wd2law loop [M|task] ["goal"]  # run a team with no lead agent: wd2law merges, staffs roles, restarts agents
wd2law want "requirement"    # add a requirement to the queue the loop works through
wd2law load                  # after switching agent or account: add every registered project to Claude environments, Codex projects, DeepSeek Harness workspaces
```

In your agent, inside a repo:

Claude Code's `/` menu lists only the main command and the daily ones: `/wd2law`, `/wd2law-start`, `/wd2law-note`, `/wd2law-save`, `/wd2law-continue`, `/wd2law-done`, `/wd2law-status`, `/wd2law-clean`, `/wd2law-team`, `/wd2law-spawn`, `/wd2law-loop`, `/wd2law-want`, `/wd2law-load`. `/wd2law <command> [args]` runs any other command (`/wd2law init`, `/wd2law report`, `/wd2law plan M2`), and `/wd2law` alone shows where you are. You can also ask Claude in words ("record a decision", "plan milestone M2"); it runs the matching command itself.

| command | what it does |
|---|---|
| `/wd2law-init` | asks the project type, language and agents, then writes `.wd2law/` and the rules block in `CLAUDE.md`/`AGENTS.md`; in a repo with history it drafts the roadmap and dev-plan from git and the project's docs, with real dates and authors |
| `/wd2law-roadmap`, `/wd2law-plan` | milestones, then tasks with acceptance criteria |
| `/wd2law-start`, `/wd2law-continue` | start or resume work; continue checks first whether the task is already done |
| `/wd2law-note` | saves progress before a pause or a switch |
| `/wd2law-session`, `/wd2law-context` | the current session's progress (or list, pause, resume, close); the minimal context without starting anything |
| `/wd2law-task` | show, list or update tasks; the next ready task |
| `/wd2law-done` | verifies the task, marks it done, archives the session and lists cleanup |
| `/wd2law-save` | writes a handoff and commits `.wd2law/` (`--push` to share) |
| `/wd2law-status`, `/wd2law-report` | progress view, or a report deck |
| `/wd2law-projects` | every project registered on this machine: progress, milestone, sessions, tokens, last activity |
| `/wd2law-tokens` | token usage by person, agent, model, module, milestone, task or day |
| `/wd2law-log` | event history: what changed, who, when |
| `/wd2law-review`, `/wd2law-decide`, `/wd2law-clean`, `/wd2law-doctor`, `/wd2law-security`, `/wd2law-rules`, `/wd2law-install`, `/wd2law-update` | review, ADRs, upkeep, security scans, installing, updating or removing agent files |

The CLI works on its own too:

```bash
wd2law init --lang en --type service --agents claude,codex
wd2law plan draft > plan.md                # existing repo: milestones per tag, tasks per PR, from git
wd2law plan import --dry-run plan.md       # after editing: preview dates and owners, then import without --dry-run
wd2law ms add "Core API" --due 2026-12-20 --owner alice
wd2law task add M0 "Order endpoint" --due 2026-12-10 --accept "POST /orders returns 201"
wd2law start M0-T01
wd2law note "handler + tests done"
wd2law session checkpoint -m "auth next" --next "wire auth;load test"   # full form: next steps, blockers
wd2law done "orders shipped" --check all   # runs build/test when conventions.verify is on
wd2law task adopt --untracked --ms M0 "Hotfixes"   # record commits made outside any session
wd2law task set M0-T02 --budget 2M             # warn at 80% / 100% of a token budget
wd2law retro --since 2026-11-01                 # the period's numbers and the rules it proposes; --apply writes them
wd2law retro --since 2026-11-01                 # the period's numbers and the rules it proposes; --apply writes them
wd2law doctor --strict                         # record-quality checks fail CI too
wd2law security                                # secrets + dependency scanners; a fix task per new finding
wd2law save --push
wd2law save "release notes" --all          # commit every change in the repo with the handoff (was --code)
wd2law save --proj                         # handoff with the whole project's progress
wd2law save --proj-all                     # the same for every project registered on this machine
wd2law tokens --by person,module --since 2026-12-01
wd2law report --since 2026-12-01 --open
wd2law status --all            # every registered project
wd2law projects                # the same projects as a table; add|scan|remove|prune manage the list
wd2law load                    # put them all into the agent apps: Claude desktop environments (the signed-in account), Codex app projects, DeepSeek Harness workspaces; only adds; --agent claude,codex,dsh narrows, --dry-run shows what it would add
wd2law workspace init --name acme   # a directory of repos: add them, then view and drive them as one
```

`wd2law -h` (and `wd2law <command> -h`) prints help in Simplified Chinese with `--lang zh`, `WD2LAW_LANG=zh`, inside a `zh` project, or under a `zh_CN` locale. Reports (`wd2law report`, the deck, SVG and Markdown) are always in both Chinese and English, whatever `--lang` the project was initialized with.

### Teams

`wd2law team M3` turns the current session into the **lead** of a team of agent sessions. Members have roles that are the stages of the team's pipeline (default implement → review; `--pipeline impl,review,test`; `--mode router` for independent tasks). Each member works in its own git worktree, one branch per task.

```bash
wd2law team M3 "export feature" --pipeline impl,review   # lead session + team TM1
wd2law team staff                           # worktrees, branches and briefs for the ready tasks; no agent started
wd2law spawn dev1                           # your own agent's native subagent starts a member with its brief
wd2law team inbox --wait 10m                # messages and what waits on the lead
wd2law team merge                           # no-ff, dependency order; conflict or failed tests → undone, task sent back
wd2law done "export shipped"                # closes the team: members stopped, records imported, worktrees removed
```

A task that waits on another repo (`--deps api:M1-T03`) is not handed to a member until that repo finishes it, then turns ready by itself; `team status` and `loop status` name the one command that works the other repo (`wd2law -C ../api start M1-T03`). A team started with a milestone also takes in tasks added to it later, so a growing plan needs no `team add`.

`team staff` creates `host` members: wd2law prepares the worktree, branch, assignment and brief, and the lead's own agent starts each one with its **native subagent tool** — all the waiting briefs in the same turn, so they run concurrently (DeepSeek Harness `subagent`, `name` = member id; Claude Code's Agent tool; Codex subagents; Gemini CLI subagents; Hermes `delegate_task(tasks=[...])`). A member inherits the lead's preset and tools and does the whole task in its worktree. Use a new session or terminal only when the agent has no subagent tool.

Members run `wd2law team join TM1 dev1` (or just `wd2law start` when wd2law launched them), commit on their task branch and finish their stage with `wd2law done`: the task moves on to the next role's member, and finally to the lead's merge queue. Reviewers and testers pass with `wd2law done` or send back with `wd2law team review <task> --changes "..."`. Members message each other directly (`wd2law team msg rev1 "..."`, copied to the lead) or the lead. Only the lead writes the plans: members' progress reaches its records whenever wd2law runs there. Details: [team reference](content/skills/wd2law/references/team.md).

### Loop: long-running teams and a requirement queue

`wd2law loop` runs a team without a lead agent. The driver is a plain loop (no tokens while it waits): it merges what passed every stage, adds members for roles that have work, and starts their agents, each process doing one task stage with a fresh brief. Failing agents are retried with backoff and halted after a few failed turns. Work lands on `loop/TM<n>`; `wd2law loop land` merges it into your branch when you say so. There is no agent session in a loop to start native subagents, so wd2law launches the members itself (built in for claude-code and codex); when an agent session is present, prefer `team` + `team staff`.

```bash
wd2law want "CSV export" --prio high        # requirement R1
wd2law task add M3 "CSV writer" --accept "..."; wd2law want link R1 M3-T01
wd2law loop M3 --roles impl:2,review --for 8h   # foreground: run it in a terminal, tmux or nohup
wd2law loop status                          # driver, turns, requirements, what waits on you
wd2law loop stop; wd2law loop land          # merge loop/TM1 into the base branch (no push)
```

`wd2law loop --once` runs a single tick, for cron or an agent's own loop.

### Workspaces: several repos as one

A workspace is an optional layer above projects: a directory whose `.wd2law/workspace.yaml` lists the member repos. Every member stays a full wd2law project; the workspace views and drives them together.

```bash
wd2law workspace init --name acme     # in the directory that holds the repos
wd2law workspace add api web docs     # each one a wd2law project
wd2law status                         # a line per member and the combined totals
wd2law workspace show                 # plus each member's milestones and work in flight
wd2law context                        # what each member would do next
wd2law workspace loop --for 8h        # one loop per repo: each starts when it has ready work
wd2law start web:M2-T01               # start inside web, from here
wd2law task add M2 "Ship the SDK" --deps web:M2-T01   # a task that waits on another repo
wd2law report                         # portfolio deck over the members
```

`wd2law workspace loop` drives the whole workspace: every repo gets its own loop (with its own branch, members and merges), started only once that repo has work it can do now — so a repo that waits on another starts by itself when the other finishes. `--land` merges each finished repo's work into its base branch; without it, land each repo when you are ready (`wd2law -C api loop land`). A repo you lead by hand is left alone.

A task in one member can wait on a task in another: `wd2law task add M0 "..." --deps api:M0-T02`. It becomes ready when that task is done or dropped, `task show` prints each dependency with its status, and `doctor` (L08) reports one that stopped resolving. Inside a member repo the project always wins, so `wd2law status` there shows that project. `workspace.yaml` keeps member paths relative to the workspace root, so a checkout that keeps the layout shares it unchanged.

Bulk plans use `wd2law plan import plan.md` (format: [planning reference](content/skills/wd2law/references/planning.md)).

Joining a project midway: `wd2law plan draft` turns the git history into an outline. It has one milestone per tag and one task per PR, and every task carries its commits. The agent edits it with the roadmap, TODO and changelog files and adds the planned work. `plan import` then dates every finished task and milestone by its commits and tags and credits it to the commits' authors, so the burndown, Gantt and contributions show the real history. Re-running adds only what is new. With several repositories, onboard each one and view them together with `wd2law report --all` or as a workspace (`wd2law workspace`). The data format is described in [docs/spec.md](docs/spec.md).

## Develop

```bash
go test ./...
```

[ROADMAP.md](ROADMAP.md) and [DEVPLAN.md](DEVPLAN.md) describe the direction. Progress is tracked with wd2law itself in `.wd2law/`.

### CI and releases

GitHub Actions does not run on ordinary commits and pushes. It runs on tags and on demand:

| trigger | what runs |
|---|---|
| tag `vX.Y.Z` (formal version) | tests and coverage, then binaries for Linux, macOS and Windows (amd64 and arm64). They are published as a GitHub release with `SHA256SUMS`. |
| any other `v*` tag, e.g. `v0.3.0-rc1` | tests and coverage only |
| Actions → CI → Run workflow | tests and coverage on any branch |

The tests run with `-race` on Linux and macOS. The coverage total and the 20 least-covered functions appear on the run's summary page. The full HTML report is in the `coverage` artifact.

```bash
git tag v0.2.0 && git push origin v0.2.0   # release
sh scripts/build-release.sh 0.2.0 dist     # same archives, built locally
```
