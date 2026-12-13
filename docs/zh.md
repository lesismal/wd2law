---
title: wd2law（简体中文）
layout: default
---

# wd2law

**w**or**d** **to** **law** —— 面向 AI 编程 agent 的项目管理工具。一个小巧的 Go CLI，加上几个 skill 和斜杠命令，让 Claude Code、Codex、Gemini CLI、Cursor、OpenCode、pi、Hermes、DeepSeek Harness 和 T3 Code 使用同一套工作流：roadmap → dev-plan → 工作 session → 交接 → 完成 → 报告。

[English](index.html) · [GitHub](https://github.com/lesismal/wd2law) · [数据规格](spec.zh-CN.html) · [Data spec](spec.html)

## 安装

```bash
git clone https://github.com/lesismal/wd2law && cd wd2law && sh install.sh
```

脚本用 Go 1.25+ 构建 CLI 并运行 `wd2law install`，它会找出本机上的 agent 并为每个安装 skill 与命令。正式版本在 [releases 页面](https://github.com/lesismal/wd2law/releases) 提供 Linux、macOS、Windows（amd64 与 arm64）的二进制。

## 日常

```bash
wd2law                       # 现在在做什么、下一步
wd2law start [任务]           # 开始工作；不指定任务则取下一个就绪任务
wd2law note "进展"            # 记录进展
wd2law done "总结"            # 验证、完成、写交接
wd2law status                # 进度概览
wd2law report --format pptx  # 可以直接交给别人的幻灯片
```

## 它替你保留

- **仓库里的纯文件。** `.wd2law/` 以 Markdown/YAML/JSONL 保存里程碑、任务、session、决策和只追加的事件日志。提交它就能在另一台机器继续，也可以 git-ignore 只留在本地。
- **谁、何时、在哪。** 每条记录和事件都带有时间、人、agent 和分支，从不记录机器名或个人路径。
- **真正生效的规则。** `wd2law done` 先跑项目的构建和测试、确认验收标准，才把任务标记完成；`wd2law doctor` 指出格式正确但内容不合理的记录。
- **团队与 loop。** `wd2law team` 在各自的 worktree 中带领一组 agent session；`wd2law loop` 不需要主管 agent 也能持续运行。多仓库用 `wd2law workspace` 统一查看，`workspace loop` 为每个仓库驱动一个 loop。
- **报告。** `wd2law report` 生成 16:9 的 HTML 幻灯片、原生 `.pptx`、SVG、Markdown/Mermaid 和 CSV；`--period weekly|monthly --compare` 让 cron 一行就能出周报。

## 文档

- [常见问题](faq.zh-CN.html) —— `note` 与 `save` 的区别、`loop` 为什么不需要主管、`spawn` 为什么由你的 agent 启动
- [数据规格](spec.zh-CN.html) · [Data spec](spec.html)
- [README（中文）](https://github.com/lesismal/wd2law/blob/main/README.zh-CN.md)
- [Skills 参考](https://github.com/lesismal/wd2law/tree/main/content/skills)（planning、session、handoff、team、data）
- [Roadmap](https://github.com/lesismal/wd2law/blob/main/ROADMAP.zh-CN.md) · [DEVPLAN](https://github.com/lesismal/wd2law/blob/main/DEVPLAN.zh-CN.md)
