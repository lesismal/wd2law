# wd2law data spec (schema v1)

**English** | [简体中文](spec.zh-CN.md)

## Scopes

| scope | location | content |
|---|---|---|
| global | `~/.wd2law/` (`$WD2LAW_HOME`) | `projects.json` registry of this machine's projects (`wd2law projects`; a project registers itself on first use), `installed.json` install manifest, `skills/` for agents without native skills, `reports/` portfolio decks |
| workspace | `<workspace>/.wd2law/` | optional: `workspace.yaml` lists member repos; `status`, `context` and `report` view them as one |
| project | `<repo>/.wd2law/` | everything below |

The project is found by walking up from the current directory to the nearest `.wd2law/project.yaml`. A workspace is found the same way by `.wd2law/workspace.yaml`, and only when no project contains the directory: a project always wins.

## Layout

```
.wd2law/
  project.yaml                 project
  README.md                    generated overview (never edit)
  plans/<M>/_milestone.md      milestone
  plans/<M>/T<nn>.md           task <M>-T<nn>
  sessions/active/<S>.md       open / paused session
  sessions/archive/YYYY-MM/    closed sessions
  decisions/D<nnn>-<slug>.md   ADR
  teams/TM<n>.md               team (wd2law team), written by its lead
  requests/R<n>.md             requirement (wd2law want)
  handoff.md                   last handoff (wd2law save)
  events/YYYY-MM.jsonl         append-only event log
  usage/YYYY-MM.jsonl          token usage, appended by everyone
  rules/project.md             project rules (synced into CLAUDE.md / AGENTS.md / GEMINI.md)
  reports/                     generated reports       (git-ignored)
  reports/security/latest.*    last `wd2law security` report (git-ignored)
  .gitattributes               *.jsonl merge=union (git merges appended logs line by line)
  local/state.json             this checkout's current and past sessions (git-ignored)
  local/usage-cursor.json      what this checkout has already counted (git-ignored)
  local/{sessions,events,usage}/  a team member's own records, until its lead imports them (git-ignored)
```

One record per file and monthly append-only logs keep git merges between collaborators conflict-free. The logs are merged with git's union driver, and `wd2law` still tolerates conflict markers in them.

Shared data never names a machine. Everything that is specific to one copy of the repository (the current session, the sessions started here, the usage cursor, task claims) lives in that checkout's git-ignored `local/` or in the git common dir. Each clone and each worktree is its own checkout.

To keep the state private, add `/.wd2law/` to the repo's `.gitignore`. `wd2law save` then writes the handoff but commits only the rules files, and the state stays in this checkout.

## Paths

Shared files are committed and read by every collaborator, so they never store one person's absolute paths. When wd2law writes a shared file:
- paths inside the project become relative to the project root, and the root itself becomes `.`;
- other paths under a home directory become `~/…`. This covers the current user's home and the `/Users/<name>`, `/home/<name>` and `C:\Users\<name>` forms from any machine.

This applies to records, notes, handoffs, events and usage. `local/` keeps absolute paths because it is this checkout's own state.

## Workspace

An optional layer above projects: one directory whose repos are viewed and driven as one.

```
<workspace>/.wd2law/
  workspace.yaml               the members (wd2law workspace)
  reports/                     generated decks        (git-ignored)
```

`workspace.yaml` (schema v1) holds `name`, `language`, `created_at`, `created_by` and `members[]`; each member has a `name`, which defaults to the member's project name, and a `path` relative to the workspace root (`~/…` for a member under the home directory), so every checkout that keeps the layout shares the file unchanged. A directory that has both `workspace.yaml` and `project.yaml` is a project. A member that is not there is reported as missing rather than failing the command.

`wd2law workspace init|add|remove|list|show` manages it. `add` requires the directory to be a wd2law project and registers it in this machine's registry as well, so `projects`, `load` and `report --all` see it too. In a workspace root:

