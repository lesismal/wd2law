# wd2law 功能完善提案（待审核）

> 日期：2026-12-05 · 状态：**已实现**（M8，决策 D007–D012）
>
> 与提案的差异：
> - 被他人认领时 `session start` 以退出码 1 失败（提案写的是 2），与其他错误保持一致。
> - hooks 的 session-start 输出上限是 800 字符，stop 的提醒是 400 字符。pre-compact 时 agent 收不到输出，所以只在 session 日志记一笔；压缩后由 session-start（source=compact）提醒 agent 重新确认上下文。
> - session 关闭后 1 小时内的提交也算作该 session 的工作（适配"done → 提交 → save"的顺序）。
> - stop 提醒不把 CLAUDE.md、AGENTS.md 等规则文件的改动算作任务工作。
>
> 原始状态：proposed · 依据：当前代码（v0 / 28 of 37 任务完成）、`.wd2law/` 自身数据、ROADMAP M5/M6 剩余任务。
> 已在 ROADMAP 中的（workspace、跨仓库引用、retro、迁移、PPTX、定时周报、文档站）不重复提。

## 0. 观察到的问题（提案的出发点）

现在 wd2law 的"法"大多靠 agent 自觉执行，CLI 只在被调用时生效。用 wd2law 管理自己，就暴露出几处缺口：

| 现象 | 证据 | 说明 |
|---|---|---|
| 工作发生在 session 之外 | 12-05 15:23 以后的 projects 表格、DeepSeek 支持、路径脱敏三项工作只留下 D003–D005 三条决策，没有 task、没有 session，token 也没归到任务 | agent 忘了 `session start`，进度和统计就漏了 |
| 记录质量没人检查 | D003 标题是 `accepted`（内容其实是"中文帮助"）；M0–M4 的截止日全是创建当天 | CLI 只校验格式，不校验内容是否合理 |
| `done` 不验证 | `done` 只输出清理清单；`conventions.test` 已配置但从不执行；验收标准不逐条确认 | "完成"依赖 agent 的判断 |
| 任务与代码脱节 | session/task 不记录 commit；只有 handoff 记了一个 HEAD | 报告里看不到"这个任务改了什么" |
| 并行 agent 会撞车 | `task next` 不知道别的 agent 已在做；没有认领机制 | 多 worktree / 多 agent 并行越来越常见 |

下面 6 个提案按优先级排序。P1 解决"法不落地"，P2 增强协作和可追溯，P3 是可选扩展。

---

## P1-A · Agent hooks：让流程自动发生

**目标**：不依赖 agent 记得调用；在 agent 生命周期的关键点由 hook 调 wd2law。

**新命令**

```
wd2law hook <event> [--agent claude|codex|...]    # 供 hook 调用；stdout 为注入给 agent 的文本，可能为空
wd2law install --hooks                            # 安装 hooks（默认不装，需显式开启）
```

| event | 触发点（Claude Code） | 行为 |
|---|---|---|
| `session-start` | SessionStart | 输出 `wd2law context` 的精简版（≤5 行）；有 handoff 则提示 |
| `pre-compact` | PreCompact | 有活跃 session 时提醒先 `checkpoint`（或自动写一条只含时间的 checkpoint） |
| `stop` | Stop | 本轮改了文件但没有活跃 session → 输出一行提醒："有改动但不在任何 wd2law session 中，`wd2law session start <任务>` 或 `wd2law task add ...`" |
| `post-commit` | git post-commit（见 P2-A） | 记录 commit 到活跃 session |

- 首批支持 Claude Code（`settings.json` hooks）和 Codex（如其 hooks 可用）；其余 agent 降级为不装。
- 静默原则：没有可说的就不输出，避免 token 开销。每个 hook 输出硬上限 400 字符。
- 安装写入的 hooks 条目带 `wd2law` 标记，`uninstall` 只删自己的。

**契约变更**：新增 `hook` 子命令和 `install --hooks`，需 `wd2law decide`。

**工作量**：中（~1.5 天）。

**待定**：`pre-compact` 是只提醒，还是自动写 checkpoint？（建议：只提醒，自动写的内容没有信息量）

---

## P1-B · `done` 验证关卡

**目标**：让"完成"有据可查。

```
wd2law done [<任务>] -m "总结" [--check 1,2,3 | --check all] [--no-verify --reason "..."]
```

1. **自动验证**：按顺序执行 `project.yaml` 的 `conventions.build`、`conventions.test`（存在才执行），超时默认 10 分钟（`conventions.verify_timeout` 可调）。失败 → 退出码非零，任务保持 `doing`，stderr 输出失败命令和最后 20 行输出。
2. **验收标准逐条确认**：任务有 `--accept` 时，`done` 列出它们；必须用 `--check` 指明已满足的条目，未全部满足则任务进入 `review` 而不是 `done`。
3. **跳过**：`--no-verify` 必须带 `--reason`，原因写入事件 `task.status` 的 meta，报告和 `log` 中可见（"跳过验证：…"）。
4. 事件记录：`verify: {build: ok, test: ok, duration: 42s}`、`checked: [1,2]`。

**兼容性**：这会改变 `done` 的现有行为（原来一定成功）。建议加 `conventions.verify: true|false`，新项目 `init` 默认 true，已有项目默认 false，`doctor` 提示开启。

**工作量**：小（~1 天）。

---

## P1-C · `wd2law lint`：记录质量检查

**目标**：发现"格式对、内容不对"的记录，供 agent 在 `save` 前修正。可并入 `doctor`（建议并入：`doctor` 已是"检查并修复"的入口，不增加命令）。

规则（每条有 ID，可在 `project.yaml` 的 `lint.ignore` 中关闭）：

