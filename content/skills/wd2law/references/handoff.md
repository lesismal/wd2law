# Checkpoints and handoffs

A reader with zero context must be able to continue from it. Keep it short.

- `-m`: what is now true, concretely — "parser handles nested lists; tests in parse_test.go pass". Not "worked on parser".
- `--next`: ordered, actionable steps — "add error case for empty input; wire into cmd/run.go".
- `--blocker`: what is blocking and who can unblock it.
- Mention decisions taken (or record them with `wd2law decide`) and traps found ("don't bump dep X: breaks Y").
- No logs, no diffs, no restating the task.
