# wd2law 数据规格（schema v1）

[English](spec.md) | **简体中文**

## 范围

| 范围 | 位置 | 内容 |
|---|---|---|
| 全局 | `~/.wd2law/`（`$WD2LAW_HOME`） | `projects.json`：本机项目注册表（`wd2law projects`；项目首次使用时自动注册）、`installed.json` 安装清单、供没有原生 skill 的 agent 使用的 `skills/`、`reports/` 多项目汇总幻灯片 |
| 工作区 | `<workspace>/.wd2law/` | 可选：`workspace.yaml` 列出成员仓库；`status`、`context`、`report` 把它们当作一个来看 |
| 项目 | `<repo>/.wd2law/` | 下文所述全部内容 |

从当前目录逐级向上查找，最近的 `.wd2law/project.yaml` 所在即为项目。工作区同样逐级向上找 `.wd2law/workspace.yaml`，且只有在没有任何项目包含该目录时才生效：项目优先。

## 布局

```
.wd2law/
  project.yaml                 项目
  README.md                    生成的总览（不要手改）
  plans/<M>/_milestone.md      里程碑
  plans/<M>/T<nn>.md           任务 <M>-T<nn>
  sessions/active/<S>.md       进行中 / 已暂停的 session
  sessions/archive/YYYY-MM/    已关闭的 session
  decisions/D<nnn>-<slug>.md   ADR
  teams/TM<n>.md               团队（wd2law team），只由主管写入
  requests/R<n>.md             需求（wd2law want）
  handoff.md                   最近一次交接（wd2law save）
  events/YYYY-MM.jsonl         只追加的事件日志
  usage/YYYY-MM.jsonl          token 用量，所有人追加
  rules/project.md             项目规则（同步到 CLAUDE.md / AGENTS.md / GEMINI.md）
  reports/                     生成的报告             （git-ignored）
  reports/security/latest.*    最近一次 `wd2law security` 报告（git-ignored）
  .gitattributes               *.jsonl merge=union（git 按行合并追加的日志）
  local/state.json             本工作目录当前和曾经的 session（git-ignored）
  local/usage-cursor.json      本工作目录已统计到的位置（git-ignored）
  local/{sessions,events,usage}/  团队成员自己的记录，等主管导入（git-ignored）
```

一个文件一条记录，加上按月只追加的日志，使协作者之间的 git 合并不会冲突。日志用 git 的 union 驱动合并，`wd2law` 也能容忍其中的冲突标记。

共享数据从不记录机器名。只属于某一份仓库副本的内容都放在该工作目录被 git 忽略的 `local/` 或 git common dir 中，包括当前 session、在此开始过的 session、用量游标和任务认领。每个 clone、每个 worktree 都是独立的工作目录。

若要让状态保持私有，把 `/.wd2law/` 加入仓库的 `.gitignore`。此时 `wd2law save` 仍会写交接，但只提交规则文件，状态留在本工作目录中。

## 路径

共享文件会提交到仓库，所有协作者都会读取，所以其中不保存任何人的绝对路径。wd2law 写入共享文件时：
- 项目内的路径改为相对项目根目录的路径，根目录本身写作 `.`；
- 其他位于用户主目录下的路径改为 `~/…`。这包括当前用户的主目录，也包括任何机器上 `/Users/<name>`、`/home/<name>`、`C:\Users\<name>` 形式的路径。

记录、备注、交接、事件和 token 用量都遵循这条规则。`local/` 是本工作目录自己的状态，保留绝对路径。

## 工作区

项目之上可选的一层：一个目录里的多个仓库当作一个来查看与推进。

```
<workspace>/.wd2law/
  workspace.yaml               成员仓库（wd2law workspace）
  reports/                     生成的汇总幻灯片       （git-ignored）
```

`workspace.yaml`（schema v1）含 `name`、`language`、`created_at`、`created_by` 和 `members[]`；每个成员有 `name`（缺省取成员的项目名）和相对工作区根的 `path`（位于主目录下时写作 `~/…`），布局相同的各份检出因此共用同一个文件。同时有 `workspace.yaml` 和 `project.yaml` 的目录按项目处理。成员不在本地时标记为缺失，而不是让命令失败。

