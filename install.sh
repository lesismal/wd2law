#!/bin/sh
# wd2law installer: builds/installs the CLI, then installs skills + commands
# for the AI agents found on this machine.
#   sh install.sh                 # from a clone, or via curl ... | sh
#   WD2LAW_AGENTS=claude,codex sh install.sh
set -eu

REPO="github.com/lesismal/wd2law"
here=$(cd "$(dirname "$0")" 2>/dev/null && pwd || echo "")

if command -v go >/dev/null 2>&1; then
  if [ -n "$here" ] && [ -f "$here/go.mod" ] && grep -q "module $REPO" "$here/go.mod"; then
    echo "building wd2law from $here"
    (cd "$here" && go install ./cmd/wd2law)
  else
    echo "installing wd2law with go install"
    go install "$REPO/cmd/wd2law@latest"
  fi
  bin="$(go env GOBIN)"
  [ -n "$bin" ] || bin="$(go env GOPATH)/bin"
else
  echo "wd2law needs Go 1.25+ to build (https://go.dev/dl/); prebuilt binaries will be published with releases." >&2
  exit 1
fi

if ! command -v wd2law >/dev/null 2>&1; then
  echo "note: add $bin to your PATH so agents can run wd2law"
  PATH="$bin:$PATH"
fi

if [ -n "${WD2LAW_AGENTS:-}" ]; then
  wd2law install --agent "$WD2LAW_AGENTS"
else
  wd2law install
fi
echo "done. In a repo, run /wd2law-init in your agent (or: wd2law init)."
