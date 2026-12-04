# wd2law Roadmap（草案，待审核）

[English](ROADMAP.md) | **简体中文**

> wd2law = **w**or**d** **to** **law**：把"口头约定"变成 agent 必须遵守的"法"。
> 它是一组 skills + commands + 一个轻量 CLI，帮助大模型 agent 做工程/项目管理：
> 规划 → 执行 → 跟进 → 交接 → 收尾 → 归档，全生命周期可追踪、可跨设备、可跨 agent。

---

## 1. 设计原则

| 原则 | 含义 |
|---|---|
| **文件即真相** | 所有状态都是仓库内的纯文本（Markdown + YAML frontmatter），人可读、可 diff、可 review、可 git 合并。不依赖数据库或服务端。 |
| **Agent 无关** | 核心内容（skills/commands/rules）只写一份，由各 agent 的适配器（adapter）转换并安装到对应位置。 |
| **Prompt 管流程，CLI 管确定性** | 需要判断的事交给 agent（读 skill 执行）；需要精确的事（建目录、写 ID、校验格式、统计进度、安装文件）交给 CLI，避免模型"算错/写坏"。CLI 缺失时 commands 仍可降级为纯 prompt 运行。 |
| **托管区块，不抢用户文件** | 写入 `CLAUDE.md` / `AGENTS.md` 等时只改 `<!-- wd2law:begin -->…<!-- wd2law:end -->` 之间的内容，其余保持用户原样。 |
| **可共享 vs 仅本机** | 计划、进度、交接说明进 git；机器相关的东西（本地路径、临时缓存）放在 gitignore 的 `local/` 下。 |
| **幂等 + 可升级** | 所有命令重复执行安全；数据格式带 `schema_version`，提供迁移。 |
| **节约 token** | wd2law 自身的上下文开销尽量小：常驻内容（规则区块、skill 描述）只有几行；skill 采用渐进加载（正文短，细节放 `references/` 按需读）；commands 是薄壳，只调用 CLI 并按其输出行动；CLI 输出紧凑、只给 agent 需要的信息（`wd2law context` 一次给出续做所需的最小上下文），agent 不需要通读 `.wd2law/`；数字、图表、文件维护全部由 CLI 完成，不经过模型。 |

---

## 2. 数据模型与目录布局

### 2.1 三个作用域

```
全局      ~/.wd2law/                    # 用户级：配置、项目注册表、全局模板、已安装 agent 记录
工作区    <workspace>/.wd2law/          # 可选：多仓库统一 roadmap（workspace.yaml 列出成员仓库）
项目      <repo>/.wd2law/               # 单仓库：本项目的一切状态
```

查找规则：从当前目录向上找最近的 `.wd2law/`；项目级覆盖工作区级，工作区级覆盖全局。

### 2.2 项目目录（初稿）

```
.wd2law/
├── project.yaml          # 项目元信息：名称、类型、技术栈、启用的 agent、约定（分支、测试命令…）
├── roadmap.md            # 里程碑（Milestone）列表 + 状态
├── plans/
│   └── M1-xxx.md         # 每个里程碑的 dev-plan：任务列表（ID、状态、负责人/session、验收标准）
├── sessions/
│   ├── active/           # 进行中的 session：目标、上下文、已做/待做、阻塞点、相关文件
│   └── archive/YYYY-MM/  # 结束后归档（保留摘要，清理冗余）
├── decisions/            # ADR：重要决策记录（为什么这么做）
├── handoff.md            # 最近一次交接说明（wd2law-save 生成，换设备/换 agent 时第一个读）
├── changelog.md          # 自动累积的进度日志
├── events/YYYY-MM.jsonl  # 事件流水（谁/何时/何地/做了什么），进度与图表的数据源
├── reports/              # wd2law-report 生成的报告（HTML 幻灯片、SVG/PNG 图、表格），可选择是否入库
├── rules/                # wd2law 生成的项目规则源文件（再同步进 CLAUDE.md/AGENTS.md）
└── local/                # gitignore：本机缓存、锁、临时文件
```

