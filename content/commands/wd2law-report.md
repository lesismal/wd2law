---
description: Generate a progress report — tables plus slide-ready charts (HTML deck, SVG, Markdown, CSV)
argument-hint: "[--since D] [--ms M] [--member who] [--format ...]"
---
Follow the wd2law-report skill. In short:
1. `wd2law status` and `wd2law log --since <period start> -n 50` for facts.
2. Write 3-6 summary lines (conclusion, risks, next steps) in the project's language to a temp file.
3. `wd2law report --summary-file <file> $ARGUMENTS` and give the user the printed paths (report.html is a presentable deck; *.svg go into PPT).
