---
title: wd2law
layout: default
---

# wd2law

**w**or**d** **to** **law** — project management for AI coding agents. A small Go CLI plus a few skills and slash commands that give Claude Code, Codex, Gemini CLI, Cursor, OpenCode, pi, Hermes, DeepSeek Harness and T3 Code the same workflow: roadmap → dev-plan → work sessions → handoff → done → report.

[简体中文](zh.html) · [GitHub](https://github.com/lesismal/wd2law) · [Data spec](spec.html) · [数据规格](spec.zh-CN.html)

## Install

```bash
git clone https://github.com/lesismal/wd2law && cd wd2law && sh install.sh
```

The script builds the CLI with Go 1.25+ and runs `wd2law install`, which finds the agents on your machine and installs skills and commands for each. Release builds are published for Linux, macOS and Windows (amd64 and arm64) on the [releases page](https://github.com/lesismal/wd2law/releases).

## Day to day

```bash
wd2law                       # where you are and what is next
wd2law start [task]          # start working; no task = the next ready one
wd2law note "progress"       # record progress
wd2law done "summary"        # verify, finish, save the handoff
wd2law status                # progress overview
wd2law report --format pptx  # a deck you can hand to someone
```

## What it keeps for you

- **Plain files in your repo.** `.wd2law/` holds milestones, tasks, sessions, decisions and an append-only event log as Markdown/YAML/JSONL. Commit it and continue on another machine, or git-ignore it to keep it local.
- **Who, when, where.** Every record and event carries times, the human, the agent and the branch, never a machine name or a personal path.
- **Rules that hold.** `wd2law done` runs the project's build and tests and asks which acceptance criteria are met before it marks a task done. `wd2law doctor` flags records that parse but make no sense.
- **Teams and loops.** `wd2law team` leads a team of agent sessions in their own worktrees; `wd2law loop` runs one without a lead agent. Across repositories, `wd2law workspace` views several repos as one and `workspace loop` drives a loop in each.
- **Reports.** `wd2law report` writes a 16:9 HTML deck, a native `.pptx`, SVGs, Markdown/Mermaid and CSV; `--period weekly|monthly --compare` makes a cron job a one-liner.

## Documentation

- [FAQ](faq.html) — `note` vs `save`, why `loop` needs no lead agent, why `spawn` is started by your own agent.
- [Data spec](spec.html) — the format wd2law writes and reads.
- [README](https://github.com/lesismal/wd2law#readme) — install, every command, teams, loops, workspaces.
- [Skills reference](https://github.com/lesismal/wd2law/tree/main/content/skills) — what the agent skills load (`planning`, `session`, `handoff`, `team`, `data`).
- [Roadmap](https://github.com/lesismal/wd2law/blob/main/ROADMAP.md) · [DEVPLAN](https://github.com/lesismal/wd2law/blob/main/DEVPLAN.md)