### 2.3 核心实体与状态机

- **Milestone**：`planned → active → done | dropped`
- **Task**：`todo → doing → review → done | blocked | dropped`，带 ID（如 `M1-T03`），可声明依赖
- **Session**：`open → paused → closed → archived`；一个 session 绑定若干 Task，记录"开始时的意图"和"结束时的结论"
- **Decision (ADR)**：`proposed → accepted | superseded`

### 2.4 基础要素（每条记录必带）

所有实体（Milestone / Task / Session / Decision / Handoff）都带统一的基础字段，写在 YAML frontmatter 中，由 CLI 自动填写，agent 不手写时间与身份：

| 要素 | 字段 | 说明 |
|---|---|---|
| **时间** | `created_at` / `updated_at` | ISO 8601，带时区（如 `2026-12-05T14:30:00+08:00`） |
| | `planned_start` / `due` | 计划开始、截止日期（Milestone / Task） |
| | `started_at` / `finished_at` | 实际开始、完成时间；与计划对比得出延期/提前 |
| | `estimate` / `actual` | 预估工时与实际耗时（session 时长自动累计） |
| **人物** | `owner` | 负责人（对结果负责） |
| | `assignees` | 执行者，可多人 |
| | `reviewer` | 审核人 |
| | `created_by` / `updated_by` | 谁创建、谁最后修改 |
| **执行者** | `actor` | 实际动手的是人还是 agent，如 `agent:claude-code/opus@macbook`，区分"人做的"与"AI 做的" |
| **地点/环境** | `device` / `branch` | 在哪台设备、哪个分支上做的（跨设备交接时用） |
| **关联** | `refs` | 关联的任务、commit、PR、issue、ADR |

- **成员表**：`project.yaml` 中维护 `members`（id、姓名、角色、联系方式可选），记录里用 id 引用；默认从 `git config user.name/email` 识别当前用户。
- **事件流水**：`.wd2law/events/YYYY-MM.jsonl`，追加式记录"谁 / 何时 / 在哪 / 对什么 / 做了什么（状态从 A 到 B）"。它是所有进度统计和图表的唯一数据来源；按月分文件、只追加，多设备 git 合并基本不冲突。

---

## 3. 命令集（覆盖完整生命周期）

命令名统一 `wd2law-<动作>`（在不同 agent 中呈现为 `/wd2law-init`、`/prompts:wd2law-init` 等）。

