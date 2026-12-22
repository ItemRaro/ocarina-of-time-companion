# Third-party notices

## Boomerang Tracker — MIT License

https://github.com/LucieTheFool/boomerang-tracker

oot-companion is built on Boomerang Tracker's research and data:

- the checklist, the save mapping, the location texts, the logic and the area
  colors (`internal/checklist/data/`: `checklist.json`, `save-mapping.json`,
  `descriptions.json`, `logic.json`, `area-colors.json`);
- the item icons (`web/icons/`, Boomerang's own drawings, not game art);
- the save format and the live-memory table layout, which the Go code in
  `internal/gamedata` and `internal/live` ports from its TypeScript.

Its license (also in `licenses/boomerang-tracker.txt` and next to the data as
`internal/checklist/data/BOOMERANG-LICENSE`):

```
MIT License

Copyright (c) 2026 Boomerang Tracker contributors

Permission is hereby granted, free of charge, to any person obtaining a copy
of this software and associated documentation files (the "Software"), to deal
in the Software without restriction, including without limitation the rights
to use, copy, modify, merge, publish, distribute, sublicense, and/or sell
copies of the Software, and to permit persons to whom the Software is
furnished to do so, subject to the following conditions:

The above copyright notice and this permission notice shall be included in all
copies or substantial portions of the Software.

THE SOFTWARE IS PROVIDED "AS IS", WITHOUT WARRANTY OF ANY KIND, EXPRESS OR
IMPLIED, INCLUDING BUT NOT LIMITED TO THE WARRANTIES OF MERCHANTABILITY,
FITNESS FOR A PARTICULAR PURPOSE AND NONINFRINGEMENT. IN NO EVENT SHALL THE
AUTHORS OR COPYRIGHT HOLDERS BE LIABLE FOR ANY CLAIM, DAMAGES OR OTHER
LIABILITY, WHETHER IN AN ACTION OF CONTRACT, TORT OR OTHERWISE, ARISING FROM,
OUT OF OR IN CONNECTION WITH THE SOFTWARE OR THE USE OR OTHER DEALINGS IN THE
SOFTWARE.
```

Boomerang Tracker in turn credits OOT-SW2SE (Traiver, MIT), the Ocarina of Time
Switch 2 Save Editor (dlr-developer, MIT), Clawshot (Kareem Albaba and
contributors, MIT), OoT Randomizer (MIT) and the Zelda Central guides; see its
`THIRD_PARTY_NOTICES.md`.

## Go modules compiled into the binary

| Module | License | Use |
|---|---|---|
| [fyne.io/systray](https://github.com/fyne-io/systray) | Apache-2.0 | the tray icon |
| [github.com/godbus/dbus](https://github.com/godbus/dbus) | BSD-2-Clause | the tray on Linux (D-Bus) |
| [golang.org/x/sys](https://pkg.go.dev/golang.org/x/sys) | BSD-3-Clause | Windows process and memory calls |

Their full license texts are in `licenses/` (shipped in every release package).

## Not affiliated

The Legend of Zelda and Ocarina of Time are trademarks of Nintendo. This project
is not affiliated with or endorsed by Nintendo, nor by the Hookshot project. It
contains no game code or game art.