- `status` and `wd2law workspace list` print a line per member and the combined totals;
- `wd2law workspace show` adds each member's milestones and the work in flight;
- `context` prints what each member would do next;
- `report` writes a portfolio deck to `.wd2law/reports/<date>/portfolio.html`;
- `start <member>[:<task>]` runs the usual start inside that member's repo, so a workspace is driven from one place;
- `loop [M...] ["goal"] [--for 8h | --once] [--land]` supervises one loop per member repo: each tick it advances the loop a repo already has and starts one where work is ready now. Readiness goes through the workspace, so a repo whose task waits on another repo is left alone until that repo is done, and starts by itself then. A repo led by hand (a team, not a loop) is left alone; a loop that was stopped is resumed when new work arrives; `--land` also merges each finished repo's integration branch into its base branch. `workspace loop status` shows every repo's loop, `workspace loop stop` stops them all. Each repo keeps its own team, branch and members: the supervisor schedules, it does not merge across repos.

A task dependency may name a member's task instead of one here: `wd2law task add M0 "..." --deps api:M1-T03` (member name, or its path in the workspace, then `:`, then the task id). Readiness counts that task as met only when it is done or dropped, `task show` prints each dependency with its status, and `task add`/`task set` refuse a reference that does not resolve. The `start` warning and the report's waiting list follow it too. `doctor` reports a reference that has stopped resolving as L08. A reference belongs to the task, not to `workspace.yaml`.

## Records

Markdown files with YAML frontmatter. Every record carries the common fields:

| field | meaning |
|---|---|
| `id`, `title`, `status` | identity and state |
| `owner`, `assignees`, `reviewer` | people (member ids) |
| `planned_start`, `due` | plan, `YYYY-MM-DD` |
| `started_at`, `finished_at` | actual, RFC 3339 with offset |
| `estimate`, `actual` | e.g. `4h`, `1h30m` (actual is computed from sessions) |
| `budget` | token or cost limit: `500k`, `2M`, `$5` (warnings only) |
| `refs` | related ids, commits, PRs, URLs |
| `created_at`, `created_by`, `updated_at`, `updated_by` | stamped by the CLI |

Extra fields: milestone `order`; task `milestone`, `deps`, `actual_min`, `commits`, `claim {by, actor, branch, session, at}`; session `intent`, `tasks`, `actor`, `branch`, `last`, `next`, `blockers`, `start_commit`, `commits`.

Conventions wd2law itself reads (`project.yaml` `conventions`; not copied into the rules block): `verify` (`true` makes `done` run `build` then `test` and confirm acceptance criteria; new projects default to true), `verify_timeout` (default `10m`), `claim_ttl` (default `24h`), `commit_trailer` (`false` turns off the `Wd2law-Task` trailer). `lint: {ignore: [L04], stale_days: 7}` tunes `wd2law doctor`'s record checks.

## Claims, commits and record checks

- `session start` claims its tasks. The claim is written to the task and to `<git common dir>/wd2law/claims.json`, so the repository's worktrees see each other before `.wd2law/` is committed. A live claim held by a session of another checkout makes `session start` fail unless `--steal` is given. A claim ends when the session closes, when the task is done or dropped, or after `claim_ttl` without session activity. Worktrees check and write the claims under a lock (`<git common dir>/wd2law/shared.lock`), so two sessions starting at once cannot both claim one task; a lock left by a process that died is broken after 10 seconds.
- Commits: `checkpoint` and `close` link the session's own commits (`start_commit..HEAD`, author = `git config user.email`, no merges, not only `.wd2law/` changes) to the session and its tasks. A commit counts as untracked when it is in none of those lists, has no `Wd2law-Task` trailer, and falls outside every session window (a window runs until 1 hour after the session closes). `wd2law task adopt` turns such commits into a finished task.
- `wd2law doctor` record checks: L01 title, L02 dates, L03 done without evidence, L04 no acceptance criteria, L05 decision sections, L06 untracked commits, L07 stale, L08 cross-repo dependency that does not resolve. Rule ids are stable, and new rules get new ids.
- `wd2law doctor` also checks the agent installs wd2law wrote, and `wd2law install --dry-run` previews them. Both print **one line per install** (`claude@global: 12 outdated, 1 missing`, `claude: 37 files (0 new, 2 changed, 35 unchanged)`) rather than one line per file: a drifted machine costs a few lines instead of hundreds. `--verbose` prints every file; `doctor --json` keeps every problem in `problems`.