| 阶段 | 命令 | 作用 |
|---|---|---|
| **启动** | `wd2law-init` | 交互式问答（项目类型、语言/栈、团队规模、分支/测试/发布约定、启用哪些 agent），生成 `.wd2law/`、项目 skills/rules，写入托管区块到 `CLAUDE.md`/`AGENTS.md`。对已有代码库会先扫描推断。 |
| | `wd2law-adopt` | 接入已有项目：从 README、issue、TODO、git 历史反推初始 roadmap 草稿（init 的"存量项目"模式，可合并进 init）。 |
| **规划** | `wd2law-roadmap` | 创建/修改里程碑；人审核后才置为 active。 |
| | `wd2law-plan` | 为某个里程碑生成/细化 dev-plan（任务拆分、依赖、验收标准）。 |
| | `wd2law-decide` | 记录一条 ADR。 |
| **执行** | `wd2law-start` | 开一个 session：选定/认领任务，写下意图，检查前置依赖与工作区是否干净。 |
| | `wd2law-continue` | 读取 handoff + 活跃 session + plan，判断当前任务是否已完成：未完成则接着做，已完成则提示并建议下一个任务。 |
| | `wd2law-checkpoint` | 中途保存进度（长任务、上下文快满、要切 agent 时）。 |
| **跟进** | `wd2law-status` | 进度总览：里程碑完成度、进行中/阻塞任务、活跃 session、最近变更。 |
| | `wd2law-review` | 对照任务验收标准审查当前改动，结论写回任务状态。 |
| | `wd2law-report` | 生成**项目完整进度报告**：进度表格 + 可视化流程/进度图，输出可直接放进 PPT 或直接演示的页面（详见 3.1）。支持 `--since/--until` 时间范围、`--member` 按人、`--milestone` 按里程碑、`--all` 跨项目汇总。 |
| **收尾** | `wd2law-done` | 确认任务完成（测试/验收标准），更新 plan/roadmap/changelog，清理临时资源（临时分支、worktree、scratch 文件），关闭并归档 session。 |
| | `wd2law-save` | 生成/更新 `handoff.md`，提交 wd2law 数据（可选连同代码）到仓库，便于其他设备拉取后继续。 |
| | `wd2law-resume` | 换设备/换 agent 后：拉取、读 handoff、恢复上下文（是 continue 的"冷启动"版，可合并进 continue）。 |
| **维护** | `wd2law-retro` | 里程碑结束复盘：偏差、经验，沉淀为规则更新建议。 |
| | `wd2law-clean` | 归档过期 session、压缩历史、移除孤立资源。 |
| | `wd2law-doctor` | 校验数据格式、托管区块、安装状态，报告并修复问题。 |
| | `wd2law-sync-rules` | `rules/` 变更后重新同步到各 agent 的规则文件。 |

**内置 skills（为节约 token 只保留 2 个，细节按需加载）**

- `wd2law`：核心 skill。正文只有触发条件和最小流程；数据格式、session 生命周期、任务拆分、交接规范分别放在 `references/` 中，用到时才读
- `wd2law-report`：进度报告与可视化规范（选哪种图、讲述顺序、如何写结论摘要）
- 按项目类型生成的项目 skills（如 Go 库、Web 服务、前端应用、CLI 工具、monorepo、文档/研究项目…）

### 3.1 进度报告与可视化（`wd2law-report`）

**分工**：CLI 从 `events/` + plans + roadmap **精确算出**数据（`wd2law report --json`），用内置模板渲染图表；agent 依据 `wd2law-report` skill 只负责写"结论摘要、风险、下一步"等文字。数字不经过模型，保证可复现、不编造。

**报告内容（每项一页，16:9）**

| 页面 | 形式 | 回答的问题 |
|---|---|---|
| 封面 / 总览 | KPI 卡片：总体完成率、本期完成数、延期数、活跃成员 | 项目整体怎么样？ |
| 里程碑流程图 | 横向流程/地铁线路图：已完成（实心）→ 进行中（动画脉冲）→ 未开始（空心），节点上标日期与负责人 | 我们走到哪一步了？ |
| 甘特图 | 计划 vs 实际双条形，今日竖线，延期标红 | 时间上是否按计划？ |
| 燃尽 / 累计完成图 | 剩余任务随时间变化 + 理想线 | 能否按期完成？ |
| 任务进度表 | ID、任务、负责人、状态、计划/实际日期、完成度、偏差 | 每件事的明细 |
| 人员贡献 | 每人（含 agent）完成任务数、投入时长 | 谁在做什么？ |
| 风险与阻塞 | 阻塞链（依赖图）、延期任务列表 | 卡在哪里？ |
| 结论与下一步 | agent 撰写的摘要 | 接下来做什么？ |

**输出格式**

- **单文件 HTML 幻灯片**（主格式）：自包含、离线可打开、键盘翻页、亮/暗主题、可全屏演示，可打印为 PDF
- **SVG / PNG**：每张图单独导出，可直接拖进 PowerPoint / Keynote
- **Markdown + Mermaid**：嵌入 README、PR、issue 或 wiki 使用
- **CSV / XLSX**：进度表格明细
- **PPTX**（可选，后期）：直接生成 PowerPoint 文件

