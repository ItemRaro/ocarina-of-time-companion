#!/usr/bin/env bash
# build-release.sh - the release tarballs, the same ones CI publishes.
#
#   ./build-release.sh               amd64 and arm64
#   ./build-release.sh amd64         only some CPUs
#
# For each CPU: dist/release/oot-companion-<version>-linux-<arch>.tar.gz
# (the binary, README.md, the Boomerang Tracker license), then
# dist/release/SHA256SUMS. The version is VERSION's, or OOTC_VERSION
# (CI sets it from the tag). Build needs: see ./build.sh --help.
set -euo pipefail
cd "$(dirname "$0")"

case "${1:-}" in -h|--help) sed -n '2,10p' "$0"; exit 0 ;; esac
archs=("$@")
[ ${#archs[@]} -gt 0 ] || archs=(amd64 arm64)

version="${OOTC_VERSION:-$(cat VERSION)}"
out=dist/release
mkdir -p "$out"
for arch in "${archs[@]}"; do
  OOTC_VERSION="$version" ./build.sh --arch "$arch"
  name="oot-companion-$version"
  stage="$(mktemp -d)"
  mkdir "$stage/$name"
  cp "dist/oot-companion-linux-$arch" "$stage/$name/oot-companion"
  cp README.md internal/checklist/data/BOOMERANG-LICENSE "$stage/$name/"
  tar -C "$stage" --owner=0 --group=0 -czf "$out/$name-linux-$arch.tar.gz" "$name"
  rm -rf "$stage"
  echo "packed $out/$name-linux-$arch.tar.gz"
done
(cd "$out" && sha256sum oot-companion-*.tar.gz > SHA256SUMS && cat SHA256SUMS)
