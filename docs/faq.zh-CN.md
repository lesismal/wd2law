---
title: 常见问题
layout: default
---

# 常见问题

[English](faq.html) · [首页](zh.html) · [数据规格](spec.zh-CN.html)

## `note` 和 `save` 有什么区别？

它们写的地方不同，读者也不同。

| | `wd2law note "进展"`（即 `session checkpoint`） | `wd2law save` |
|---|---|---|
| 写到哪 | **当前 session**：`last`、可选 `--next` / `--blocker`、一行日志 | **`handoff.md`**，交接文件 |
| 内容 | 这个 session 做到哪、下一步、卡在哪；顺便刷新任务认领 | 进行中的 session 及其任务和下一步、最近事件、不属于任何任务的提交 |
| git | 不提交（状态在 `.wd2law/`） | 提交 `.wd2law/`；被 gitignore 时只提示；`--all` 连仓库其余改动一起提交，`--push` 推送 |
| 读者 | 你自己，这个 session | 下一位：另一个 agent、另一个人、另一台机器 |
| 时机 | 上下文变长、暂停前、阶段完成 | 换手、下班、push 前 |

一句话：`note` 是给自己留的进度书签，`save` 是接手所需的一切。任务完成时 `wd2law done` 会自动 `save`，所以日常很少单独敲它。

## `loop` 为什么不需要主管？

`team` 里的主管是一个 agent session：它读成员消息、决定谁做什么、负责合并。这需要模型一直在跑，要花 token。

`loop` 把控制平面交给 **wd2law 进程本身**。每个 tick 只做规则化的事：

- 应用成员这轮的产出（submit、verdict、note、message）；
- 按阶段推进任务，按依赖顺序用 `--no-ff` 合并，并逐个验证；
- 给每个有活的流水线角色补员（`--roles impl:2,review`），并启动它的 agent；
- 失败的轮次按退避重试，超时的轮次停掉，连续失败后该角色不再补员，直到 `wd2law loop resume`。

收益与代价：

- **收益**：等待时不花 token（就是 sleep），可以无人值守跑几小时（`--for 8h`）；每个 agent 进程只做一个任务阶段，简报是新的，上下文不会膨胀。
- **代价**：没有判断力。需要拍板的事会进主管的 inbox —— 需求怎么拆（`want link`）、成员的提问、被暂停的角色、主管工作区脏导致无法合并。
- **落地**：工作先累积在 `loop/TM<n>`，你不 `loop land` 就不会进你的分支。

需要过程中判断的用 `team`，批量、长跑、无人值守用 `loop`。两者是同一个团队引擎，只是驱动器不同。

## `spawn` 为什么不由 wd2law 启动 agent？

`team add` 用 `launch=self`：wd2law 在后台执行 `conventions.team_launch_<agent>`（或 `team_launch`；claude-code 与 codex 有内置默认）。这条路在两者之外很不稳：

- **没有统一的开 session 方式。** Cursor、DeepSeek Harness 桌面版、OpenCode、Hermes 等各有一套，很多只能在自家 UI 里创建会话，外部进程够不着。
- **登录态与权限。** 交互式 agent 期待 app 自己的账号、审批和工作区上下文；从外部起，要么失败，要么等于绕过权限模型。
- **跨平台。** Windows 没有 `sh`，进程组和信号语义也不同，后台启动与停止都更不可靠。

`spawn` 是 `launch=host`：wd2law 只做它能可靠做的部分——建 worktree 和分支、写好简报——然后把**简报打印出来**，由你自己的 agent 用它的 subagent 工具、会话 API 和权限去开子 agent 或新 session，成员再 `team join`。

结果一样：成员在自己的 worktree 里干一个任务阶段。区别只是谁拉起进程。`team add` 在你的 app 里起不来、或你想自己选模型和权限时，就用 `spawn`。

`wd2law team staff` 默认走 `spawn` 这条路：按就绪任务建好 `host` 成员、打印每个成员的简报、不启动 agent，由主管自己的 agent 用它的原生 subagent 工具（DeepSeek Harness `subagent`；Claude Code 的 Agent 工具；Codex subagents；Gemini CLI subagents；Hermes `delegate_task(tasks=[...])`）、完整的 preset 和工具启动它们，并在同一轮里启动所有等待的简报，让它们并发运行。`team add` 留给需要 wd2law 在后台启动的成员，`loop` 用的就是它 —— loop 没有主管 agent session 去运行原生 subagent，所以有 agent session 时优先用 `team staff`。
