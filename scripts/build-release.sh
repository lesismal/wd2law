#!/bin/sh
# Cross-compile wd2law release archives and SHA256SUMS.
#   sh scripts/build-release.sh 1.2.0 [dist]
# Targets can be narrowed with TARGETS="linux/amd64 darwin/arm64".
set -eu

version=${1:?usage: build-release.sh VERSION [OUTDIR]}
version=${version#v}
out=${2:-dist}
targets=${TARGETS:-"linux/amd64 linux/arm64 darwin/amd64 darwin/arm64 windows/amd64 windows/arm64"}
root=$(cd "$(dirname "$0")/.." && pwd)

rm -rf "$out"
mkdir -p "$out"
out=$(cd "$out" && pwd)

for t in $targets; do
  os=${t%/*}
  arch=${t#*/}
  name="wd2law_${version}_${os}_${arch}"
  stage="$out/$name"
  exe=wd2law
  [ "$os" = windows ] && exe=wd2law.exe
  mkdir -p "$stage"
  echo "building $name"
  (cd "$root" && CGO_ENABLED=0 GOOS=$os GOARCH=$arch go build -trimpath \
    -ldflags "-s -w -X github.com/lesismal/wd2law/internal/cli.Version=$version" \
    -o "$stage/$exe" ./cmd/wd2law)
  cp "$root/README.md" "$root/README.zh-CN.md" "$stage/"
  if [ "$os" = windows ]; then
    (cd "$out" && zip -qr "$name.zip" "$name")
  else
    tar -C "$out" -czf "$out/$name.tar.gz" "$name"
  fi
  rm -rf "$stage"
done

cd "$out"
if command -v sha256sum >/dev/null 2>&1; then
  sha256sum wd2law_* > SHA256SUMS
else
  shasum -a 256 wd2law_* > SHA256SUMS
fi
cat SHA256SUMS