用 `wd2law workspace init|add|remove|list|show` 管理。`add` 要求目录是 wd2law 项目，并顺带把它登记进本机注册表，`projects`、`load`、`report --all` 因此也能看到它。在工作区根目录下：

- `status` 和 `wd2law workspace list` 每个成员一行，并给出合计；
- `wd2law workspace show` 再加上每个成员的里程碑和进行中的工作；
- `context` 给出每个成员接下来要做什么；
- `report` 把汇总幻灯片写到 `.wd2law/reports/<日期>/portfolio.html`；
- `start <成员>[:<任务>]` 在该成员仓库里执行原来的 start，因此可以从一处推进整个工作区；
- `loop [M...] ["目标"] [--for 8h | --once] [--land]` 为每个成员仓库驱动一个 loop：每次 tick 推进已有的 loop，并在某个仓库现在就有就绪工作时为它启动一个。就绪判断经过工作区，所以等待别的仓库的任务所在的仓库会保持不动，对方完成后自动开始。由人手动带团队的仓库不动；停止过的 loop 在有新工作时自动恢复；`--land` 还会把已完成的仓库的集成分支合入它的基础分支。`workspace loop status` 查看各仓库的 loop，`workspace loop stop` 全部停止。每个仓库保留自己的团队、分支和成员：主管只做调度，不跨仓库合并。

任务依赖可以指向成员仓库里的任务：`wd2law task add M0 "..." --deps api:M1-T03`（成员名，或它在工作区里的路径，然后 `:`，然后任务 ID）。只有当那个任务完成或放弃时，本任务才算就绪；`task show` 会列出每个依赖及其状态，`task add`/`task set` 会拒绝无法解析的引用；`start` 的提示和报告的等待列表也据此计算。引用后来无法解析时，`doctor` 以 L08 报告。引用属于任务本身，不写进 `workspace.yaml`。

## 记录

带 YAML frontmatter 的 Markdown 文件。每条记录都有以下公共字段：

| 字段 | 含义 |
|---|---|
| `id`、`title`、`status` | 标识与状态 |
| `owner`、`assignees`、`reviewer` | 人员（成员 id） |
| `planned_start`、`due` | 计划，`YYYY-MM-DD` |
| `started_at`、`finished_at` | 实际，带时区偏移的 RFC 3339 |
| `estimate`、`actual` | 如 `4h`、`1h30m`（actual 由 session 计算得出） |
| `refs` | 相关 id、提交、PR、URL |
| `created_at`、`created_by`、`updated_at`、`updated_by` | 由 CLI 自动写入 |

额外字段：里程碑 `order`；任务 `milestone`、`deps`、`actual_min`、`commits`、`claim {by, actor, branch, session, at}`、`budget`（`500k`、`2M`、`$5`，只警告）；session `intent`、`tasks`、`actor`、`branch`、`last`、`next`、`blockers`、`start_commit`、`commits`。

wd2law 自己读取的约定（`project.yaml` 的 `conventions`，不写入规则区块）：`verify`（`true` 时 `done` 先执行 `build`、`test` 并确认验收标准；新项目默认 true）、`verify_timeout`（默认 `10m`）、`claim_ttl`（默认 `24h`）、`commit_trailer`（`false` 关闭 `Wd2law-Task` trailer）。`lint: {ignore: [L04], stale_days: 7}` 调整 `wd2law doctor` 的记录检查。

## 认领、提交与记录检查