| ID | 检查 | 例子 |
|---|---|---|
| L01 | 标题是状态词、ID 或少于 2 个字 | D003 `accepted` |
| L02 | 截止日早于或等于创建日、开始日晚于截止日 | M0–M4 |
| L03 | `done` 的任务没有任何 session 或事件证据 | 直接 `task set --status done` |
| L04 | 任务没有验收标准 | |
| L05 | 决策缺 背景/决定/影响 任一节 | |
| L06 | 有提交但不属于任何 session（依赖 P2-A） | 15:23 后的工作 |
| L07 | `doing` 超过 N 天无事件；session `open` 超过 N 天 | |

输出：`doctor` 已有格式不变，新增 `lint` 段；`--json` 给出 `{id, rule, target, message}`。lint 只警告，不影响退出码（除非 `--strict`，供 CI 用）。

**同时修**：`decide` 拒绝 L01 类标题（直接报错），从源头避免。

**工作量**：小（~1 天）。

---

## P2-A · 任务 ↔ 提交关联

**目标**：每个任务能回答"改了哪些提交、哪些文件"。

- `session start` 记录 `start_commit`；`checkpoint`/`done` 记录当时 HEAD；session 的提交范围 = `start_commit..end_commit`（仅当前分支，排除 `.wd2law/` 的 save 提交）。
- 可选 git hook（`wd2law install --git-hooks`）：
  - `prepare-commit-msg`：有活跃 session 时追加 trailer `Wd2law-Task: M1-T03`（可在 `project.yaml` 关闭）。
  - `post-commit`：把 commit 写进活跃 session 的事件。
- `task show` 新增"提交"段；`report` 任务表新增"提交数 / 改动行数"列；`log --id M1-T03` 包含相关提交。
- 无 session 的提交 → `context` 显示一行 `⚠ 3 个提交不属于任何任务`，并给出 `wd2law task adopt <commit范围> --ms M5 "标题"`：补建一个已完成的任务并关联这些提交（解决"工作在 session 之外"的事后补录）。

**数据**：事件 meta 增加 `commits`；不新增文件。trailer 和 `task adopt` 属契约变更。

**工作量**：中（~2 天）。

---

## P2-B · 任务认领与并行 agent

**目标**：多个 agent / worktree 同时工作时不抢同一个任务。

- `session start <任务>` 自动认领：任务写入 `claimed_by: <actor>@<device>/<branch>` 和 `claimed_at`。
- `task next` 跳过已认领任务；`task next --all` 显示被谁认领。
- 已被别人认领时 `session start` 报错（退出码 2），提示 `--steal` 强制接手（写事件，原认领者在 `context` 中看到"任务被 X 接手"）。
- 认领租约：`claim_ttl`（默认 24h）内无事件视为过期，可直接认领。
- **同仓库多 worktree**：worktree 共享 `git rev-parse --git-common-dir`；认领锁另存一份在 `<common-dir>/wd2law/claims.json`，让还没提交 `.wd2law/` 的 worktree 之间也能互相看见。跨设备则靠提交后的 `claimed_by`。
- `context` 显示其他进行中的 session（谁、哪个任务、哪个分支），便于 agent 避让。

**工作量**：中（~2 天）。

**待定**：认领锁放 git common dir 是否可接受？（替代方案：`~/.wd2law/claims/<project>.json`，只覆盖单机）

---

## P2-C · Token 预算

**目标**：在 token 统计之上加约束，让成本可控。

```
wd2law task add M1 "标题" --budget 2M        # 也可 ms add/set --budget
wd2law task set M1-T03 --budget 5M
```

- `context` 和 `session checkpoint` 输出预算使用率；超过 80% 输出一行警告，超过 100% 警告并在 `report` 风险页列出。
- `--budget` 单位支持 `500k`、`2M`；也可按成本 `--budget $5`（需配置 `pricing`）。
- 只警告不阻止；`tokens --by task` 增加 budget / used / % 列。

**工作量**：小（~0.5 天，依赖已有的按任务归集）。

---

## P3（可选，列出供取舍）

| 提案 | 说明 | 建议 |
|---|---|---|
| `wd2law mcp` | 以 MCP server 暴露 context/task/session，agent 不用解析 CLI 文本 | 暂缓：CLI 已够用，MCP 增加维护面；等有 agent 不能跑 shell 再做 |
| GitHub Issues 同步 | `wd2law sync github`：任务 ↔ issue 单向导出或双向 | 暂缓：双向同步复杂；可先做单向导出（`report --format issues`） |
| 计划准确度 | 预估 vs 实际、延期率，按人/agent 统计 | 并入 M6-T01 retro |
| `wd2law ask "..."` | 自然语言查询事件历史 | 不做：由 agent + `log --json` 完成，CLI 不碰模型 |

---

## 建议实施顺序

1. **P1-C lint + decide 校验**（最小，马上能修正自身数据）
2. **P1-B done 验证关卡**
3. **P1-A hooks**（Claude Code 先行）
4. **P2-A 提交关联**（`task adopt` 补录 15:23 后的工作）
5. **P2-B 认领** → **P2-C 预算**

建议新增里程碑 **M8 · 流程落地与协作**，审核通过后用 `wd2law plan import` 一次导入；每个涉及参数/输出的提案在实现前 `wd2law decide` 记录。

## 需要你决定

1. 6 个提案中哪些采纳、哪些推迟？
2. P1-B：已有项目默认关闭验证，是否同意？
3. P1-C：lint 并入 `doctor`，还是单独 `wd2law lint`？
4. P2-B：认领锁放在 git common dir 是否可以？
5. M8 放在 M5/M6 之前还是之后？（建议之前：它让后续工作的记录更可靠）