### 3.2 Token 用量统计（`wd2law tokens`）

- **自动采集**：从本机 agent 的本地记录增量读取，只读数量和涉及的文件路径，不读对话内容。目前支持：
  - Claude Code：按每次模型调用
  - Codex：按 `token_count` 事件，支持 zstd 压缩的日志
  - Hermes：按 session 增量
- **其他 agent**：用 `wd2law tokens add` 手动录入。
- **统计维度**：人、agent、模型、设备、session、任务、里程碑、功能模块、天。
  - 功能模块：按 `project.yaml` 的 `modules` 配置匹配；没有配置时按目录推断。
  - 同一轮对话涉及多个模块时，用量平均分摊。
- **存储**：`.wd2law/usage/<设备>/YYYY-MM.jsonl`，按小时聚合；每台设备只写自己的文件，多设备合并不冲突。
- **报告**：
  - 新增 Token 用量页（每日按 agent 堆叠、按人、按 agent、按模块）
  - 任务表增加 Token 列
  - 导出 `tokens.csv`、`tokens.svg`
  - 配置了 `pricing` 时显示估算成本

**风格**：统一配色（状态色：完成/进行中/未开始/延期/阻塞固定颜色）、大字号适合投影、简洁动效（进度条增长、当前节点脉冲），支持在 `project.yaml` 中配置品牌色和 logo。

---

## 4. 多 Agent 支持（适配器）

每个 adapter 声明：skills 安装位置、commands 位置与格式（Markdown / TOML）、规则文件名、是否支持 hooks。

| Agent | 规则文件 | commands | skills | 说明 |
|---|---|---|---|---|
| Claude Code | `CLAUDE.md` | `.claude/commands/*.md` | `.claude/skills/*/SKILL.md` | 首要目标，可用 hooks 做 session 自动登记 |
| Codex CLI | `AGENTS.md` | `~/.codex/prompts/*.md` | `.codex/skills`（Agent Skills 标准） | |
| Gemini CLI | `GEMINI.md` | `.gemini/commands/*.toml` | — | 需格式转换 |
| Cursor | `.cursor/rules/*.mdc` / `AGENTS.md` | `.cursor/commands/*.md` | — | |
| OpenCode | `AGENTS.md` | `.opencode/command/*.md` | — | |
| pi | `AGENTS.md` | `~/.pi/agent/prompts/*.md` | `~/.pi/agent/skills` | |
| Hermes Agent | — | — | `~/.hermes/skills` | 需核实具体路径 |
| DeepSeek harness | ? | ? | ? | 需确认具体指哪个工具 |
| T3 Code | 跟随其底层 agent（Codex/Claude） | 同左 | 同左 | 可能只需复用对应 adapter |

> 表中路径为现有认知，实现前逐一核实；未知 agent 提供 **generic** 适配器：只写 `AGENTS.md` + 把命令导出为普通 Markdown 提示词。

安装方式：
- `curl … | sh` 或 `go install` / 下载二进制 → `wd2law install [--agent claude,codex,…] [--global|--project]`
- `wd2law install` 自动探测本机已装的 agent 并提示选择
- `wd2law uninstall` / `wd2law upgrade`（只覆盖 wd2law 托管的文件）

---

## 5. 里程碑

### M0 · 规格与骨架
- 定稿数据格式规格（`docs/spec.md`：目录、frontmatter 字段、状态机、ID 规则、schema_version）
- 仓库骨架：`content/`（skills、commands、templates 单一来源）、`cli/`、`adapters/`、`docs/`
- CLI 技术选型定稿 + 空命令框架
- **验收**：规格文档通过审核；`wd2law --version` 可运行

### M1 · 初始化与规则生成（单项目、仅 Claude Code）
- `wd2law-init`（问答 + 存量项目扫描）、`wd2law-status`
- 项目类型模板（首批 4–6 种）
- 托管区块写入 `CLAUDE.md` / `AGENTS.md`；`wd2law-sync-rules`
- `wd2law` 核心 skill
- **验收**：在一个空项目和一个已有 Go 项目上 init，生成结果合理、重复执行幂等