- `session start` 认领任务：写入任务文件和 `<git common dir>/wd2law/claims.json`，同一仓库的多个 worktree 在提交 `.wd2law/` 之前也能互相看到。其他工作目录的 session 持有有效认领时，`session start` 会失败，加 `--steal` 才能接手。认领在以下情况结束：session 关闭；任务 done 或 dropped；session 超过 `claim_ttl` 没有活动。各 worktree 在锁（`<git common dir>/wd2law/shared.lock`）内检查和写入认领，两个同时开始的 session 不会认领同一个任务；进程意外退出留下的锁 10 秒后失效。
- 提交：`checkpoint`、`close` 把本 session 自己的提交关联到 session 及其任务。范围是 `start_commit..HEAD`，作者为 `git config user.email`，不含 merge 和只改 `.wd2law/` 的提交。同时满足以下条件的提交算作"不属于任何任务"：不在这些记录里；没有 `Wd2law-Task` trailer；不在任何 session 时间窗内（时间窗延续到 session 关闭后 1 小时）。`wd2law task adopt` 为这些提交补建已完成任务。
- `wd2law doctor` 记录检查：L01 标题、L02 日期、L03 无证据完成、L04 缺验收标准、L05 决策缺节、L06 未归属提交、L07 长期无进展、L08 无法解析的跨仓库依赖。规则 ID 固定不变，新规则使用新 ID。
- `wd2law doctor` 也检查 wd2law 写入的 agent 安装，`wd2law install --dry-run` 预览它们。两处都**按安装汇总**（`claude@global: 12 outdated, 1 missing`、`claude: 37 files (0 new, 2 changed, 35 unchanged)`），而不是每个文件一行：安装漂移时只花几行而不是几百行。`--verbose` 打印每个文件；`doctor --json` 的 `problems` 仍逐条保留。

## 历史（中途接入）

`wd2law plan draft` 把 git 历史输出成 `plan import` 大纲。HEAD 可达的每个标签一个里程碑（没有标签则每月一个）。首父链上的每个合并提交或带 `(#N)` 的 squash 提交各算一个任务，其余提交按作者和 ISO 周归组。已记录在任务上的提交不再出现。这个命令不写任何文件。agent 修改大纲后用 `plan import [--dry-run]` 导入。

- 任务的 `commits` 属性填入 `commits`、`started_at`（最早的提交）、`finished_at`（最晚的提交，仅限已完成的任务）、`owner`（提交最多的作者）和 `assignees`（全部作者）。作者按邮箱哈希映射为成员，`[bot]` 作者跳过。`Co-Authored-By` 中出现 agent（Claude、Codex、Gemini、Cursor、OpenCode、DeepSeek、Hermes）时，该 agent 作为事件的 actor。`started`/`finished` 属性优先。
- 里程碑的 `tag` 属性在 `refs` 中加上 `tag:<名称>`；已完成的里程碑以标签时间为完成时间。新里程碑的状态、日期和 owner 由它的任务推出。
- 状态：`[x]` 或 `status done` → done；有 `commits` 但没有 `[x]` → doing；否则 todo。
- 历史事件：除了 `task.add`（现在、导入人），带历史的任务还会得到一条 `task.status` 事件，时间为 `finished_at`（已完成）或 `started_at`，`by` 是 owner，`meta` 为 `{source: git|doc, imported_by, commits}`。带历史的新里程碑在开始和完成时间各有一条 `ms.status` 事件，`meta.source` 为 `history`。这些事件写入它们自己所在月份的日志文件。`task adopt` 同理：owner 取提交作者，并在最后一个提交的时间补一条 `task.status` 事件。
- 幂等：已有记录一律不修改。标题行的 id、标题或标签与已有里程碑相同，就追加到该里程碑。任务的 id 已存在、标题在该里程碑中已存在，或者它的某个提交已被记录，就跳过。所有属性、修订和标签都在写入前检查。`--dry-run` 在临时副本上导入并输出结果。
- 燃尽图：任务进入范围的日期取 `created_at`、`started_at`、`finished_at` 中最早的一个。
- `init --detect` 还会输出 `tags`、`authors`（名字和提交数，从不显示邮箱）、`plan_docs` 和 `github`。

任务正文：先是 `## Acceptance` 列表，然后是带时间戳的备注 `- YYYY-MM-DD HH:MM <member>: text`。

## 版本和升级

`project.yaml` 的 `schema_version` 是数据格式的版本。v1.0.0 起的每个版本都写 schema 1；`wd2law update` 支持 v1.0.0 及以后版本写下的数据。