## History (joining a project midway)

`wd2law plan draft` prints the git history as a `plan import` outline. It makes one milestone per tag reachable from HEAD (else per month), one task per first-parent merge or squashed `(#N)` PR, and groups other commits by author and ISO week. It leaves out commits already on tasks and writes nothing. The agent edits the outline; `plan import [--dry-run]` creates it.

- A task's `commits` attribute fills `commits`, `started_at` (first commit), `finished_at` (last commit, done tasks), `owner` (author with most commits) and `assignees` (all authors). Authors become members by email key. `[bot]` authors are skipped. A `Co-Authored-By` naming an agent (Claude, Codex, Gemini, Cursor, OpenCode, DeepSeek, Hermes) makes that agent the event's actor. `started`/`finished` attributes take precedence.
- A milestone's `tag` attribute adds `tag:<name>` to its `refs`; a done milestone finishes at the tag's date. A new milestone's status, dates and owner otherwise follow its tasks.
- Status: `[x]`/`status done` → done; `commits` without it → doing; else todo.
- History events: besides `task.add` (now, by the importer), each task with history gets a `task.status` event at its `finished_at` (done) or `started_at`, `by` its owner, `meta {source: git|doc, imported_by, commits}`. A new milestone with history gets `ms.status` events at its start and finish, `meta.source: history`. These events go into the log file of their own month. `task adopt` works the same way: owner from the commits' authors, plus a `task.status` event at the last commit.
- Idempotent: existing records are never changed. A heading matching an existing milestone by id, title or tag appends to it. A task is skipped when its id exists, its title exists in that milestone, or a commit of it is already recorded. Every attribute, revision and tag is checked before anything is written. `--dry-run` imports into a scratch copy and prints the result.
- Burndown: a task enters the scope at the earliest of `created_at`, `started_at` and `finished_at`.
- `init --detect` also reports `tags`, `authors` (names and commit counts; emails are never shown), `plan_docs` and `github`.

Task body: `## Acceptance` list, then timestamped notes `- YYYY-MM-DD HH:MM <member>: text`.

## Versions and upgrades

`project.yaml` `schema_version` is the data format. Every release since v1.0.0 writes schema 1, and `wd2law update` supports data written by v1.0.0 and later.

- A wd2law older than the data refuses to open it and says to run `wd2law update`.
- A wd2law newer than the data reads it (`wd2law`, `context`, `status`, `log`, `projects`, `doctor`, `rules`, the session-start hook) but refuses every command that writes until `wd2law update` has migrated it, so two formats never mix in one repository.
- `wd2law update` runs, per project, the migrations from the project's schema to the current one in order (each sets `schema_version` when it succeeds), then the repairs that bring files wd2law generates up to this version (today: the rules block). A step whose files have uncommitted changes is skipped and listed, and a skipped migration stops the later ones. Nothing is committed.
- `wd2law update --json` prints `{from, to, latest, method, replaced, installs: [{install, written, stale, error}], projects: [{name, path, schema, applied: [{step, files}], pending, skipped: [{step, reason}], error}], note}`. `method` is `release`, `go` or `source`; with `--dry-run` steps are listed under `pending`.

