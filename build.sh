#!/usr/bin/env bash
# build.sh - build oot-companion from this checkout.
#
#   ./build.sh                 for this PC                 -> dist/oot-companion
#   ./build.sh --arch arm64    another Linux CPU (amd64, arm64)
#                                                          -> dist/oot-companion-linux-arm64
#
# Needs Go (go.mod's version; GOTOOLCHAIN=auto downloads it if yours is
# older). No C compiler or system libraries: the binary is static, with the
# page and the data inside.
#   Arch/CachyOS:  sudo pacman -S --needed go
#   Debian/Ubuntu: sudo apt install golang
# OOTC_VERSION=<x.y.z> stamps a release version (CI tags, build-release.sh);
# otherwise the binary says VERSION-dev+<commit>.
set -euo pipefail
cd "$(dirname "$0")"

arch=""
while [ $# -gt 0 ]; do
  case "$1" in
    --arch)
      [ $# -ge 2 ] || { echo "--arch needs a value (amd64, arm64)" >&2; exit 2; }
      arch="$2"; shift 2 ;;
    -h|--help) sed -n '2,15p' "$0"; exit 0 ;;
    *) echo "unknown option: $1 (try --help)" >&2; exit 2 ;;
  esac
done

command -v go >/dev/null || { echo "Go not found. Install it first (see ./build.sh --help)." >&2; exit 1; }

case "$arch" in
  "") out=dist/oot-companion ;;
  amd64|arm64) out="dist/oot-companion-linux-$arch" ;;
  *) echo "unsupported arch: $arch (amd64, arm64)" >&2; exit 2 ;;
esac

version="${OOTC_VERSION:-$(cat VERSION)-dev+$(git rev-parse --short HEAD 2>/dev/null || echo local)}"
mkdir -p dist
GOOS=linux GOARCH="${arch:-$(go env GOARCH)}" CGO_ENABLED=0 \
  go build -trimpath -ldflags "-s -w -X main.version=$version" -o "$out" ./cmd/oot-companion
echo "built $out ($version)"
