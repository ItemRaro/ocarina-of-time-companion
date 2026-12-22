#!/usr/bin/env bash
# build.sh - build oot-companion from this checkout.
#
#   ./build.sh                  for this PC (Linux)        -> dist/oot-companion
#   ./build.sh --arch arm64     another Linux CPU (amd64, arm64)
#                                                          -> dist/oot-companion-linux-arm64
#   ./build.sh --windows        Windows (amd64), cross built from Linux
#                                                          -> dist/oot-companion.exe
#
# Needs Go (go.mod's version; GOTOOLCHAIN=auto downloads it if yours is
# older). No C compiler or system libraries: the binary is static, with the
# page and the data inside.
#   Arch/CachyOS:  sudo pacman -S --needed go
#   Debian/Ubuntu: sudo apt install golang
#   Windows:       https://go.dev/dl/, then from Git Bash ./build.sh --windows,
#                  or in any terminal:
#                  go build -ldflags "-H windowsgui" -o oot-companion.exe ./cmd/oot-companion
# OOTC_VERSION=<x.y.z> stamps a release version (CI tags, build-release.sh);
# otherwise the binary says VERSION-dev+<commit>.
set -euo pipefail
cd "$(dirname "$0")"

arch="" os=linux
while [ $# -gt 0 ]; do
  case "$1" in
    --arch)
      [ $# -ge 2 ] || { echo "--arch needs a value (amd64, arm64)" >&2; exit 2; }
      arch="$2"; shift 2 ;;
    --windows) os=windows; shift ;;
    -h|--help) sed -n '2,21p' "$0"; exit 0 ;;
    *) echo "unknown option: $1 (try --help)" >&2; exit 2 ;;
  esac
done

command -v go >/dev/null || { echo "Go not found. Install it first (see ./build.sh --help)." >&2; exit 1; }

case "$arch" in ""|amd64|arm64) ;; *) echo "unsupported arch: $arch (amd64, arm64)" >&2; exit 2 ;; esac
ldflags="-s -w"
if [ "$os" = windows ]; then
  out=dist/oot-companion.exe
  if [ -n "$arch" ]; then out="dist/oot-companion-windows-$arch.exe"; fi
  ldflags="$ldflags -H windowsgui" # a tray program: no console window
  goarch="${arch:-amd64}"
else
  out=dist/oot-companion
  if [ -n "$arch" ]; then out="dist/oot-companion-linux-$arch"; fi
  goarch="${arch:-$(go env GOARCH)}"
fi

version="${OOTC_VERSION:-$(cat VERSION)-dev+$(git rev-parse --short HEAD 2>/dev/null || echo local)}"
mkdir -p dist
GOOS="$os" GOARCH="$goarch" CGO_ENABLED=0 \
  go build -trimpath -ldflags "$ldflags -X main.version=$version" -o "$out" ./cmd/oot-companion
echo "built $out ($version)"
