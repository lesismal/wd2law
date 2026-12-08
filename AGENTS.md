<!-- wd2law:begin -->
## wd2law project management
- Project state is in `.wd2law/`; change it only via the `wd2law` CLI and never read it wholesale. Start or resume work with `wd2law`.
- Start a task: `wd2law start [task]`; before pausing or when context is long: `wd2law note "progress"`.
- Finished task: `wd2law done`, then clean up what it lists; hand off: `wd2law save`. Details: the `wd2law` skill.

### Project rules
- Flags and output format are a contract; changing them needs a `wd2law decide` record.
- Errors go to stderr with a non-zero exit code; stdout stays machine-readable.
- `--help` stays accurate; run `go test ./...` before done.
- Conventions: branch `main`; build `go build ./...`; test `go test ./...`
<!-- wd2law:end -->
