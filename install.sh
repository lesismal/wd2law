#!/bin/sh
# wd2law installer: builds/installs the CLI, then installs skills + commands
# for the AI agents found on this machine.
#   sh install.sh                 # from a clone, or via curl ... | sh
#   WD2LAW_AGENTS=claude,codex sh install.sh
#   WD2LAW_VERSION=v1.1.1 sh install.sh   # a given release (default: the newest vX.Y.Z tag)
set -eu

REPO="github.com/lesismal/wd2law"
here=$(cd "$(dirname "$0")" 2>/dev/null && pwd || echo "")

if command -v go >/dev/null 2>&1; then
  if [ -n "$here" ] && [ -f "$here/go.mod" ] && grep -q "module $REPO" "$here/go.mod"; then
    echo "building wd2law from $here"
    (cd "$here" && go install ./cmd/wd2law)
  else
    version="${WD2LAW_VERSION:-}"
    if [ -z "$version" ] && command -v git >/dev/null 2>&1; then
      # The module proxy's version list can lag a new tag for hours, and
      # `go install @latest` picks from that list, so ask git for the newest release.
      version=$(git ls-remote --tags --refs "https://$REPO" 'v*' 2>/dev/null |
        sed 's|.*refs/tags/||' | grep -E '^v[0-9]+\.[0-9]+\.[0-9]+$' |
        sort -t. -k1,1.2n -k2,2n -k3,3n | tail -n 1) || version=""
    fi
    [ -n "$version" ] || version=latest
    echo "installing wd2law $version with go install"
    go install "$REPO/cmd/wd2law@$version"
  fi
  bin="$(go env GOBIN)"
  [ -n "$bin" ] || bin="$(go env GOPATH)/bin"
else
  echo "wd2law needs Go 1.25+ to build (https://go.dev/dl/); prebuilt binaries will be published with releases." >&2
  exit 1
fi

found=$(command -v wd2law 2>/dev/null || true)
if [ -z "$found" ]; then
  echo "note: add $bin to your PATH so agents can run wd2law"
elif [ "$found" != "$bin/wd2law" ]; then
  echo "note: $found comes before $bin/wd2law on your PATH; agents will run that one, not the one just installed"
fi
# Install skills with the binary just built, not whichever wd2law is first on PATH.
PATH="$bin:$PATH"

if [ -n "${WD2LAW_AGENTS:-}" ]; then
  wd2law install --agent "$WD2LAW_AGENTS"
else
  wd2law install
fi
echo "done. In a repo, run /wd2law-init in your agent (or: wd2law init). Later, upgrade with: wd2law update"
