---
name: wd2law-report
description: Build a project progress report with wd2law — progress tables and presentation-ready charts (milestone flow, Gantt, burndown, contributors, risks) as an HTML slide deck, SVG, Markdown/Mermaid and CSV. Use when the user asks for a progress report, status slides, PPT material, weekly/monthly report or project charts.
---
# Progress reports

All numbers and charts come from `wd2law report`; you only write the narrative.

1. Scope from the request: period (`--since/--until YYYY-MM-DD`), milestone (`--ms M1`), person (`--member who`), all projects (`--all`).
2. Facts: `wd2law status`, `wd2law tokens --since <start>` and `wd2law log --since <start> -n 50`. Do not read `.wd2law/` or the JSON output.
3. Write 3-6 lines to a temp file, each a full sentence in Chinese followed by the same sentence in English (reports are always bilingual, whatever `--lang` the project uses): overall conclusion first, then slips with causes, risks with owners, next steps with dates. Use only facts from step 2.
4. `wd2law report --summary-file <file> [filters] [--format html,svg,md,csv,json,pptx] [--open]`; default output is `.wd2law/reports/<date>/` (not committed; `--commit` to keep). For a weekly or monthly report use `--period weekly|monthly` (the last complete week or month) and add `--compare` for the period before it; that makes a cron job a one-liner: `0 8 * * 1 cd <repo> && wd2law report --period weekly --compare --commit`.
5. Give the user the paths and how to use them:
   - `report.html`: self-contained 16:9 deck — ←/→ to page, F fullscreen, T light/dark, P print to PDF.
   - `*.svg`: one chart each (flow, gantt, burndown, status, people) — drag into PowerPoint/Keynote.
   - `report.pptx`: the same deck as a native 16:9 PowerPoint with editable shapes and text (not pictures); `--format pptx` alone is enough to hand someone a deck.
   - `report.md`: tables + Mermaid for README/PR/wiki; `tasks.csv`, `tokens.csv`, `teams.csv` (one row per team member): open in Excel.
   - The deck has a token-usage slide (by person, agent, module, per day) and a token column per task when usage was recorded, and a page per team (`wd2law team`): pipeline, tasks per stage, merges, tasks sent back, and each member's sessions, time, hand-offs, approvals and tokens.

In `.wd2law/project.yaml`: `brand: {primary: "#hex", logo: "url"}` for colors; `modules: {api: ["server/**"]}` to name code modules; `pricing: {model-prefix: {in: 3, out: 15, cache_read: 0.3}}` (USD per 1M tokens) for cost estimates. Only add pricing the user provides.