### M2 · Session 生命周期
- `start / continue / checkpoint / done / save / resume`
- `wd2law` skill 的 session / handoff 参考文档
- 收尾清理清单（临时分支、worktree、scratch、过期 session）
- 可选 Claude Code hooks：SessionStart 自动提示 handoff、Stop 时提醒 checkpoint
- **验收**：A 设备 start → save → B 设备 pull → continue 能准确接续；done 后无残留

### M3 · 规划与进度
- `roadmap / plan / decide / review / status` 完整化
- CLI 精确计算进度（任务计数、阻塞链、依赖拓扑）
- `changelog.md` 自动累积
- `wd2law-report` command + skill：`report --json` 数据层；HTML 幻灯片、SVG/PNG、Mermaid、CSV 输出；8 类页面模板
- **验收**：用 wd2law 管理 wd2law 自身的开发（dogfooding），并用 `wd2law-report` 生成一份可直接演示的 M0–M3 进度报告

### M4 · 安装器与多 Agent
- adapter 框架 + Claude Code、Codex、Gemini CLI、Cursor、OpenCode、pi、generic
- 核实并接入 Hermes Agent、T3 Code、DeepSeek harness
- `install / uninstall / upgrade / doctor`
- **验收**：每个 adapter 有安装快照测试；在至少 3 个真实 agent 中手测核心流程

### M5 · 全局与多仓库工作区
- `~/.wd2law/` 全局配置、项目注册表、全局模板覆盖
- 工作区：`workspace.yaml`、跨仓库 roadmap、跨仓库任务引用（`repo:M1-T03`）
- `wd2law-status --all`、`wd2law-report --all` 汇总所有项目（跨仓库总进度图、按人跨项目统计）
- **验收**：一个包含 3 个仓库的 workspace 能统一查看与推进

### M6 · 治理与长期维护
- `retro / clean`，规则自我演进（复盘 → 规则修改建议 → 人审核 → sync-rules）
- 数据格式迁移工具
- 报告增强：PPTX 原生导出、定时生成周报/月报、报告历史对比（本期 vs 上期）
- 冲突处理：两台设备同时修改 plan 的 git 合并约定（按任务分文件 / 追加式日志降低冲突）
- 文档站、示例项目、贡献指南
- **验收**：v1.0 发布

---

## 6. 需要你确认的问题

1. **CLI 语言**：建议 **Go**（单二进制、零运行时依赖、跨平台分发简单）。备选：纯 shell（最轻但难维护）、Node（`npx` 方便）、Python。
2. **数据格式**：建议 Markdown + YAML frontmatter（人读友好）；状态较多的地方（如 `project.yaml`）用纯 YAML。是否接受？
3. **命令合并**：`adopt` 并入 `init`、`resume` 并入 `continue` 是否可以？（命令越少越好记）
4. **`wd2law-save` 的提交范围**：只提交 `.wd2law/`，还是也包括代码改动？是否自动 push？（建议：默认只提交 `.wd2law/`，代码与 push 需确认）
5. **"DeepSeek harness"** 具体指哪个工具？Hermes Agent 是否指 Nous Research 的那个？
6. **首个里程碑的优先 agent**：建议先只做 Claude Code，M4 再扩展。
7. **成员与身份**：成员表是否需要姓名以外的信息（角色、邮箱）？agent 作为执行者是否单独计入人员贡献统计？（建议：计入，并与人分开显示）
8. **报告是否入库**：`reports/` 默认 gitignore 还是提交？（建议：默认不提交，`--commit` 时提交）
9. 中英文：命令输出、模板、文档默认语言？（建议：模板双语，跟随 `project.yaml` 的 `language` 设置）