- 比数据旧的 wd2law 拒绝打开它，并提示运行 `wd2law update`。
- 比数据新的 wd2law 能读取它（`wd2law`、`context`、`status`、`log`、`projects`、`doctor`、`rules`、session-start hook），但在 `wd2law update` 迁移之前拒绝所有会写入的命令，避免一个仓库里混有两种格式。
- `wd2law update` 对每个项目，先按顺序运行从项目的 schema 到当前 schema 的迁移（每一步成功后写入 `schema_version`），再运行把 wd2law 生成的文件更新到本版本的修复（目前只有规则区块）。某一步要改的文件有未提交的改动时，这一步被跳过并列出；跳过的迁移会让后面的迁移也停下。不会自动提交。
- `wd2law update --json` 输出 `{from, to, latest, method, replaced, installs: [{install, written, stale, error}], projects: [{name, path, schema, applied: [{step, files}], pending, skipped: [{step, reason}], error}], note}`。`method` 是 `release`、`go` 或 `source`；加 `--dry-run` 时步骤列在 `pending` 里。

- `wd2law load` 把每个缺少的已注册项目加入各 agent 应用自己的列表，从不修改或删除已有条目：Claude 桌面版当前登录账号的 environment（应用数据目录下的 `ccd-session-presets.json`，账号取自其 `config.json`；新 environment 沿用该账号最近使用的那个的设置）、Codex 应用的 project（app-server 的 `project/list` 和 `project/create`，优先经 `app-server proxy` 连接正在运行的 app server，否则自己启动 `codex app-server`；幂等键 `wd2law:<路径哈希>`）、DeepSeek Harness 的工作区（`~/.dsh/storages/workspace.json`）以及 T3 Code 的项目（`t3 project add <目录>`，T3 自己的 `~/.t3`；它是控制面，会话里跑 Claude Code、Codex 等，它的 Antigravity 线程从 `~/.gemini/config/skills` 加载全局 skill，install 把 skill 装在那里；T3 只列 skill 不列命令，所以每个命令各是一个 skill）。未安装的应用跳过。`--json` 输出 `[{app, store, account, added, present, skipped, error}]`；有任何错误时以非零退出。

## ID

里程碑 `M0, M1, …`；任务 `M1-T01, …`；session `S<yyyymmdd-hhmmss>`（开始时间；若同一仓库的其他 worktree 已用过，则顺延一秒，用过的 id 记在 `<git common dir>/wd2law/sessions.json`）；决策 `D001, …`；需求 `R1, …`（取自 `<git common dir>/wd2law/requests.json` 中的计数器，成员和主管的编号不会冲突）；团队 `TM1, …`；团队成员 `dev1`、`rev1`、`qa1`…（在团队内唯一）。

## 状态机

- 里程碑：`planned → active → done | dropped` —— 自动流转：第一个任务开始 → active；所有任务 done/dropped → done；有任务重新打开 → active。
- 任务：`todo → doing → review → done`，另有 `blocked`、`dropped`。进入 doing 时写入 `started_at`，owner/assignee 默认设为执行者对应的人；done 时写入 `finished_at` 和 `actual`。
- session：`open ⇄ paused → closed → archived`。每个工作目录只有一个当前 session。
- 团队：`running → closed`。团队中的任务依次经过流水线的各个阶段，然后是 `merge`（等待主管合并）和 `done`（已合并）；后续阶段或合并失败会把它退回第一个阶段。
- 决策：`proposed → accepted → superseded`。

## 人员与执行者

`project.yaml` 的 `members`：`{id, name, kind: human|agent, role, key, aliases}`。人取自 git：
- `key` 是 `user.email` 的短哈希，邮箱本身从不保存。匹配成员时先看 `key`，因此同一个人在每台机器上都是同一个成员。
- 同一人用了不同的 `user.name`，会记入 `aliases`。同名但邮箱不同的两个人是两个成员（`alice`、`alice-2`）。
- 按名字添加的成员（`--owner bob`）会在 Bob 第一次操作时获得他的 key。

