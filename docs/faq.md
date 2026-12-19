---
title: FAQ
layout: default
---

# Frequently asked questions

[简体中文](faq.zh-CN.html) · [Home](index.html) · [Data spec](spec.html)

## `note` or `save` — which one?

They write to different places and for different readers.

| | `wd2law note "progress"` (short for `session checkpoint`) | `wd2law save` |
|---|---|---|
| Writes to | the **current session**: `last`, optional `--next` / `--blocker`, a log line | **`handoff.md`**, the handoff file |
| Contains | where this session got to, what is next, what blocks it; also refreshes task claims | the open sessions, their tasks and next steps, recent events, commits that belong to no task |
| Git | nothing is committed (it lives in `.wd2law/`) | commits `.wd2law/`; when it is git-ignored it says so instead; `--all` also commits the rest of the repo, `--push` pushes |
| Reader | you, in this session | the next one: another agent, another person, another machine |
| When | context is growing, before a pause, at a milestone | handing over, end of day, before pushing |

In one line: `note` is a bookmark for yourself, `save` is everything the next person needs to take over. `wd2law done` saves for you when a task finishes, so `save` is rarely typed by hand.

## Why does `wd2law loop` need no lead agent?

In a `team`, the lead is an agent session: it reads members' messages, decides who gets what and merges. That needs a model running, and it costs tokens.

`loop` hands the control plane to the **wd2law process itself**. Each tick does only rule-based work:

- apply what members did (submit, verdict, note, message);
- move tasks through their stages and merge in dependency order with `--no-ff`, verifying each merge;
- add a member for every pipeline role that has work (`--roles impl:2,review`), and start its agent;
- retry failed turns with backoff, stop a turn that runs too long, stop staffing a role after repeated failures until `wd2law loop resume`.

What that buys and costs:

- **Buys**: waiting costs no tokens (it sleeps); it can run for hours (`--for 8h`) unattended; each agent process does one task stage with a fresh brief, so its context never grows.
- **Costs**: it has no judgement. Anything that needs a decision lands in the lead's inbox — a requirement to split (`want link`), a member's question, a halted role, a dirty lead checkout that blocks merging.
- **Landing**: work accumulates on `loop/TM<n>`; nothing reaches your branch until you run `loop land`.

Use `team` when the work needs judgement along the way; use `loop` for batches, long runs and unattended work. They are the same team engine with a different driver.

## Why does `wd2law spawn` not start the agent itself?

`team add` launches the member with `launch=self`: wd2law runs `conventions.team_launch_<agent>` (or `team_launch`; built in for claude-code and codex) in the background. That path is fragile outside those two:

- **No common way to open a session.** Cursor, the DeepSeek Harness desktop app, OpenCode, Hermes and the rest each have their own; many only create sessions from their own UI, where an external process cannot reach.
- **Sign-in and permissions.** An interactive agent expects the app's account, approvals and workspace context. Starting one from outside either fails or sidesteps the permission model.
- **Cross-platform.** Windows has no `sh`, and process groups and signals differ, so background start and stop are less reliable there.

`spawn` is `launch=host`: wd2law does what it can do reliably — create the worktree and branch, write the brief — then **prints the brief** for your own agent to start a sub-agent or a new session (with its own subagent tool, session API and permissions), and the member runs `team join`.

The result is the same: the member works one task stage in its own worktree. Only who starts the process differs. Use `spawn` when `team add` cannot start in your app, or when you want to choose the model and permissions yourself.

`wd2law team staff` takes the `spawn` route by default: it builds the members the ready tasks need as `host` members and prints one brief each, starting no agent, so the lead's own agent starts them with its native subagent tool (DeepSeek Harness `subagent`; Claude Code's Agent tool; Codex subagents; Gemini CLI subagents; Hermes `delegate_task(tasks=[...])`), with the full preset and tools, starting all the waiting briefs in the same turn so they run concurrently. `team add` stays for a member wd2law should start in the background, and `loop` uses it — a loop has no lead agent session to run native subagents, so in an agent session prefer `team staff`.
