# wd2law Dev-Plan

[English](DEVPLAN.md) | **简体中文**

依据 [ROADMAP.zh-CN.md](ROADMAP.zh-CN.md)（已审核通过，采用第 6 节全部建议）。本轮实现 M0–M4 与 M5 的全局注册部分；多仓库工作区与 M6 留到下一轮。
本计划完成后，同样的任务会导入 `.wd2law/`，此后由 wd2law 管理自身进度（dogfooding）。

## 已定决策

| 项 | 决定 |
|---|---|
| CLI | Go 单二进制，唯一外部依赖 `gopkg.in/yaml.v3`；内容（skills/commands/模板）用 `go:embed` 打包 |
| 数据格式 | `project.yaml` 纯 YAML；其余为 Markdown + YAML frontmatter；事件为 JSONL |
| 冲突控制 | 一个任务一个文件、一个 session 一个文件、事件按月追加 |
| 命令合并 | `adopt` 并入 `init`（`--detect`），`resume` 并入 `continue` |
| `save` | 默认只提交 `.wd2law/`；`--code` 才含代码，`--push` 才推送 |
| 首要 agent | Claude Code；同轮接入 Codex、Gemini CLI、Cursor、OpenCode、pi、Hermes、generic |
| 报告 | `reports/` 默认 gitignore；agent 执行者单独统计并与人分开显示 |
| 语言 | `project.yaml` 的 `language`（`zh` / `en`）决定 CLI 输出与模板语言 |
| 节约 token | 2 个 skill（正文各约 25 行，细节放 references 按需读）；16 个 command 合计约 100 行；规则区块 = 3 行工作流 + 3–5 行项目规则；CLI 默认紧凑输出 |

## 数据布局

```
.wd2law/
  project.yaml                 # name, type, language, members, conventions, schema_version
  README.md                    # CLI 自动生成的总览（给人看，agent 用 status 代替）
  plans/M1/_milestone.md       # 里程碑 frontmatter + 描述
  plans/M1/T01.md              # 任务 frontmatter + 验收标准/备注
  sessions/active/S<ts>.md     # 进行中 session
  sessions/archive/YYYY-MM/    # 已归档 session
  decisions/D001-<slug>.md     # ADR
  handoff.md                   # 最近交接
  events/YYYY-MM.jsonl         # 事件流水（统计与图表唯一数据源）
  reports/                     # gitignore
  local/                       # gitignore：当前设备状态
```

公共字段：`id title status created_at updated_at created_by updated_by owner assignees reviewer planned_start due started_at finished_at estimate actual refs`（按实体取用）。
事件：`{ts, by, actor, device, branch, kind, id, from, to, note}`。

## 任务

### M0 · 规格与骨架
- [x] M0-T01 `docs/spec.md`：目录、字段、状态机、ID、事件格式
- [x] M0-T02 Go 模块与目录骨架、命令分发、`version`
- [x] M0-T03 存储层：定位 `.wd2law/`、frontmatter 读写、事件追加、身份识别（git 用户、agent、设备、分支）

### M1 · 初始化与规则
- [x] M1-T01 `init`：参数化（agent 负责问答后传参）、`--detect` 扫描存量项目、幂等
- [x] M1-T02 项目类型模板（library、service、web-app、cli、monorepo、docs、generic，中英双语，各 3–4 条规则）
- [x] M1-T03 托管区块写入 `CLAUDE.md` / `AGENTS.md`，`rules sync`
- [x] M1-T04 `status`（紧凑文本 / `--json`）、自动生成 `.wd2law/README.md`

### M2 · Session 生命周期
- [x] M2-T01 `session start / checkpoint / close / list`，当前 session 记在 `local/`
- [x] M2-T02 `context`：续做所需最小上下文（handoff 摘要、当前 session、当前任务、下一个任务）
- [x] M2-T03 `done`：任务完成 → 关闭并归档 session → 输出清理清单
- [x] M2-T04 `save`：生成 `handoff.md`，提交 `.wd2law/`（`--code`、`--push` 可选）
- [x] M2-T05 `clean`：归档过期 session、清理孤立 local 状态

### M3 · 规划与进度
- [x] M3-T01 `ms add/set/list`、`task add/set/show/list/next`、`plan import`（一次调用导入整份计划，省 token），依赖与阻塞链
- [x] M3-T02 `decide`（ADR）、`log`（事件查询）
- [x] M3-T03 `report` 数据层：完成率、计划/实际偏差、燃尽序列、人员与 agent 贡献、阻塞链
- [x] M3-T04 `report` 渲染：单文件 HTML 幻灯片（8 页、亮/暗、翻页/全屏/打印）、SVG、Mermaid、CSV、JSON
- [x] M3-T05 `wd2law-report` skill

### M4 · 安装器与多 agent
- [x] M4-T01 内容源：`wd2law` skill（含 references）、`wd2law-report` skill、16 个 command
- [x] M4-T02 adapter：claude、codex、gemini（TOML）、cursor、opencode、pi、hermes、generic
- [x] M4-T03 `install / uninstall / doctor`，自动探测本机 agent，只动 wd2law 托管文件
- [x] M4-T04 `install.sh`（go install 或下载二进制）

### M5（部分）· 全局
- [x] M5-T01 `~/.wd2law/projects.json` 注册表；`status --all`、`report --all`

### 验证
- [x] V-T01 单元测试：存储、事件、统计、渲染、安装快照
- [x] V-T02 端到端：临时仓库跑 init → start → task → done → save → report
- [x] V-T03 dogfooding：用 wd2law 导入本计划并生成进度报告

## 进度

本轮任务已全部完成并通过测试；实时进度见 `wd2law status`（`.wd2law/`）。

## 留到下一轮
- M5 多仓库工作区（`workspace.yaml`、跨仓库任务引用）
- M6 复盘（retro）、数据格式迁移、PPTX 导出、定时周报、文档站
- 核实 T3 Code 与 "DeepSeek harness" 的接入方式（T3 Code 预计复用 codex/claude adapter）