agent 取自 `--agent`、`$WD2LAW_AGENT`、`$AI_AGENT` 或各 agent 特有的环境变量（Claude Code、Codex、Gemini CLI、OpenCode、Cursor、Hermes、pi、DeepSeek Harness）。agent 名称会归一（`claude` → `claude-code`、`deepseek-harness` → `dsh` 等），同一个 agent 只算一个成员。agent 的 id 为 `agent:<name>`，在报告中单独统计。

## 安全扫描

`wd2law security [--ms M] [--no-secrets] [--no-deps] [--dry-run] [--json]`：
- 密钥：扫描 git 跟踪的文件，以及未跟踪但没有被忽略的文件（没有 git 时遍历目录）。包括 `.wd2law/`，但不包括 `local/` 和 `reports/`；跳过二进制文件和超过 2 MiB 的文件。规则：S01 private-key、S02 aws-access-key、S03 github-token、S04 slack-token、S05 ai-api-key、S06 google-api-key、S07 stripe-live-key、S08 jwt、S09 secret-assignment、S10 url-credentials。S09 和 S10 跳过占位符，S09 还跳过低熵值。含 `wd2law:allow` 的行不检查。输出和记录只显示脱敏预览，不显示值本身。
- 依赖：`conventions.security` 是要运行的命令（设为 `off` 时跳过这一步）。没有设置时按项目文件选择扫描器：`go.mod` → govulncheck；npm/pnpm/yarn 锁文件 → `audit`；`requirements.txt`/`pyproject.toml` → pip-audit；`Cargo.lock` → cargo audit；`Gemfile.lock` → bundle-audit。未安装的扫描器会被跳过。扫描器以非零码退出时，每个公告 id（GO-、GHSA-、CVE-、RUSTSEC-、PYSEC-）算一个 V01 vulnerable-dependency 发现。非零退出但没有公告 id，算扫描器错误。超时时间取 `conventions.verify_timeout`。
- 每个发现有一个指纹（规则、文件和值；或扫描器和公告 id），所在行移动后指纹不变。修复任务带 `sec:<指纹>` 引用。没有任务的发现为 `new`；任务未结束时为 `open`；任务已 dropped 时为 `accepted`；任务已 done 但又出现时为 `regressed`。每个 `new` 或 `regressed` 发现都会新建一个带验收标准的 todo 任务，并记录一条 `security.finding` 事件。任务放进 `--ms` 指定的里程碑；没有指定时依次用 `conventions.security_ms`、第一个 active 里程碑、第一个 planned 里程碑；都没有时新建“安全”里程碑。每次运行都写 `reports/security/latest.md` 和 `latest.json`，记录一条 `security.scan` 事件，并列出发现已消失但仍未结束的修复任务。`--dry-run` 不写任何内容。
- 有任何不是 `accepted` 的发现，或有扫描器失败时，退出码为 1。规则 id 保持稳定，新规则使用新 id。

## 事件

`{ts, by, actor, branch, kind, id, from, to, note, meta}` —— `by` 是人类成员，`actor` 是 `human` 或 `agent:<name>`，`meta`（可选）存放 `verify`、`verify_reason`、`checked`、`commit`、`commits` 等细节。类型：`project.init|update`、`ms.add|update|status`、`task.add|update|status|adopt|claim`、`session.start|checkpoint|resume|status|close`、`decision.add|status`、`verify`、`commit`、`save`、`report`、`security.scan|finding`、`want.add|link|prio|park|drop|reopen|done`、`loop.start|stop|pause|resume|halt|land`、`team.start|add|assign|join|pickup|submit|approve|changes|note|msg|merge|stop|close`（`meta.team`、`meta.member`；成员的事件由主管写入，保留成员的时间和 actor）。报告根据事件和 session 时长计算贡献；团队页按 `meta.team` 和 `meta.member` 统计各团队的 `team.*` 事件，以及主管和成员的 session 与 token 用量。从历史导入的事件带有它们自己的时间（见“历史”）。

## Token 用量