- `wd2law load` adds every registered project that is missing to each agent app's own list, and never changes or removes an entry: the Claude desktop app's environments of the signed-in account (`ccd-session-presets.json` in the app's data directory, account from its `config.json`; a new environment takes the settings of the account's last-used one), the Codex app's projects (app-server `project/list` and `project/create`, through the running app server's `app-server proxy`, else a `codex app-server` of its own; idempotency key `wd2law:<hash of the path>`) DeepSeek Harness's workspaces (`~/.dsh/storages/workspace.json`) and T3 Code's projects (`t3 project add <dir>`, T3's own `~/.t3`; it is a control plane whose threads run Claude Code, Codex and others, and its Antigravity threads load global skills from `~/.gemini/config/skills`, where `install` puts them — one skill per command, since T3 lists skills, not commands). An app that is not installed is skipped. `--json` prints `[{app, store, account, added, present, skipped, error}]`; any error exits non-zero.

## IDs

Milestones `M0, M1, …`; tasks `M1-T01, …`; sessions `S<yyyymmdd-hhmmss>` (the start time, moved on a second while another worktree of the repository has used it; the ids used are kept in `<git common dir>/wd2law/sessions.json`); decisions `D001, …`; requirements `R1, …` (from a counter in `<git common dir>/wd2law/requests.json`, so members' and the lead's never collide); teams `TM1, …`; team members `dev1`, `rev1`, `qa1`, … (unique within a team).

## State machines

- milestone: `planned → active → done | dropped` — automatic: first task started → active; all tasks done/dropped → done; a task reopened → active.
- task: `todo → doing → review → done`, plus `blocked`, `dropped`. Entering doing stamps `started_at` and defaults owner/assignee to the actor's human; done stamps `finished_at` and `actual`.
- session: `open ⇄ paused → closed → archived`. One current session per checkout.
- requirement: `new → planned → done`; also `planning`, `parked`, `rejected` (`want park|drop`, `want reopen` back). `want link` makes it planned; it is done once every linked task is done (dropped ones aside, at least one done).
- team: `running → closed`. A task in a team moves through the pipeline's stages, then `merge` (waiting for the lead) and `done` (merged); a later stage, or a failed merge, sends it back to the first stage.
- decision: `proposed → accepted → superseded`.

## People and actors

`project.yaml` `members`: `{id, name, kind: human|agent, role, key, aliases}`. The human comes from git:
- `key` is a short hash of `user.email`; the email itself is never stored. A person is matched by `key` first, so they are one member on every machine.
- A different `user.name` from the same person is kept in `aliases`. Two people who share a name but not an email become separate members (`alice`, `alice-2`).
- A member added by name (`--owner bob`) takes Bob's key the first time Bob acts.

The agent comes from `--agent`, `$WD2LAW_AGENT`, `$AI_AGENT` or agent-specific environment variables (Claude Code, Codex, Gemini CLI, OpenCode, Cursor, Hermes, pi, DeepSeek Harness). Agent names are normalized (`claude` → `claude-code`, `deepseek-harness` → `dsh`, …), so one agent is one member. Agents get ids `agent:<name>` and are counted separately in reports.

## Security scan

`wd2law security [--ms M] [--no-secrets] [--no-deps] [--dry-run] [--json]`:
- Secrets: the files git tracks plus untracked files it does not ignore (a directory walk without git), `.wd2law/` included, except `local/` and `reports/`; binary files and files over 2 MiB are skipped. Rules: S01 private-key, S02 aws-access-key, S03 github-token, S04 slack-token, S05 ai-api-key, S06 google-api-key, S07 stripe-live-key, S08 jwt, S09 secret-assignment, S10 url-credentials. S09 and S10 skip placeholders, and S09 skips low-entropy values. A line containing `wd2law:allow` is skipped. Output and records show only a redacted preview, never the value.
- Dependencies: `conventions.security` is a command to run (`off` disables the step). Without it, scanners are picked by project files: `go.mod` → govulncheck, npm/pnpm/yarn lock files → `audit`, `requirements.txt`/`pyproject.toml` → pip-audit, `Cargo.lock` → cargo audit, `Gemfile.lock` → bundle-audit. A scanner that is not installed is skipped. A non-zero exit gives one V01 vulnerable-dependency finding per advisory id (GO-, GHSA-, CVE-, RUSTSEC-, PYSEC-). A non-zero exit with no advisory id is a scanner error. The timeout is `conventions.verify_timeout`.
- Each finding has a fingerprint (rule, file and value, or scanner and advisory) that a line move does not change. Its fix task carries the ref `sec:<fingerprint>`. A finding with no task is `new`. One whose task is open is `open`, and one whose task was dropped is `accepted`. One whose task is done but that is found again is `regressed`. Each `new` or `regressed` finding gets a todo task with acceptance criteria and a `security.finding` event. The task goes in `--ms`, else `conventions.security_ms`, else the first active milestone, else the first planned one. If there is none, a "Security" milestone is created. Every run writes `reports/security/latest.md` and `latest.json` and logs a `security.scan` event. It also lists open fix tasks whose finding is gone. `--dry-run` writes nothing.
- Exit code 1 when any finding is not `accepted`, or a scanner failed. Rule ids are stable, and new rules get new ids.

## Events

`{ts, by, actor, branch, kind, id, from, to, note, meta}` — `by` is the human member, `actor` is `human` or `agent:<name>`, `meta` (optional) holds details such as `verify`, `verify_reason`, `checked`, `commit`, `commits`. Kinds: `project.init|update`, `ms.add|update|status`, `task.add|update|status|adopt|claim`, `session.start|checkpoint|resume|status|close`, `decision.add|status`, `verify`, `commit`, `save`, `report`, `security.scan|finding`, `want.add|link|prio|park|drop|reopen|done`, `loop.start|stop|pause|resume|halt|land`, `team.start|add|assign|join|pickup|submit|approve|changes|note|msg|merge|stop|close` (`meta.team`, `meta.member`; members' are written by the lead with the member's time and actor). Reports derive contributions from events and session durations; the team page counts each team's `team.*` events (by `meta.team` and `meta.member`) and its lead's and members' sessions and usage. Events imported from history carry their own time (see History).

## Token usage

`wd2law tokens sync` reads the agents' own local logs and records only counts and touched file paths, never message content. It runs automatically on `session checkpoint|pause|close`, `done`, `save`, `report` and `tokens`. Set `WD2LAW_NO_USAGE=1` to turn that off.

| agent | source | granularity |
|---|---|---|
| Claude Code | `~/.claude/projects/<encoded cwd>/**/*.jsonl` (`$CLAUDE_CONFIG_DIR`) | per model call, deduplicated by message id; files from tool inputs |
| Codex | `~/.codex/sessions/**/rollout-*.jsonl[.zst]`, `archived_sessions/` (`$CODEX_HOME`) | per `token_count` event; files from `apply_patch` |
| DeepSeek Harness (CLI and Desktop) | `~/.dsh/sessions/*/*/session.v4.jsonl.zstd` (`$DSH_HOME`) | per assistant message; files from `edit`/`write` calls |
| Hermes | `~/.hermes/state.db` `sessions` table via the `sqlite3` CLI (`$HERMES_HOME`) | per session, as deltas between syncs |
| others | `wd2law tokens add --in N --out N [--cache-read N] [--cache-write N] [--model M] [--task ID] [--module X] [--agent A]` | manual |

Only calls whose working directory is inside the project count. A per-checkout cursor makes syncs incremental and repeatable without double counting.

Record (hourly aggregate): `{ts, agent, src, model, by, branch, session, tasks, ms, module, in, out, cr, cw, reason, n, manual}`. `in` is uncached input; `cr`/`cw` are cache reads and writes; total = in + out + cr + cw.

Attribution:
- **person**: the owner of the wd2law session that was running in this checkout at that time, otherwise this checkout's git user.
- **session, tasks, milestone**: that session, its tasks and the first task's milestone. Usage is split evenly when a session covers several tasks.
- **module**: files touched in the same user turn, mapped through `project.yaml` `modules: {name: [globs]}`. Otherwise the folder is used: the top-level folder, or two levels under `internal/`, `pkg/`, `cmd/`, `src/`, `apps/`, `packages/` and similar. Usage is split evenly over the modules in a turn. Turns without files are recorded as `-` (unattributed).

Cost: optional `pricing: {<model prefix>: {in, out, cache_read, cache_write}}` in USD per million tokens. wd2law ships no default prices.

## Teams

`wd2law team [M|task...] ["goal"]` starts a team; the current session becomes its lead (session `role: lead`). Members are sessions in their own git worktrees (`conventions.team_worktrees`, default `../<repo>-team/TM<n>-<member>`), each on its own branch `team/TM<n>/<member>` between tasks and on `team/TM<n>/<task>` while working on a task.

- Record `teams/TM<n>.md`: common fields plus `lead` (session), `mode` (`team` | `router`), `pipeline`, `branch` (integration branch), `scope`, `auto`, `members: [{id, role, agent, model, launch: self|host, branch, worktree, sessions, status}]`; the body is the team's log, and on close its summary, tasks and messages.
- Tasks get `stage` while a team runs them; sessions get `team`, `role`, `member`; token usage records get `team`, `role` (`wd2law tokens --by team,role`).
- Live state: `<git common dir>/wd2law/teams/TM<n>/` — `team.json` (members, tasks with stage, owners per stage, branch, commits, notes; the activity log), `mail.jsonl`, `briefs/<member>.md`, `logs/<member>.log`. Every worktree of the repository sees it at once; changes are made under `shared.lock`. A team lives on one machine.
- Single writer: only the lead's checkout writes `plans/`, `teams/`, `project.yaml`, `README.md` and `handoff.md`. In a member's checkout those writes are refused, and its sessions, events and usage go to its git-ignored `local/`. Members' activity reaches the lead's records whenever wd2law runs in the lead's checkout; the member's own records are imported when it is stopped or the team closes.
- Staffing: `team staff [--roles role:n]` builds, as launch `host` members, one member per ready task for every pipeline stage that has work and lacks a member — worktree, branch, assignment and brief. `team --roles` (or `conventions` defaults) seeds the per-stage counts, `conventions.team_max_parallel` (default 3) caps the members waiting to start, and a second run adds only what is missing. It starts no agent.
- Launching: the default is the lead's own agent's native subagent tool. `team staff` creates `host` members and prints one brief each; the lead starts every waiting brief with that tool, all in the same turn, so they run concurrently — DeepSeek Harness `subagent` (`name` = member id; the tool has no `cwd` argument, the brief's first command `cd`s into the worktree), Claude Code's Agent tool, Codex subagents, Gemini CLI subagents, Hermes `delegate_task(tasks=[...])` — giving each the brief verbatim and the full preset and tools. A new session or terminal is the fallback when the agent has no subagent tool. `team add` starts a member's agent in the background with `conventions.team_launch_<agent>` or `team_launch` (placeholders `{brief}`, `{dir}`, `{team}`, `{member}`, `{agent}`, `{model}`; built-in for claude-code and codex, without any permission bypass), in the worktree, with `WD2LAW_TEAM` and `WD2LAW_MEMBER` set, at most `conventions.team_max_parallel` (default 3) at once — the fallback for an agent with no native subagent, or an unattended run. A member is started again when work or a message reaches it and its agent is not running. `wd2law spawn` re-prints one `host` member's brief.
- Messages go to a member, `lead` or `@all`; with `conventions.team_cc` (default true) the lead gets a copy of messages between members.
- Cross-repo dependencies: a task may wait on a task in another repo of the workspace (`task add M0 "..." --deps api:M1-T03`). The team reads that repo's status whenever it checks readiness, so the task is not handed out while the other repo is unfinished and becomes ready by itself once it is done — nobody adds it again. `team status` and `loop status` list each such wait with the one command that works the other repo (`wd2law -C ../api start M1-T03`), and a loop staffs the member and starts the turn on its next tick.
- Scope by milestone: a team started with a milestone takes in tasks added to that milestone later on its next `team status` (lead) or loop tick, so a plan that grows while the team runs needs no `team add`.
- `done` in a member's checkout ends its stage: clean tree, no `.wd2law/` change on the branch, commits ahead (first stage), acceptance confirmed (first stage), verify; then the task goes to the next stage's member or to `merge`. `team merge` merges with `--no-ff` in dependency order and verifies; on a conflict it aborts, on a failed verify it resets the integration branch to before that merge (`git reset --keep`), and either way the task goes back to its first stage with the reason. A merged task is done, with its commits and the merge commit.

## Loop

`wd2law loop [M|task...] ["goal"]` runs a team with no lead agent: the driver (a plain loop in the lead's checkout, the team's only record writer) does what is deterministic, and agents only do task stages. There is no agent session here to hand native subagents a brief, so the loop adds `self` members and starts their agents itself with the launch templates (built in for claude-code and codex); `--once` lets an agent's own loop (Claude Code `/loop`, a DSH schedule, cron) drive the ticks. An agent session that wants native subagents uses `team` + `team staff` instead.

- Record `requests/R<n>.md`: common fields plus `prio` (`high` | `normal` | `low`), `kind`, `ms`, `tasks` (linked tasks), `source` (who asked; `TM<n>/<member>` for a member); the body is the requirement. Tasks get `req`. A member's `want` goes to the live `intake` and the driver records it.
- Without a team, `loop` starts one with `--auto`, open (`open: true`: it does not ask to close when its tasks are merged), on a new integration branch `loop/TM<n>` cut from the current branch, which becomes `base`. With a team led here, it takes it over.
- A tick: apply members' activity; turns (below); stop if asked or past `--for`/`--until`; unless paused: record intake, take the tasks of planned requirements into the team (with their priority), merge (`team merge`, when the lead's checkout is clean on the integration branch), close finished requirements, add a member for each pipeline role whose ready work outnumbers its members, up to `--roles role:n` (default 1), and start every self-launched member that has work. The driver waits `--tick` (30s) or until the team's live state changes; `--once` runs a single tick.
- Turns: in an open team a self-launched member does one task stage per process (`conventions.team_turn_tasks=many` turns that off). A turn that ends with no `submit`, `approve`, `changes`, `note` or `msg` failed: the member is retried after `team_retry` (1m) doubled per failure; after `team_crash_limit` (3) in a row it is stopped, its tasks freed, and its role halted (no new member) until `loop resume`. A turn running past `team_turn_timeout` (45m) is stopped. Each turn is a line of `turns.jsonl`: `{member, role, task, started, ended, progress, end: exit|timeout|stopped}`.
- Live state adds to `team.json`: `open`, `base`, `roles`, `intake`, and `loop` (`pid`, `host`, `started`, `beat`, `ticks`, `until`, `agent`, `model`, `paused`, `stop`, `stopped`, `halted`, `told`, `merged`, `turns`); members get `progress`, `turn_from`, `fails`, `retry`, `kill`, `turn_task`; tasks get `prio`. One driver runs a team at a time: another `loop` is refused while the recorded pid lives (or, from another host, while its beat is under 2 minutes old).
- `loop land [--into B]` merges the integration branch into `base` with `--no-ff` in a temporary worktree, then fast-forwards the integration branch to it; never pushes. `team close` (`done`) is refused while a driver runs.

## Retro

`wd2law retro [--since D] [--until D] [--apply] [--json]` looks back over a period (default: the last 28 days) and proposes project rules from what actually happened: verify failures and skips, tasks without acceptance criteria, tasks done without evidence, commits outside tasks, overdue tasks, stale work, bad titles and cross-repo dependencies that stopped resolving. Everything comes from the records (`task.status` and `verify` events, the lint findings L01–L08), so a retro is reproducible and needs no model.

It prints the period's stats and each proposal with its evidence (`S01`–`S09`); `--json` prints `{project, since, until, stats, suggestions}`. `--apply` writes the proposals into `.wd2law/rules/project.md` as a `## Retro` section, replaces an earlier one so repeated retros do not pile up, and syncs the managed block in CLAUDE.md / AGENTS.md / GEMINI.md. Without `--apply` nothing changes: the loop is retro → human review → rules.

## Time

Timestamps are RFC 3339 instants. Every date wd2law derives — today, due and overdue, burndown, daily usage, hourly usage buckets and the monthly log files — is computed in the project's time zone, `project.yaml` `timezone`. That zone is an IANA name or an offset, and `init` sets it from the machine or from `--tz`. So collaborators in different zones see the same days. A project without `timezone` uses its `created_at` offset.

`WD2LAW_NOW` (RFC 3339) overrides the clock — for tests, demos and back-filling past work.
