<p align="center"><img src="assets/logo.png" width="160" alt="OoT Companion"></p>

<h1 align="center">OoT Companion</h1>

<p align="center">A second-screen 100% tracker for <b>The Legend of Zelda: Ocarina of Time</b> (the Switch 2 remake) played on PC through <b>Hookshot</b>.<br>
It shows what you already have and what is left, read from your saves and, live, from the running game.</p>

<p align="center"><a href="README.pt-BR.md">🇧🇷 Leia em português</a></p>

---

- **Every 100% category**: heart pieces and containers, Gold Skulltulas, magic beans, Great Fairies, dungeons, grottos and fairy fountains, songs, items, masks, bottles, trading sequences and more.
- **Child / Adult**: each category splits its cards by age, with counts for each.
- **Card window**: how to find it, a tip, what you need, the way there on the map, the warp song, and videos or pictures you attach (YouTube links play inside).
- **Live**: pick something up in the game and the page marks it within a second, without saving.
- **Any screen**: a browser page; phone and tablet work too on your local network.
- **Portuguese (Brazil) and English.**
- **Tray icon** with start game / settings / stop.
- One small program, nothing to install: the page, icons and data are inside it. It **never writes** to the game or its saves.

## Download

Get the package for your system from the **Releases** page:

| System | Package |
|---|---|
| Linux (x86-64) | `oot-companion-<version>-linux-amd64.tar.gz` |
| Linux (ARM64) | `oot-companion-<version>-linux-arm64.tar.gz` |
| Windows (x86-64) | `oot-companion-<version>-windows-amd64.zip` |

`SHA256SUMS` next to them lets you check the download (`sha256sum -c SHA256SUMS`).

## Run it

**Linux**

```bash
tar xzf oot-companion-*-linux-amd64.tar.gz
cd oot-companion-*/
./oot-companion
```

**Windows**: unzip, then double-click `oot-companion.exe`. Windows may warn that the program is from an unknown publisher (it isn't signed): *More info → Run anyway*.

On the first run your browser opens on the **settings**:

- **Hookshot game folder** (or the game program itself),
- **IP**: `127.0.0.1` for this computer only, `0.0.0.0` to open the page from your phone or tablet too,
- **Port** (8787 by default),
- **Read the game every** (1 second by default).

Then press the big **Start the game** button at the top of the page. The page is at `http://127.0.0.1:8787` (or the port you chose); the tray icon opens it too.

> **Start the game from the companion** (the button, or the tray menu) to follow it live. On Linux a program may only read the memory of programs it started itself, so this needs nothing changed in your system. Without it, the page still follows your saves and updates every time the game saves.

### Options

Everything can be set on the page; these are for the command line:

| Option | |
|---|---|
| `-game <folder or program>` | Hookshot's game folder or program (saved) |
| `-launch` | start the game right away |
| `-prefix "<prefix>"` | wrappers/variables in front of the game, like a Steam launch option: `game-performance`, `gamemoderun mangohud`, `DXVK_HUD=1 game-performance`; `%command%` marks where the game goes. Saved; `-prefix -` clears it |
| `-every <interval>` | how often to read the game: `1s` (default), `30s`, `5m`… (saved) |
| `-saves <folder>` | the save folder (default: found by itself) |
| `-listen <ip:port>` / `-lan` | where to serve the page / the same on `0.0.0.0` |
| `-remote-control` | let other devices start the game and change settings |
| `-no-tray` | no tray icon |

Settings and your hand ticks live in `~/.config/oot-companion/` (Windows: `%AppData%\oot-companion\`).

## How it reads your progress

1. **Saves**, always: it follows the newest `progress.sav` (Linux: `~/.local/share/hookshot/save/<id>/slot_*`; Windows: `user\save\<id>\slot_*` in the game folder) and updates the page when the game saves.
2. **The game's memory**, when the companion started the game: it reads the progress tables directly, **read-only** (Linux `/proc/<pid>/mem`, Windows `ReadProcessMemory`), every second by default. The game is never paused or attached to. The memory is only trusted when it agrees with your newest save (same playthrough); at the title screen or in another file the page shows the save.

## Build it yourself

You need [Go](https://go.dev/dl/) (the version in `go.mod` or newer). No C compiler, no other libraries.

```bash
git clone <this repository's URL> oot-companion
cd oot-companion
./run.sh                 # build (when the code changed) and run; options go to the companion
./build.sh               # just build: dist/oot-companion
./build.sh --windows     # the Windows program, cross-built: dist/oot-companion.exe
./build-release.sh       # all release packages: dist/release/ + SHA256SUMS
```

On Windows without Bash:

```powershell
go build -ldflags "-H windowsgui" -o oot-companion.exe ./cmd/oot-companion
```

Tests: `go vet ./... && go test ./...` (an end-to-end test starts a fake game and follows its memory; Linux).

### Layout

```
cmd/oot-companion/     main: options, wiring, web server, tray
internal/
  gamedata/            progress.sav reader and the save-mapping rules
  live/                finds and reads the progress tables in the game's memory
  checklist/           the 100% checklist, the catalog (ages, areas, routes), embedded data/
  engine/              follows the saves and the game, publishes the state
  launcher/            finds and starts the game (launch prefix)
  config/ store/       config.json; hand ticks and attached media
  server/              the page's JSON + SSE API
  tray/                tray icon
  testutil/            fake save and fake game for the tests
web/                   the page (HTML, JS, CSS, no framework), translations, icons
```

Releases: bump `VERSION`, merge to `main`, tag `vX.Y.Z`; CI checks the tag against `VERSION`, builds the packages with `build-release.sh` and publishes them.

## Limits

- **Windows** support is new and hasn't been tried on a real Windows PC yet. The memory layout comes from Boomerang Tracker, which was verified on Windows; Linux was verified with the real game.
- Grottos and fairy fountains are the N64 lists, ticked by hand: the game's flags for them aren't mapped yet. Some other rows (heart containers among them) have no fixed rule and can be ticked by hand too.
- The Portuguese names follow the usual Brazilian translation and weren't checked against the remake's text; fix any of them in `~/.config/oot-companion/pt-BR.json` (same keys as `web/i18n/pt-BR.json`).
- The route in a card is the shortest way on the region map, ignoring each passage's requirements: a direction, not a promise.

## Credits and license

oot-companion is MIT licensed (`LICENSE`).

It stands on **[Boomerang Tracker](https://github.com/LucieTheFool/boomerang-tracker)** (MIT): the checklist, the save mapping, the location texts, the logic, the item icons and the save and live-memory formats come from it, and the save parser, rules and memory reader are Go ports of its code. Thank you!

Other notices, the Go modules used and their licenses: `THIRD_PARTY_NOTICES.md` and `licenses/`.

The Legend of Zelda and Ocarina of Time are trademarks of Nintendo. This project is not affiliated with Nintendo or with Hookshot, and contains no game code or game art.