`wd2law tokens sync` 读取各 agent 自己的本地日志，只记录数量和涉及的文件路径，从不记录消息内容。它会在 `session checkpoint|pause|close`、`done`、`save`、`report` 和 `tokens` 时自动运行。设置 `WD2LAW_NO_USAGE=1` 可关闭。

| agent | 来源 | 粒度 |
|---|---|---|
| Claude Code | `~/.claude/projects/<encoded cwd>/**/*.jsonl`（`$CLAUDE_CONFIG_DIR`） | 每次模型调用，按 message id 去重；文件取自工具输入 |
| Codex | `~/.codex/sessions/**/rollout-*.jsonl[.zst]`、`archived_sessions/`（`$CODEX_HOME`） | 每个 `token_count` 事件；文件取自 `apply_patch` |
| DeepSeek Harness（CLI 和 Desktop） | `~/.dsh/sessions/*/*/session.v4.jsonl.zstd`（`$DSH_HOME`） | 每条 assistant 消息；文件取自 `edit`/`write` 调用 |
| Hermes | 通过 `sqlite3` CLI 读取 `~/.hermes/state.db` 的 `sessions` 表（`$HERMES_HOME`） | 每个 session，记录两次同步之间的增量 |
| 其他 | `wd2law tokens add --in N --out N [--cache-read N] [--cache-write N] [--model M] [--task ID] [--module X] [--agent A]` | 手动 |

只统计工作目录位于项目内的调用。每个工作目录各有一个游标，使同步可增量、可重复执行且不会重复计数。

记录（按小时汇总）：`{ts, agent, src, model, by, branch, session, tasks, ms, module, in, out, cr, cw, reason, n, manual}`。`in` 是未命中缓存的输入；`cr`/`cw` 是缓存读和写；总量 = in + out + cr + cw。

归属：
- **人**：当时在本工作目录中运行的 wd2law session 的 owner，否则为本工作目录的 git 用户。
- **session、任务、里程碑**：该 session、它的任务以及第一个任务所属的里程碑。一个 session 涉及多个任务时，用量平均分摊。
- **模块**：同一轮用户对话中涉及的文件，通过 `project.yaml` 的 `modules: {name: [globs]}` 映射。否则按目录归属：取顶层目录，或在 `internal/`、`pkg/`、`cmd/`、`src/`、`apps/`、`packages/` 等目录下取两级。一轮涉及多个模块时用量平均分摊。没有涉及文件的轮次记为 `-`（未归属）。

成本：可选的 `pricing: {<model prefix>: {in, out, cache_read, cache_write}}`，单位为每百万 token 的美元价格。wd2law 不内置默认价格。

## 团队

`wd2law team [M|任务...] ["目标"]` 开始一个团队，当前 session 成为主管（session 的 `role: lead`）。成员是在各自 git worktree 中的 session（`conventions.team_worktrees`，默认 `../<仓库>-team/TM<n>-<成员>`）。成员在任务之间停在自己的分支 `team/TM<n>/<成员>`，做任务时在 `team/TM<n>/<任务>` 上。

