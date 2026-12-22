#!/usr/bin/env bash
# oot-diag.sh - what the companion sees, to paste back. Run it with the
# companion open (and the game started from it, file loaded).
port="${1:-8787}"
echo "== version"; command -v oot-companion >/dev/null && oot-companion -version
for b in ./dist/oot-companion ./oot-companion; do [ -x "$b" ] && "$b" -version; done
echo "== config"; cat ~/.config/oot-companion/config.json 2>&1
echo "== saves"; ls -la --time-style=+%F_%T ~/.local/share/hookshot/save/*/slot_*/progress.sav 2>&1 | tail -5
echo "== processes"; pgrep -a oot-companion; ps -eo pid,ppid,rss,comm,args --sort=-rss | grep -iE "hookshot|AppRun|game-perf|powerprofile|systemd-inhibit" | grep -v grep | head
for p in $(pgrep -f -i "hookshot" | head -3); do echo "pid $p exe=$(readlink /proc/$p/exe 2>&1) ppid=$(ps -o ppid= -p $p)"; done
echo "== state"
curl -s "127.0.0.1:$port/api/state" | python3 -c '
import json, sys, collections
s = json.load(sys.stdin)
print("source:", s["source"], "| slot:", s.get("slot"), s.get("savedAt"), "| stage:", s.get("stage"))
print("live:", s["live"])
print("summary:", s["summary"])
for c in s["categories"]:
    if c["id"] in ("heart_pieces", "gold_skulltulas", "songs", "items", "dungeons"):
        print(" ", c["id"], str(c["done"]) + "/" + str(c["total"]), dict(collections.Counter(i["state"] for i in c["items"])))
print("changes:", len(s["changes"]))'
echo "== game.log (last lines)"; tail -5 ~/.config/oot-companion/game.log 2>&1
