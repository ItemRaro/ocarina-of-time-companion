#!/usr/bin/env bash
# run.sh - build (when the code changed) and run oot-companion from this
# checkout. Every option goes to the companion:
#
#   ./run.sh                          the page on http://127.0.0.1:8787
#   ./run.sh -game ~/Games/Hookshot   point it at the game (saved for next time)
#   ./run.sh -launch                  and start the game right away
#   ./run.sh -lan                     the page on the local network too
#   ./run.sh -help                    every option
#
# After `git pull` it rebuilds by itself. Build needs: see ./build.sh --help.
set -euo pipefail
cd "$(dirname "$0")"

bin=dist/oot-companion
stamp=dist/.built-from
head="$(git rev-parse HEAD 2>/dev/null || echo local)$(git status --porcelain 2>/dev/null | sha256sum | cut -c1-12)"
if [ ! -x "$bin" ] || [ "$(cat "$stamp" 2>/dev/null)" != "$head" ]; then
  ./build.sh
  echo "$head" > "$stamp"
fi
exec "$bin" "$@"
