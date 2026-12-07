# 中途接入：按仓库实际进度生成 roadmap 和 dev-plan（提案）

> 日期：2026-12-07 · 状态：**已实现**（2026-12-07 用户确认）
> 本仓库没有 `.wd2law/`，无法用 `wd2law decide` 记录决策；本文件即决策记录。
>
> 与提案的差异：
> - `plan import` 现在先完整解析和校验（日期、状态、预算、修订、标签），任何一处出错都不写入。以前非法的 `status` 会被忽略，现在报错。
> - 轻量标签的时间是它指向的提交的时间，附注标签的时间是打标签的时间（`creatordate`）。
> - 没有日期依据的 `[x]`（不带 `commits`/`finished`）沿用旧行为：完成时间为导入当时，也不补发状态事件。
> - `plan import` 的输出在最后的汇总行之前，每条新建或跳过的记录各占一行（`+`/`=` 开头）。汇总行原有的格式不变，有跳过时追加 `, skipped N`。

## 0. 现状和问题

现在在一个已有历史的仓库里 `init` 后，用 `plan import` 补录计划，所有东西都落在 init 当天：

| 位置 | 现在的行为 | 后果 |
|---|---|---|
| `plan import` 的 `[x]` | `finished_at = 现在`，`started_at` 为空 | 甘特图和燃尽图把全部历史压到一天 |
| 记录的 `owner` | 里程碑 owner = 导入人；任务 owner 只能手写 | 贡献统计全算给导入人 |
| 事件 | `task.add` 时间为现在，没有 `task.status → done` | 报告的"完成任务数"按事件统计，历史任务谁都不算 |
| `reconcileMs` | 里程碑的 `started_at`/`finished_at` = 现在 | 里程碑都在今天开始、今天结束 |
| `task adopt` | owner = 执行人；只发 `task.add`/`task.adopt`，没有 `task.status` | 补录的任务不计入贡献（现有缺陷） |
| 燃尽图 | 范围按 `created_at` 计入 | 历史任务在 init 当天才进入范围 |
| 重复导入 | 不带 id 的行每次都新建 | 重跑会产生重复的里程碑和任务 |

## 1. 分工原则

**事实由 CLI 从 git 确定性地取，判断由 agent 做。**

- CLI（确定性）：提交的日期、作者、标签及其日期、提交区间展开、作者到成员的映射、里程碑日期的汇总、事件的回填、去重。
- agent（判断）：读 ROADMAP/DEVPLAN/TODO/CHANGELOG/README（可选再用 `gh` 读 issues/milestones），决定里程碑怎么划分、任务叫什么、哪些已完成、哪些进行中、未来还有什么，写成计划文件。
- CLI 不联网：GitHub 的信息由 agent 用 `gh` 读出后写进计划文件（`refs #12`、`finished 2026-05-01`）。

## 2. 流程

```
wd2law init --detect            # 增加历史摘要：标签、作者、计划类文档、GitHub 远端
wd2law init --type … --lang …   # 和现在一样，不生成计划
wd2law plan draft > plan.md     # 新：从 git 生成带真实提交区间的大纲草稿（只输出，不写入）
# agent：读文档，改名、合并、拆分，标出进行中的任务，补上未来的里程碑和任务，给用户确认
wd2law plan import --dry-run plan.md   # 新：预览解析出的状态、日期、负责人，不写入
wd2law plan import plan.md             # 写入；重跑安全
```

## 3. CLI 改动

### 3.1 `init --detect` 增加的输出（只增不改）

```
tags: 7 (latest v0.6 2026-11-20)
authors: 3 (alice 120, bob 40, carol 5)
plan_docs: ROADMAP.md,TODO.md,CHANGELOG.md
github: owner/repo
```

`--json` 增加 `tags`、`authors`、`plan_docs`、`github` 字段。

### 3.2 新命令 `wd2law plan draft [--since REV|DATE] [--by tag|month] [--json]`

只往 stdout 输出 `plan import` 格式的草稿，不写任何文件：

- 里程碑边界：默认按标签（时间顺序），没有标签按月；`--by` 可以强制。
  每段写成 `# v0.2 | tag v0.2`，最后一段（最后一个标签到 HEAD）写成 `# Unreleased`。
- 任务：首父链上的合并提交（PR）各算一个任务，标题取 PR 标题，`commits <merge>^1..<merge>`；其余直接提交按"作者 + 周"归组，标题取第一条提交的主题加"(+N)"，`commits h1,h2,…`。
- 已经被现有任务记录过的提交不再出现（重跑 draft 只给出新增的部分）。
- 计划类文档的路径以 `> docs: …` 注释行列出，提醒 agent 去读（import 忽略这类行）。

### 3.3 `plan import` 新增属性

