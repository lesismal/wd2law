# wd2law

[English](README.md) | **简体中文**

**w**or**d** **to** **law**（取自 "word to law"：把一句话变成要遵守的规矩）—— 面向 AI 编程 agent 的项目管理工具。一个小巧的 Go CLI，加上几个 skill 和斜杠命令，让 Claude Code、Codex、Gemini CLI、Cursor、OpenCode、pi、Hermes 和 DeepSeek Harness 使用同一套工作流：roadmap → dev-plan → 工作 session → 交接 → 完成 → 报告。

**文档：** [lesismal.github.io/wd2law/zh.html](https://lesismal.github.io/wd2law/zh.html) —— 安装、命令、常见问题、数据规格。

- **纯文件，放在仓库里。** `.wd2law/` 以 Markdown/YAML/JSONL 保存里程碑、任务、session、决策和事件日志。提交它即可在另一台机器上继续；也可以 git-ignore 它，只留在本地。
- **谁、何时、在哪。** 每条记录和事件都带有时间、人、agent 和分支，从不记录机器名或个人路径。
- **规则真正生效。** `wd2law done` 会先执行项目的 build 和测试，并确认已满足哪些验收标准，然后才标记完成。`wd2law doctor` 会指出格式正确但内容不合理的记录，例如标题写成状态词、没有 session 就完成的任务；agent 安装漂移按 agent 汇总成一行（`--verbose` 才列出文件）。可选的 Claude Code hooks 会在每次开始会话时带入上下文，并在 session 之外有改动时提醒。
- **任务与代码关联。** session 记录期间的提交。session 之外的提交会在 `wd2law context` 中提示，可用 `wd2law task adopt` 补录。并行的 agent 会认领任务，认领在 git worktree 之间可见，两个 agent 不会领到同一个任务。任务和里程碑可以设置 token 预算。
- **Token 统计。** `wd2law tokens` 读取本机上 Claude Code、Codex、DeepSeek Harness 和 Hermes 的日志（只读数量，从不读内容）。它按人、agent、模型、代码模块、里程碑、任务和天拆分用量，并可估算成本。
- **多仓库当一个用。** 工作区（`wd2law workspace`）列出成员仓库，`status`、`context`、`report` 把它们当作一个来看，在工作区根目录用 `wd2law start <成员>` 就能进入其中一个开始工作。
- **节约 token。** 约 5 行工作流规则，2 个按需加载细节的 skill，以及简短的命令提示词。CLI 只输出 agent 需要的内容（`wd2law context`），所有数字和图表都由它自己计算。
- **可直接用于演示的报告。** `wd2law report` 生成一份 16:9 的 HTML 幻灯片，包含以下页面：
  - 封面：周期、范围与整体完成度
  - 执行摘要：结论、四项 KPI、剩余任务曲线与下一步
  - 里程碑记分卡：每个里程碑的状态、进度、交付与偏差
  - 当前里程碑排期：计划截止 vs 实际完成，一行一个任务
  - 交付明细：在途任务与最近完成
  - 团队与投入：成员、进行中的 session，以及按 agent、模块、按天的 token
  - 风险与关注：需要跟进的项与结论
  - 团队页（有 `wd2law team` 数据时）：流水线、任务所处阶段，以及每个成员的用时、交出、审核和 token
  - 周期对比（`--compare`）作为摘要页上的 delta

  它还会把每张图表输出为可用于 PowerPoint 的 SVG，并把整份幻灯片导出为可编辑的原生 `.pptx`（`--format pptx`），另有 Markdown/Mermaid 和 CSV。

  **周报与月报。** `--period weekly|monthly` 取上一个完整的周或月，`--compare` 把再上一期放在旁边对比（幻灯片、Markdown 和 JSON 里都有）。cron 因此不用算日期：

  ```bash
  0 8 * * 1  cd ~/work/acme && wd2law report --period weekly  --compare --commit
  0 8 1 * *  cd ~/work/acme && wd2law report --period monthly --compare --commit
  ```

## 安装

```bash
git clone https://github.com/lesismal/wd2law && cd wd2law && sh install.sh
```

该脚本用 Go 1.25+ 构建 CLI 并运行 `wd2law install`。这个命令会找出本机上的 agent，并为每个 agent 安装 skill 和命令。可用 `wd2law install --agent claude,codex` 显式指定 agent，或用 `--project` 只安装到单个仓库。Claude Code 和 DeepSeek Harness 会保持 `/` 菜单精简：只有 `/wd2law` 和常用命令（`start`、`note`、`save`、`continue`、`done`、`status`、`clean`、`team`、`spawn`、`loop`、`want`、`load`）；其余命令通过 `/wd2law <command>` 运行。`wd2law uninstall` 只删除 wd2law 写入的文件。hooks 需要显式开启：`wd2law install --agent claude --hooks` 安装 Claude Code hooks；在仓库内运行 `wd2law install --git-hooks` 会为提交追加 `Wd2law-Task` trailer，并把每个提交关联到当前 session。

| agent | 命令 | skill |
|---|---|---|
| Claude Code | `/wd2law-*` | `~/.claude/skills` |
| Codex | `/prompts:wd2law-*` | `~/.codex/skills` |
| Gemini CLI | `/wd2law-*`（TOML） | 通过 `~/.wd2law/skills` |
| Cursor、OpenCode | `/wd2law-*` | 通过 `~/.wd2law/skills` |
| pi | `/wd2law-*` | `~/.pi/agent/skills` |
| Hermes | 说 `wd2law-<name>` | `~/.hermes/skills/wd2law` |
| DeepSeek Harness（CLI 和 Desktop） | `/wd2law` + 常用命令；其余用 `/wd2law <command>` | `~/.dsh/skills` |
| T3 Code | `/wd2law-<name>`——每个命令都是一个 skill，composer 里直接可选 | `~/.gemini/config/skills`（它的 Antigravity 线程从这里加载）；`wd2law load --agent t3` 加入项目 |

### 更新

装好 wd2law 之后，用它自己更新：

```bash
wd2law update               # 最新版本、agent 的文件和当前项目
wd2law update --all         # …… 以及本机注册的所有项目
wd2law update --dry-run     # 只显示会改什么，不写入
```

`update` 做三件事：
1. **程序本身。** 向 GitHub 查询最新的发布版本，按原来的安装方式替换程序：发布包下载后用 `SHA256SUMS` 校验；`go install` 装的用 `go install …@vX.Y.Z` 重新编译到同一个目录；从克隆目录编译的不替换（拉取代码后自己重新编译）。替换后由新程序完成第 2、3 步，所以它们总是运行新版本的代码。`--version vX.Y.Z` 指定版本；`--no-self` 跳过这一步。
2. **agent 的文件。** 重装 `~/.wd2law/installed.json` 记录的每一处安装（全局的和单仓库的）：有变化的文件被覆盖，不再发布的文件被删除，你自己放在相同路径的文件被跳过。
3. **项目。** 在当前项目（`--all`：所有已注册的项目）里，发布版本改了数据格式时迁移 `.wd2law/`，并刷新 `CLAUDE.md`/`AGENTS.md`/`GEMINI.md` 中的规则区块。有未提交改动的文件会被跳过并列出。不会自动提交：在每个有改动的项目里运行 `wd2law save "wd2law update"`。`--self-only` 跳过这一步。

当前项目需要 `wd2law update` 时，`wd2law` 和 session-start hook 会提示（只检查本地，不联网）。

也可以在克隆目录里拉取代码并再次运行安装脚本（`cd wd2law && git pull && sh install.sh`）。在克隆目录之外运行时（例如通过 curl 管道执行），安装脚本会用 `go install` 安装最新的 `vX.Y.Z` 标签；设置 `WD2LAW_VERSION=v1.2.0` 可以安装指定版本。

## 使用

日常只需要 11 个命令（`wd2law help`），其余命令见 `wd2law help all`：

```bash
wd2law                       # 当前在做什么、下一步
wd2law start [任务]          # 开始工作；不指定任务则取下一个就绪任务
wd2law note "进展"           # 记录进展
wd2law save ["备注"]         # 写交接并提交；--all：连同所有改动；--proj：含整个项目的进度
wd2law continue [任务]       # 接着工作：当前 session、你最近打开或暂停的 session，或下一个就绪任务
wd2law done ["总结"]         # 验证并完成任务，保存交接，列出清理项
wd2law status                # 进度概览
wd2law clean                 # 归档已关闭和过期的会话，删除临时文件
wd2law team [M|任务] ["目标"]  # 带领团队：本 session 成为多个成员 session 的主管
wd2law spawn <成员|角色>     # 团队中：由你自己 agent 的原生 subagent 启动成员，而不是由 wd2law 启动
wd2law loop [M|任务] ["目标"]  # 不需要主管 agent 的团队：由 wd2law 合并、补充角色、重启 agent
wd2law want "需求"           # 把需求加入 loop 处理的队列
wd2law load                  # 切换 agent 或账号后：把所有已注册项目加入 Claude 的 environment、Codex 的 project、DeepSeek Harness 的工作区
```

在仓库内，于你的 agent 中：

Claude Code 的 `/` 菜单只列出主命令和常用命令：`/wd2law`、`/wd2law-start`、`/wd2law-note`、`/wd2law-save`、`/wd2law-continue`、`/wd2law-done`、`/wd2law-status`、`/wd2law-clean`、`/wd2law-team`、`/wd2law-spawn`、`/wd2law-loop`、`/wd2law-want`、`/wd2law-load`。`/wd2law <命令> [参数]` 可以调用其余任何命令（`/wd2law init`、`/wd2law report`、`/wd2law plan M2`），单独 `/wd2law` 显示当前进展。也可以直接用自然语言告诉 Claude（如"记录一个决策""拆分 M2 的任务"），它会自己调用对应的命令。

| 命令 | 作用 |
|---|---|
| `/wd2law-init` | 询问项目类型、语言和 agent，然后写入 `.wd2law/` 以及 `CLAUDE.md`/`AGENTS.md` 中的规则区块；在已有历史的仓库里，根据 git 和项目文档起草 roadmap 和 dev-plan，带上真实的日期和作者 |
| `/wd2law-roadmap`、`/wd2law-plan` | 先定里程碑，再拆出带验收标准的任务 |
| `/wd2law-start`、`/wd2law-continue` | 开始或继续工作；continue 会先检查任务是否已经完成 |
| `/wd2law-note` | 在暂停或切换前保存进度 |
| `/wd2law-session`、`/wd2law-context` | 当前 session 的进度（或列出、暂停、恢复、关闭）；不启动任何工作的最小上下文 |
| `/wd2law-task` | 查看、列出或更新任务；下一个可做的任务 |
| `/wd2law-done` | 验证任务、标记完成、归档 session 并列出清理事项 |
| `/wd2law-save` | 写交接并提交 `.wd2law/`（`--push` 用于共享） |
| `/wd2law-status`、`/wd2law-report` | 进度视图，或报告幻灯片 |
| `/wd2law-projects` | 本机注册的所有项目：进度、里程碑、会话、token、最近活动 |
| `/wd2law-tokens` | 按人、agent、模型、模块、里程碑、任务或天统计 token 用量 |
| `/wd2law-log` | 事件历史：改了什么、谁、何时 |
| `/wd2law-review`、`/wd2law-decide`、`/wd2law-clean`、`/wd2law-doctor`、`/wd2law-security`、`/wd2law-rules`、`/wd2law-install`、`/wd2law-update` | 评审、ADR、日常维护、安全扫描、安装、更新或移除 agent 文件 |

CLI 也可以单独使用：

```bash
wd2law init --lang en --type service --agents claude,codex
wd2law plan draft > plan.md                # 已有仓库：从 git 生成大纲，每个标签一个里程碑，每个 PR 一个任务
wd2law plan import --dry-run plan.md       # 修改后预览日期和负责人，再去掉 --dry-run 导入
wd2law ms add "Core API" --due 2026-12-20 --owner alice
wd2law task add M0 "Order endpoint" --due 2026-12-10 --accept "POST /orders returns 201"
wd2law start M0-T01
wd2law note "handler + tests done"
wd2law session checkpoint -m "auth next" --next "wire auth;load test"   # full form: next steps, blockers
wd2law done "orders shipped" --check all   # conventions.verify 开启时先跑 build/test
wd2law task adopt --untracked --ms M0 "Hotfixes"   # 补录 session 之外的提交
wd2law task set M0-T02 --budget 2M             # token 预算，用到 80% / 100% 时提醒
wd2law retro --since 2026-11-01                 # 本期的数字和它建议的规则；--apply 写入
wd2law doctor --strict                         # 记录质量警告也让 CI 失败
wd2law security                                # 密钥 + 依赖漏洞扫描；每个新发现建一个修复任务
wd2law save --push
wd2law save "发布说明" --all              # 连同仓库里的所有改动一起提交（原 --code）
wd2law save --proj                         # 交接中包含整个项目的进度
wd2law save --proj-all                     # 对本机注册的每个项目都这样做
wd2law tokens --by person,module --since 2026-12-01
wd2law report --since 2026-12-01 --open
wd2law status --all            # 所有已注册的项目
wd2law projects                # 以表格列出这些项目；add|scan|remove|prune 管理列表
wd2law load                    # 把它们都加入各 agent 应用：Claude 桌面版的 environment（当前登录的账号）、Codex 应用的 project、DeepSeek Harness 的工作区；只添加；--agent claude,codex,dsh 限定应用，--dry-run 只显示将添加的
wd2law workspace init --name acme   # 在一个放仓库的目录里：加入成员，然后统一查看与推进
```

`wd2law -h`（以及 `wd2law <命令> -h`）在以下情况输出简体中文帮助：`--lang zh`、`WD2LAW_LANG=zh`、在语言为 `zh` 的项目内，或系统 locale 为 `zh_CN`。报告（`wd2law report` 生成的幻灯片、SVG 和 Markdown）始终为中英双语，与 `init` 时的 `--lang` 无关。

### 团队

`wd2law team M3` 把当前 session 变成一个 agent 团队的**主管**。成员的角色就是团队流水线的各个阶段（默认 实现 → review；`--pipeline impl,review,test`；互相独立的任务用 `--mode router`）。每个成员在自己的 git worktree 中工作，每个任务一个分支。

```bash
wd2law team M3 "导出功能" --pipeline impl,review   # 主管 session + 团队 TM1
wd2law team staff                           # 按就绪任务建好 worktree、分支和简报，不启动 agent
wd2law spawn dev1                           # 由你 agent 的原生 subagent 按简报启动一个成员
wd2law team inbox --wait 10m                # 消息，以及等待主管处理的事
wd2law team merge                           # no-ff，按依赖顺序；冲突或测试失败 → 撤销合并，任务退回
wd2law done "导出功能完成"                    # 结束团队：停止成员、导入记录、移除 worktree
```

等待另一个仓库的任务（`--deps api:M1-T03`）在对方完成前不会派给成员，完成后自动就绪；`team status` 和 `loop status` 会给出在那个仓库里执行的一条命令（`wd2law -C ../api start M1-T03`）。用里程碑开始的团队还会自动纳入之后添加到该里程碑的任务，计划变长不需要 `team add`。

`team staff` 建的成员是 `host` 成员：wd2law 准备好 worktree、分支、分派和简报，由主管自己的 agent 用**原生 subagent 工具**启动 —— 同一轮里启动所有等待的简报，让它们并发运行（DeepSeek Harness `subagent`，`name` 用成员 id；Claude Code 的 Agent 工具；Codex subagents；Gemini CLI subagents；Hermes `delegate_task(tasks=[...])`）。成员继承主管的 preset 和全部工具，在自己的 worktree 里做完整任务。agent 没有 subagent 工具时才用新 session 或终端。

成员运行 `wd2law team join TM1 dev1`（由 wd2law 启动的成员直接 `wd2law start` 即可），在任务分支上提交，用 `wd2law done` 结束本阶段：任务交给下一个角色的成员，最后进入主管的合并队列。review 和测试成员用 `wd2law done` 通过，用 `wd2law team review <任务> --changes "..."` 退回。成员之间可以直接发消息（`wd2law team msg rev1 "..."`，默认抄送主管），也可以发给主管。计划只由主管写入：成员的进展在主管那边运行 wd2law 时记入记录。详见[团队参考](content/skills/wd2law/references/team.md)。

### Loop：长时间运行的团队与需求队列

`wd2law loop` 运行一个不需要主管 agent 的团队。驱动器是普通的循环（等待时不花 token）：合并通过所有阶段的任务，为有工作的角色添加成员，并启动它们的 agent，每个进程用新的简报只做一个任务阶段。失败的 agent 按退避重试，连续失败几次后暂停。工作合到 `loop/TM<n>`；你同意后用 `wd2law loop land` 合入你的分支。loop 里没有 agent session 去启动原生 subagent，所以由 wd2law 自己启动成员（claude-code 和 codex 有内置模板）；有 agent session 时优先用 `team` + `team staff`。

```bash
wd2law want "CSV 导出" --prio high           # 需求 R1
wd2law task add M3 "CSV 写入" --accept "..."; wd2law want link R1 M3-T01
wd2law loop M3 --roles impl:2,review --for 8h   # 前台运行：放在终端、tmux 或 nohup 中
wd2law loop status                          # 驱动器、轮次、需求、等待你处理的事
wd2law loop stop; wd2law loop land          # 把 loop/TM1 合入原分支（不 push）
```

`wd2law loop --once` 只运行一个 tick，供 cron 或 agent 自己的循环调用。

### 工作区：多仓库当一个用

工作区是项目之上可选的一层：一个目录的 `.wd2law/workspace.yaml` 列出成员仓库。每个成员仍然是完整的 wd2law 项目，工作区只是把它们放在一起查看与推进。

```bash
wd2law workspace init --name acme     # 在放这些仓库的目录里
wd2law workspace add api web docs     # 每个都是 wd2law 项目
wd2law status                         # 每个成员一行，外加合计
wd2law workspace show                 # 再加上每个成员的里程碑和进行中的工作
wd2law context                        # 每个成员接下来要做什么
wd2law workspace loop --for 8h        # 每个仓库一个 loop：有就绪工作才启动
wd2law start web:M2-T01               # 从这里进入 web 开始工作
wd2law task add M2 "发布 SDK" --deps web:M2-T01   # 依赖另一个仓库的任务
wd2law report                         # 覆盖所有成员的汇总幻灯片
```

`wd2law workspace loop` 驱动整个工作区：每个仓库各有自己的 loop（各自的分支、成员和合并），只有当它现在有能做的活时才启动 —— 因此等待别的仓库的仓库会在对方完成后自动开始。`--land` 会把每个完成仓库的工作合入它的基础分支；不加时，你准备好后逐个合入（`wd2law -C api loop land`）。你手动带团队的仓库不会被接管。

一个成员里的任务可以等待另一个成员里的任务：`wd2law task add M0 "..." --deps api:M0-T02`。那个任务完成或放弃后它才就绪，`task show` 会显示每个依赖及其状态，`doctor`（L08）报告后来无法解析的引用。在成员仓库里项目总是优先，所以那里的 `wd2law status` 显示该项目自己。`workspace.yaml` 的成员路径相对工作区根，布局相同的检出因此共用同一个文件。

批量计划使用 `wd2law plan import plan.md`（格式见 [规划参考](content/skills/wd2law/references/planning.md)）。

中途接入：`wd2law plan draft` 把 git 历史整理成大纲，每个标签一个里程碑，每个 PR 一个任务，每个任务都带着它的提交。agent 参照 ROADMAP、TODO、CHANGELOG 等文档修改大纲，补上计划中的工作。之后用 `plan import` 导入：已完成的任务和里程碑按提交和标签记录时间，并记在提交作者名下，所以燃尽图、甘特图和贡献统计反映的是真实的历史。重复运行只会添加新的内容。有多个仓库时逐个接入，再用 `wd2law report --all` 或工作区（`wd2law workspace`）汇总查看。数据格式见 [docs/spec.zh-CN.md](docs/spec.zh-CN.md)。

## 开发

```bash
go test ./...
```

[ROADMAP.zh-CN.md](ROADMAP.zh-CN.md) 和 [DEVPLAN.zh-CN.md](DEVPLAN.zh-CN.md) 描述了项目方向。进度用 wd2law 自身在 `.wd2law/` 中跟踪。

### CI 与发布

GitHub Actions 不在普通提交和推送时运行，只由 tag 触发或手动运行：

| 触发方式 | 运行内容 |
|---|---|
| tag `vX.Y.Z`（正式版本） | 测试和覆盖率，然后编译 Linux、macOS、Windows（amd64 和 arm64）的二进制文件，连同 `SHA256SUMS` 发布为 GitHub Release |
| 其他 `v*` tag，例如 `v0.3.0-rc1` | 只跑测试和覆盖率 |
| Actions → CI → Run workflow | 在任意分支上跑测试和覆盖率 |

测试在 Linux 和 macOS 上以 `-race` 运行。覆盖率总数和覆盖最低的 20 个函数显示在该次运行的摘要页上，完整的 HTML 报告在 `coverage` artifact 中。

```bash
git tag v0.2.0 && git push origin v0.2.0   # 发布
sh scripts/build-release.sh 0.2.0 dist     # 在本地生成同样的压缩包
```