- 记录 `teams/TM<n>.md`：公共字段加上 `lead`（session）、`mode`（`team` | `router`）、`pipeline`、`branch`（集成分支）、`scope`、`auto`、`members: [{id, role, agent, model, launch: self|host, branch, worktree, sessions, status}]`；正文是团队日志，结束时写入总结、任务和消息。
- 团队运行期间任务带 `stage`；session 带 `team`、`role`、`member`；token 用量记录带 `team`、`role`（`wd2law tokens --by team,role`）。
- 实时状态：`<git common dir>/wd2law/teams/TM<n>/` —— `team.json`（成员；任务及其阶段、各阶段负责人、分支、提交、备注；活动日志）、`mail.jsonl`、`briefs/<成员>.md`、`logs/<成员>.log`。仓库的所有 worktree 都能立即看到，修改都在 `shared.lock` 内进行。团队只存在于一台机器上。
- 单写者：只有主管的工作目录写 `plans/`、`teams/`、`project.yaml`、`README.md` 和 `handoff.md`。成员的工作目录拒绝这些写入，它的 session、事件和用量写在被 git 忽略的 `local/` 中。成员的活动在主管的工作目录运行 wd2law 时记入记录；成员自己的记录在它被停止或团队结束时导入。
- 组建：`team staff [--roles 角色:n]` 按就绪任务为每个「有工作且成员不足」的流水线阶段建成员（launch 为 `host`），每个就绪任务一个成员——worktree、分支、分派和简报齐全。`team --roles`（或 conventions 默认）设定各阶段人数，`conventions.team_max_parallel`（默认 3）限制等待启动的成员数，再跑一次只补缺的。它不启动任何 agent。
- 启动：默认交给主管自己 agent 的原生 subagent 工具。`team staff` 建 `host` 成员并打印每个成员的简报；主管在同一轮里用该工具启动所有等待的简报，让它们并发运行 —— DeepSeek Harness `subagent`（`name` 用成员 id；该工具没有 `cwd` 参数，简报的第一条命令会 cd 到 worktree）、Claude Code 的 Agent 工具、Codex subagents、Gemini CLI subagents、Hermes `delegate_task(tasks=[...])` —— 每份都给简报原文，以及完整的 preset 和工具。没有 subagent 工具时才退回新 session 或终端。`team add` 用 `conventions.team_launch_<agent>` 或 `team_launch`（占位符 `{brief}`、`{dir}`、`{team}`、`{member}`、`{agent}`、`{model}`；claude-code 和 codex 有内置默认值，不带任何跳过权限确认的参数）在 worktree 中后台启动成员的 agent，并设置 `WD2LAW_TEAM`、`WD2LAW_MEMBER`，同时最多 `conventions.team_max_parallel`（默认 3）个 —— 这是 agent 没有原生 subagent 或无人值守运行时的退路。有工作或消息到达而成员的 agent 没有运行时，会再次启动它。`wd2law spawn` 重新打印一个 `host` 成员的简报。
- 消息发给某个成员、`lead` 或 `@all`；`conventions.team_cc`（默认 true）时成员之间的消息抄送主管。
- 跨仓库依赖：任务可以等待工作区里另一个仓库的任务（`task add M0 "..." --deps api:M1-T03`）。团队每次判断就绪都实时读取那个仓库，对方没完成时任务不会派给成员，完成后自动就绪，不需要重新加入。`team status` 和 `loop status` 列出这类等待，并给出一条可执行命令（`wd2law -C ../api start M1-T03`）；loop 在下一次 tick 自动补员并开始轮次。
- 按里程碑确定范围：用里程碑开始的团队，在下一次 `team status`（主管）或 loop tick 时纳入之后添加到该里程碑的任务，因此团队运行期间新加任务不需要 `team add`。
- 成员工作目录中的 `done` 结束本阶段：工作区干净、分支上没有 `.wd2law/` 改动、有新提交（第一阶段）、验收标准已确认（第一阶段）、验证通过；然后任务交给下一阶段的成员或进入 `merge`。`team merge` 按依赖顺序用 `--no-ff` 合并并验证；冲突时中止合并，验证失败时把集成分支回退到这次合并之前（`git reset --keep`），两种情况都把任务连同原因退回第一阶段。合并成功的任务标记为 done，并记录它的提交和合并提交。

## Loop

`wd2law loop [M|任务...] ["目标"]` 运行一个不需要主管 agent 的团队：驱动器（在主管工作目录中运行的普通循环，团队记录的唯一写入者）做确定性的事，agent 只做任务阶段。这里没有 agent session 可以把简报交给原生 subagent，所以 loop 添加的是 `self` 成员，用 launch 模板自己启动它们的 agent（claude-code 和 codex 有内置模板）；`--once` 让 agent 自己的循环（Claude Code `/loop`、DSH 计划任务、cron）来驱动 tick。想要原生 subagent 的 agent session 用 `team` + `team staff`。

