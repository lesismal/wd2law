# wd2law 数据规格（schema v1）

[English](spec.md) | **简体中文**

## 范围

| 范围 | 位置 | 内容 |
|---|---|---|
| 全局 | `~/.wd2law/`（`$WD2LAW_HOME`） | `projects.json`：本机项目注册表（`wd2law projects`；项目首次使用时自动注册）、`installed.json` 安装清单、供没有原生 skill 的 agent 使用的 `skills/`、`reports/` 多项目汇总幻灯片 |
| 项目 | `<repo>/.wd2law/` | 下文所述全部内容 |

从当前目录逐级向上查找，最近的 `.wd2law/project.yaml` 所在即为项目。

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
  handoff.md                   最近一次交接（wd2law save）
  events/YYYY-MM.jsonl         只追加的事件日志
  usage/<device>/YYYY-MM.jsonl token 用量，只由该设备追加
  rules/project.md             项目规则（同步到 CLAUDE.md / AGENTS.md / GEMINI.md）
  reports/                     生成的报告             （git-ignored）
  local/state.json             本设备的当前 session   （git-ignored）
  local/usage-cursor.json      本设备已统计到的位置   （git-ignored）
```

一个文件一条记录，加上按月只追加的日志，使多设备之间的 git 合并在实践中不会冲突。`wd2law` 能容忍事件日志中的冲突标记。

若要让状态保持私有，把 `/.wd2law/` 加入仓库的 `.gitignore`。此时 `wd2law save` 仍会写交接，但只提交规则文件，状态留在本设备上。

## 路径

共享文件会提交到仓库，所有协作者都会读取，所以其中不保存任何人的绝对路径。wd2law 写入共享文件时：
- 项目内的路径改为相对项目根目录的路径，根目录本身写作 `.`；
- 其他位于用户主目录下的路径改为 `~/…`。这包括当前用户的主目录，也包括任何机器上 `/Users/<name>`、`/home/<name>`、`C:\Users\<name>` 形式的路径。

记录、备注、交接、事件和 token 用量都遵循这条规则。`local/` 是本设备自己的状态，保留绝对路径。`wd2law doctor` 会报告仍含绝对路径的旧文件，加 `--fix` 即可改写。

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

额外字段：里程碑 `order`；任务 `milestone`、`deps`、`actual_min`；session `intent`、`tasks`、`actor`、`device`、`branch`、`last`、`next`、`blockers`。

任务正文：先是 `## Acceptance` 列表，然后是带时间戳的备注 `- YYYY-MM-DD HH:MM <member>: text`。

## ID

里程碑 `M0, M1, …`；任务 `M1-T01, …`；session `S<yyyymmdd-hhmmss>`；决策 `D001, …`。

## 状态机

- 里程碑：`planned → active → done | dropped` —— 自动流转：第一个任务开始 → active；所有任务 done/dropped → done；有任务重新打开 → active。
- 任务：`todo → doing → review → done`，另有 `blocked`、`dropped`。进入 doing 时写入 `started_at`，owner/assignee 默认设为执行者对应的人；done 时写入 `finished_at` 和 `actual`。
- session：`open ⇄ paused → closed → archived`。每台设备只有一个当前 session。
- 决策：`proposed → accepted → superseded`。

## 人员与执行者

`project.yaml` 的 `members`：`{id, name, kind: human|agent, role}`。人取自 git `user.name`；agent 取自 `--agent`、`$WD2LAW_AGENT`、`$AI_AGENT` 或各 agent 特有的环境变量（Claude Code、Codex、Gemini CLI、OpenCode、Cursor、Hermes、pi、DeepSeek Harness）。agent 的 id 为 `agent:<name>`，在报告中单独统计。

## 事件

`{ts, by, actor, device, branch, kind, id, from, to, note}` —— `by` 是人类成员，`actor` 是 `human` 或 `agent:<name>`。类型：`project.init|update`、`ms.add|update|status`、`task.add|update|status`、`session.start|checkpoint|resume|status|close`、`decision.add|status`、`save`、`report`。报告根据事件和 session 时长计算贡献。

## Token 用量

`wd2law tokens sync` 读取各 agent 自己的本地日志，只记录数量和涉及的文件路径，从不记录消息内容。它会在 `session checkpoint|pause|close`、`done`、`save`、`report` 和 `tokens` 时自动运行。设置 `WD2LAW_NO_USAGE=1` 可关闭。

| agent | 来源 | 粒度 |
|---|---|---|
| Claude Code | `~/.claude/projects/<encoded cwd>/**/*.jsonl`（`$CLAUDE_CONFIG_DIR`） | 每次模型调用，按 message id 去重；文件取自工具输入 |
| Codex | `~/.codex/sessions/**/rollout-*.jsonl[.zst]`、`archived_sessions/`（`$CODEX_HOME`） | 每个 `token_count` 事件；文件取自 `apply_patch` |
| DeepSeek Harness（CLI 和 Desktop） | `~/.dsh/sessions/*/*/session.v4.jsonl.zstd`（`$DSH_HOME`） | 每条 assistant 消息；文件取自 `edit`/`write` 调用 |
| Hermes | 通过 `sqlite3` CLI 读取 `~/.hermes/state.db` 的 `sessions` 表（`$HERMES_HOME`） | 每个 session，记录两次同步之间的增量 |
| 其他 | `wd2law tokens add --in N --out N [--cache-read N] [--cache-write N] [--model M] [--task ID] [--module X] [--agent A]` | 手动 |

只统计工作目录位于项目内的调用。每台设备各有一个游标，使同步可增量、可重复执行且不会重复计数。

记录（按小时汇总）：`{ts, agent, src, model, by, device, branch, session, tasks, ms, module, in, out, cr, cw, reason, n, manual}`。`in` 是未命中缓存的输入；`cr`/`cw` 是缓存读和写；总量 = in + out + cr + cw。

归属：
- **人**：当时在本设备上运行的 wd2law session 的 owner，否则为本设备的 git 用户。
- **session、任务、里程碑**：该 session、它的任务以及第一个任务所属的里程碑。一个 session 涉及多个任务时，用量平均分摊。
- **模块**：同一轮用户对话中涉及的文件，通过 `project.yaml` 的 `modules: {name: [globs]}` 映射。否则按目录归属：取顶层目录，或在 `internal/`、`pkg/`、`cmd/`、`src/`、`apps/`、`packages/` 等目录下取两级。一轮涉及多个模块时用量平均分摊。没有涉及文件的轮次记为 `-`（未归属）。

成本：可选的 `pricing: {<model prefix>: {in, out, cache_read, cache_write}}`，单位为每百万 token 的美元价格。wd2law 不内置默认价格。

## 时间

`WD2LAW_NOW`（RFC 3339）可覆盖时钟 —— 用于测试、演示和补录过去的工作。
