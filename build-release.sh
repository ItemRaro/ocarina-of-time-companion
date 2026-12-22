#!/usr/bin/env bash
# build-release.sh - the release packages, the same ones CI publishes.
#
#   ./build-release.sh                     every target below
#   ./build-release.sh linux-amd64         only some of them
#
# Targets:
#   linux-amd64, linux-arm64   dist/release/oot-companion-<version>-linux-<arch>.tar.gz
#   windows-amd64              dist/release/oot-companion-<version>-windows-amd64.zip
# Each holds the program, the READMEs, LICENSE, THIRD_PARTY_NOTICES.md and licenses/;
# then dist/release/SHA256SUMS. The version is VERSION's, or OOTC_VERSION
# (CI sets it from the tag). Build needs: see ./build.sh --help (the zip is
# made with zip, or python3 when zip isn't there).
set -euo pipefail
cd "$(dirname "$0")"

case "${1:-}" in -h|--help) sed -n '2,13p' "$0"; exit 0 ;; esac
targets=("$@")
[ ${#targets[@]} -gt 0 ] || targets=(linux-amd64 linux-arm64 windows-amd64)

version="${OOTC_VERSION:-$(cat VERSION)}"
name="oot-companion-$version"
out=dist/release
mkdir -p "$out"
here="$PWD"

zipdir() { # zipdir <parent dir> <zip file> <folder in it>
  if command -v zip >/dev/null; then
    (cd "$1" && zip -qr "$here/$2" "$3")
  else
    (cd "$1" && python3 -m zipfile -c "$here/$2" "$3")
  fi
}

for target in "${targets[@]}"; do
  stage="$(mktemp -d)"
  mkdir "$stage/$name"
  cp -r README.md README.pt-BR.md LICENSE THIRD_PARTY_NOTICES.md licenses "$stage/$name/"
  case "$target" in
    linux-amd64|linux-arm64)
      arch="${target#linux-}"
      OOTC_VERSION="$version" ./build.sh --arch "$arch"
      cp "dist/oot-companion-linux-$arch" "$stage/$name/oot-companion"
      tar -C "$stage" --owner=0 --group=0 -czf "$out/$name-$target.tar.gz" "$name"
      echo "packed $out/$name-$target.tar.gz" ;;
    windows-amd64)
      OOTC_VERSION="$version" ./build.sh --windows --arch amd64
      cp dist/oot-companion-windows-amd64.exe "$stage/$name/oot-companion.exe"
      rm -f "$out/$name-$target.zip"
      zipdir "$stage" "$out/$name-$target.zip" "$name"
      echo "packed $out/$name-$target.zip" ;;
    *)
      rm -rf "$stage"
      echo "unknown target: $target (linux-amd64, linux-arm64, windows-amd64)" >&2; exit 2 ;;
  esac
  rm -rf "$stage"
done
(cd "$out" && find . -maxdepth 1 -name 'oot-companion-*' \( -name '*.tar.gz' -o -name '*.zip' \) -printf '%f\n' | sort | xargs sha256sum > SHA256SUMS && cat SHA256SUMS)