- 记录 `requests/R<n>.md`：公共字段加上 `prio`（`high` | `normal` | `low`）、`kind`、`ms`、`tasks`（关联的任务）、`source`（提出者；成员为 `TM<n>/<成员>`）；正文是需求内容。任务新增 `req`。成员的 `want` 进入实时状态的 `intake`，由驱动器写成记录。需求状态：`new → planned → done`，另有 `planning`、`parked`、`rejected`（`want park|drop`，`want reopen` 恢复）。`want link` 使其变为 planned；所有关联任务完成后（放弃的除外，至少完成一个）变为 done。
- 没有团队时，`loop` 以 `--auto` 创建一个开放式团队（`open: true`：任务全部合并后不提示结束），集成分支是从当前分支切出的新分支 `loop/TM<n>`，当前分支记为 `base`。这里已有主管带领的团队时，直接接管。
- 一个 tick：应用成员的动作；处理轮次（见下）；收到停止请求或超过 `--for`/`--until` 时停止；未暂停时：记录 intake，把 planned 需求的任务（连同优先级）加入团队，合并（`team merge`，要求主管工作目录在集成分支上且干净），完成已结束的需求，为就绪工作多于成员数的流水线角色添加成员（上限 `--roles 角色:n`，默认 1），启动所有有工作的自启动成员。驱动器等待 `--tick`（30s）或团队实时状态变化；`--once` 只运行一个 tick。
- 轮次：开放式团队中，自启动成员每个进程只做一个任务阶段（`conventions.team_turn_tasks=many` 关闭）。轮次结束时没有 `submit`、`approve`、`changes`、`note` 或 `msg` 即为失败：在 `team_retry`（1m，每次失败翻倍）后重试；连续 `team_crash_limit`（3）次后停止该成员、释放它的任务，并暂停为该角色添加成员，直到 `loop resume`。运行超过 `team_turn_timeout`（45m）的轮次会被停止。每个轮次在 `turns.jsonl` 中记一行：`{member, role, task, started, ended, progress, end: exit|timeout|stopped}`。
- 实时状态 `team.json` 新增：`open`、`base`、`roles`、`intake` 和 `loop`（`pid`、`host`、`started`、`beat`、`ticks`、`until`、`agent`、`model`、`paused`、`stop`、`stopped`、`halted`、`told`、`merged`、`turns`）；成员新增 `progress`、`turn_from`、`fails`、`retry`、`kill`、`turn_task`；任务新增 `prio`。一个团队同时只有一个驱动器：记录的 pid 仍存活时（来自其他主机时，心跳不到 2 分钟时）拒绝另一个 `loop`。
- `loop land [--into B]` 在临时 worktree 中把集成分支 `--no-ff` 合并进 `base`，再把集成分支快进到它；不会 push。驱动器运行时拒绝 `team close`（`done`）。

## 复盘

`wd2law retro [--since D] [--until D] [--apply] [--json]` 回顾一段时间（默认最近 28 天），从实际发生的事里提出项目规则：验证失败或跳过、没有验收标准的任务、没有证据就完成的任务、不属于任务的提交、超期任务、长期无进展、标题问题，以及失效的跨仓库依赖。数据都来自记录（`task.status` 与 `verify` 事件、L01–L08 记录检查），所以复盘可复现，也不需要模型。

它打印本期统计和每条建议及其依据（`S01`–`S09`）；`--json` 输出 `{project, since, until, stats, suggestions}`。`--apply` 把建议写入 `.wd2law/rules/project.md` 的 `## Retro` 一节（替换上一版，重复复盘不会堆积），并同步 CLAUDE.md / AGENTS.md / GEMINI.md 中的托管块。不加 `--apply` 不改任何东西：流程是复盘 → 人审核 → 规则。

## 时间

时间戳是 RFC 3339 时刻。wd2law 推算出的所有日期都按项目时区计算，即 `project.yaml` 的 `timezone`。这包括今天、截止与延期、燃尽图、每日用量、按小时的用量和按月的日志文件。时区可以是 IANA 名称或偏移量，由 `init` 根据本机或 `--tz` 设置。因此不同时区的协作者看到的是同样的日期。没有 `timezone` 的项目使用 `created_at` 的偏移量。

`WD2LAW_NOW`（RFC 3339）可覆盖时钟 —— 用于测试、演示和补录过去的工作。