| 属性 | 用在 | 作用 |
|---|---|---|
| `commits <rev \| a..b \| h1,h2>` | 任务 | 展开为提交列表 → `commits`；`started_at` = 最早提交时间；完成时 `finished_at` = 最晚提交时间；`owner` = 提交最多的作者，`assignees` = 全部作者（显式 `owner`/`assignee` 优先） |
| `tag <name>` | 里程碑 | 里程碑完成时 `finished_at` = 标签时间；标签写入 `refs` |
| `started <date>` / `finished <date>` | 两者 | 给 git 之外的来源（CHANGELOG 日期、issue 关闭时间）用，优先于 git 推出的时间 |
| `refs a,b` | 两者 | issue/PR/URL |

状态规则：`[x]` 或 `status done` → done；有 `commits` 但未标完成 → `doing`（开始时间取自 git）；否则 todo。
里程碑：`started_at` = 任务里最早的开始，完成时 `finished_at` = `tag` 时间或任务里最晚的完成；`owner` = 任务 owner 里出现最多的人（显式 `owner` 优先）。

作者 → 成员：用 git 的作者名和邮箱走现有的 `ensureHuman`（按邮箱哈希匹配，邮箱本身不落盘）。`[bot]` 作者跳过。提交带 `Co-Authored-By: Claude/Codex/Gemini/…` 时，对应 agent 作为该任务事件的 actor。

### 3.4 回填事件

每个带历史时间的任务，导入时写两条事件：

- `task.add`：现在、导入人（如实记录"这条记录是现在加的"）。
- `task.status todo→done`（或 `→doing`）：时间 = `finished_at`（或 `started_at`），`by` = owner，`actor` = 共同作者里的 agent 或 `human`，`meta` = `{source: git|doc, imported_by: <导入人>, commits: …}`。
- 里程碑同理回填 `ms.status`。

回填事件写进其时间所在月份的 `events/YYYY-MM.jsonl`。这样报告的贡献、`--since/--until` 过滤、`wd2law log` 都直接反映真实历史，报告代码不需要区分来源。

`task adopt` 改为用同一套逻辑：owner 取提交作者，并补发回填的 `task.status → done` 事件（修复补录任务不计入贡献的问题）。

### 3.5 燃尽图

任务进入范围的日期改为 `min(created_at, started_at)`：已经开始的任务，开始那天就在范围内。只改计算，不改数据。燃尽图起点随之落到最早的历史任务。

### 3.6 幂等和不覆盖

- 里程碑：带 id 的标题已存在 → 追加到它（现状）；**新增**：不带 id 但标题与已有里程碑相同（忽略大小写）或 `tag` 相同 → 追加到它。
- 任务：带 id 已存在 → 跳过（现状）；**新增**：同一里程碑里标题相同，或 `commits` 与已有任务有交集 → 跳过，并在输出里列出。
- 已有记录一律不修改（只新增）。要改已有记录用 `task set` / `ms set`。
- `init` 重跑仍然只更新 `project.yaml` 和规则，不动计划。

### 3.7 多个仓库

一个仓库一个 `.wd2law/`（现有模型）。逐个仓库执行上面的流程；`wd2law projects scan DIR` 登记它们，`status --all` / `report --all` 汇总。一份计划跨多个仓库（workspace）不在这次的范围内（ROADMAP 里已有 workspace 条目）。

## 4. 文档和 skill

- `wd2law-init` 命令第 4 步改为：`plan draft` → 读计划类文档（可选 `gh issue list --state all` / `gh api repos/:o/:r/milestones`）→ 修改草稿 → 给用户看 → `--dry-run` → 导入 → `wd2law status` 核对。
- `references/planning.md`：新属性、状态规则、去重规则、一段"中途接入"示例。
- spec（中英）：`plan draft`、导入属性、回填事件的 `meta.source`/`imported_by`、燃尽规则。
- README（中英）：快速开始里加一段中途接入；`--help` 更新 init、plan、task 的用法。

## 5. 取舍

| 选择 | 放弃的方案 | 理由 |
|---|---|---|
| 回填带历史时间的事件（`meta.source` 标明来源） | 报告改为从任务记录推算贡献 | 事件里有 actor（agent），记录里没有；报告逻辑不用分两套。代价是事件日志不再严格按写入时间排列（读取时本来就按时间排序） |
| draft 只输出，agent 编辑后再导入 | CLI 直接从 git 生成计划并写入 | 提交级别的分组是噪音，命名和未来规划需要读文档的判断；草稿 + 预览让用户在写入前确认 |
| 标题/提交去重 | 只靠 id 去重 | agent 写的草稿通常不带 id；重跑不能产生重复 |
| CLI 不调 GitHub API | 内置 GitHub 客户端 | 不引入令牌和网络依赖；`gh` 已经能给 agent 需要的信息 |
| 历史任务没有 `actual`（工时） | 按提交时间差估算 | 估算会误导；工时只来自 session |

## 6. 验收

- 测试：用一个带标签、多位作者、一个合并提交和 TODO 文档的临时仓库，走 `init → plan draft → 编辑 → import --dry-run → import`，断言里程碑/任务状态、`started_at`/`finished_at` 等于提交时间、owner 是作者、燃尽图起点和贡献统计；重跑 import 不新增；`task adopt` 计入贡献。
- `go build ./...`、`go test ./...` 通过。
