// OoT Companion page. The catalog (names, ages, areas, texts) loads once; the
// progress comes over one EventSource. Plain JS, no framework.
"use strict";

// ---------- texts ----------
const EN = {
  overview: "Overview", important: "Main", more: "More", settings: "Settings",
  searchPlaceholder: "Search everything (name, area, how to find it)…", readNow: "Read now",
  live: "Live", srcSave: "From the save", none: "No save", offline: "Offline",
  liveRead: "read {at}", liveNext: "next in {in}", liveEveryShort: "every {every}", liveRealtime: "real time",
  all: "All", child: "Child", adult: "Adult", both: "Both ages", anyAge: "Any age",
  missingOnly: "Missing only", byArea: "By area", allDone: "All done here!", nothing: "Nothing matches.",
  hearts: "Hearts", tokens: "Gold Skulltulas", percent: "100%",
  doneOf: "{done} of {total}", ageSplit: "Child {c} · Adult {a}",
  stDone: "Done", stMissing: "Missing", stUnknown: "Unknown", stHand: "Ticked by hand",
  readFromGame: "Read from the game", byHand: "Not read from the game: tick it by hand",
  guess: "uncertain rule", unsure: "spot not confirmed", night: "At night",
  howToFind: "How to find it", tip: "Tip", needs: "You'll need", route: "How to get there",
  routeFrom: "From {start} ({age}), on the game's map:", warp: "Shortcut: play {song} to warp nearby.",
  orOption: "or", media: "Videos and pictures", mediaNone: "No video or picture saved for this one yet. Find one below and paste its link here: it is kept for every device.",
  mediaAdd: "Add", mediaPlaceholder: "Paste a YouTube, picture or video link", mediaRemove: "Remove",
  searchVideo: "Videos on YouTube", searchVideoPt: "Videos in Portuguese", searchWeb: "Guides on the web",
  tickDone: "Mark as done", untick: "Unmark", prev: "Previous", next: "Next",
  recentFound: "Just found", recentNone: "Nothing new yet in this session.", flags: "Flags the game just changed",
  flagsHint: "helps find the flag of a row ticked by hand: enter the place and see what flips",
  found: "Found!", gamePath: "Hookshot game folder or binary", saveDir: "Save folder (holds slot_00, slot_01…; empty = find it)",
  liveEvery: "Read the game's memory every", liveEveryHint: "1s (real time, default), 30s, 5m… Read-only: the game is never paused. The saves are always followed the moment the game writes them.",
  gamePrefix: "Launch prefix (wrappers and variables)", gamePrefixHint: "Like a Steam launch option: game-performance, gamemoderun mangohud, DXVK_HUD=1 game-performance… %command% stands for the game if it isn't last.",
  save: "Save", launch: "Start the game", moreCards: "Cards in the sidebar",
  launchSub: "follows it live", gameOpen: "Game running", gameOpenSub: "read live", setGame: "Set the game up",
  setGameSub: "pick Hookshot's folder", launchOnly: "Only on the computer running the companion",
  welcomeTitle: "Welcome!", welcomeText: "Set the companion up once: where the game is, where the page is served, and how often to read the game. You can change it later in ⚙ or from the tray icon.",
  listenHost: "IP", listenPort: "Port", hostLocal: "127.0.0.1 (this computer only)", hostLan: "0.0.0.0 (local network too: phone, tablet)",
  advanced: "More options", moved: "The page moved to {url}…",
  starts: "Starts: {p}", notSet: "Not set: the page follows the saves only.", foundSaves: "Found: {p}", noSaves: "No save folder found yet.",
  controlOnly: "Settings and starting the game work only on the computer running the companion.",
  areaOther: "Elsewhere", slotSaved: "{slot}, saved {at}", ageStart: { child: "child", adult: "adult" },
  code: {
    off: "Press \"Start the game\" to follow it live; until then the page follows your saves.",
    exited: "The game closed: back to the saves.", "no-access": "Can't read the game's memory: {d}",
    "no-save": "No save yet: save once in the game (the save tells the companion where to look).",
    "no-tables": "Progress tables not found yet. Load your file in the game.",
    searching: "Looking for the progress tables in the game's memory ({d})…", moved: "The tables moved; looking again…",
    "other-file": "The game isn't in the file of the newest save (title screen or another file): showing the save.",
  },
  needWords: { child: "Child", adult: "Adult", tokens: "{n} Gold Skulltulas" },
};

let T = EN;           // current UI texts
let L = {};           // current game-text translations (categories, areas, labels, items)
const $ = id => document.getElementById(id);

function fmt(s, args = {}) { return String(s).replace(/\{(\w+)\}/g, (_, k) => args[k] ?? ""); }
function t(key, args) {
  const v = key.split(".").reduce((o, k) => o && o[k], T);
  return fmt(v ?? key.split(".").reduce((o, k) => o && o[k], EN) ?? key, args);
}

const prefs = Object.assign({
  lang: "pt-BR",
  view: "overview", age: "all", missing: false, byArea: true, hidden: [],
}, JSON.parse(localStorage.getItem("ootc2") || "{}"));
const savePrefs = () => localStorage.setItem("ootc2", JSON.stringify(prefs));

// ---------- data ----------
let catalog = null;        // {categories, areaColors}
let state = null;          // the latest snapshot
let status = new Map();    // item id -> {state, manual, done}
let catState = new Map();  // category id -> {done, total, value}
let media = {};            // item id -> [links]
let itemIndex = new Map(); // item id -> {item, cat}
let clockSkew = 0;         // server now - local now
let modalList = [], modalAt = -1;
const found = [];          // done in this session: {id, at}
let previousDone = null;

function catLabel(cat) { return (L.categories?.[cat.id]?.label) || cat.label; }
function catNote(cat) { return (L.categories?.[cat.id]?.note) ?? cat.note; }
function itemTitle(it) { return (L.items?.[it.id]?.title) || it.title; }
function itemWhere(it) { return (L.items?.[it.id]?.where) || it.where || ""; }
function itemNote(it) { return (L.items?.[it.id]?.note) || it.note || ""; }
function areaName(a) { return (L.areas?.[a]) || a; }
function labelName(id) { return (L.labels?.[id]) || catalog?.labels?.[id] || id.replace(/([a-z])([A-Z])/g, "$1 $2"); }
function areaColor(a) {
  const c = catalog?.areaColors;
  return (c && (c.areas[a] || c.fallback)) || "#888";
}

function el(tag, props = {}, ...children) {
  const e = document.createElement(tag);
  for (const [k, v] of Object.entries(props)) {
    if (v == null || v === false) continue;
    if (k === "class") e.className = v;
    else if (k === "style") e.style.cssText = v;
    else if (k.startsWith("on")) e.addEventListener(k.slice(2), v);
    else e.setAttribute(k, v === true ? "" : v);
  }
  for (const c of children.flat(Infinity)) if (c != null && c !== false) e.append(c);
  return e;
}
const icon = (name, cls = "ico") => el("img", { class: cls, src: `icons/${name}.svg`, alt: "" });
const AGE_ICON = { child: "kokiri_sword", adult: "master_sword", both: "ocarina_of_time" };

// ---------- language ----------
async function setLang(lang) {
  prefs.lang = lang; savePrefs();
  if (lang === "en") { T = EN; L = {}; }
  else {
    try {
      const d = await (await fetch(`i18n/${lang}.json`)).json();
      T = deepMerge(structuredClone(EN), d.ui || {});
      L = d;
    } catch { T = EN; L = {}; }
  }
  document.documentElement.lang = lang;
  for (const b of document.querySelectorAll("[data-lang]")) b.classList.toggle("on", b.dataset.lang === lang);
  for (const e of document.querySelectorAll("[data-i18n]")) e.textContent = t(e.dataset.i18n);
  for (const e of document.querySelectorAll("[data-i18n-placeholder]")) e.placeholder = t(e.dataset.i18nPlaceholder);
  for (const e of document.querySelectorAll("[data-i18n-title]")) e.title = t(e.dataset.i18nTitle);
  renderAll();
  if ($("itemModal").open) renderModal();
}
function deepMerge(a, b) {
  for (const [k, v] of Object.entries(b)) a[k] = v && typeof v === "object" && !Array.isArray(v) && a[k] ? deepMerge(a[k], v) : v;
  return a;
}

// ---------- status ----------
function applyState(s) {
  state = s;
  clockSkew = s.now ? s.now - Date.now() : 0;
  status = new Map(); catState = new Map();
  const nowDone = new Set();
  for (const c of s.categories) {
    catState.set(c.id, c);
    for (const it of c.items) { status.set(it.id, it); if (it.done) nowDone.add(it.id); }
  }
  if (previousDone) {
    for (const id of nowDone) if (!previousDone.has(id) && itemIndex.has(id)) {
      found.unshift({ id, at: new Date() });
      toast(id);
    }
    found.splice(30);
  }
  previousDone = nowDone;
}

function st(id) { return status.get(id) || { state: "unknown", done: false }; }
function tickable(it) { const s = st(it.id); return it.hand || s.state === "unmapped" || s.state === "unknown" || s.manual; }
function ageOk(it) { return prefs.age === "all" || it.age === prefs.age || it.age === "both"; }
function counts(cat, filter = () => true) {
  let done = 0, total = 0;
  for (const it of cat.items) if (filter(it)) { total++; if (st(it.id).done) done++; }
  return { done, total };
}

// ---------- rendering ----------
function renderAll() {
  if (!catalog) return;
  renderNav(); renderTop(); renderView();
}

function renderNav() {
  const visible = catalog.categories.filter(c => c.important || !prefs.hidden.includes(c.id));
  const btn = (id, ic, label, count, complete) => el("a", {
    href: "#" + id, class: "nav-item" + (prefs.view === id && !searchText() ? " on" : "") + (complete ? " complete" : ""),
    title: label, "data-view": id,
  }, icon(ic), el("span", { class: "nav-label" }, label), count != null ? el("span", { class: "nav-count" }, count) : null);
  const items = [btn("overview", "triforce", t("overview"))];
  items.push(el("div", { class: "nav-group" }, t("important")));
  const row = c => {
    const s = catState.get(c.id) || { done: 0, total: c.items.length };
    return btn(c.id, c.icon, catLabel(c), `${s.done}/${s.total}`, s.total && s.done >= s.total);
  };
  for (const c of visible.filter(c => c.important)) items.push(row(c));
  const rest = visible.filter(c => !c.important);
  if (rest.length) items.push(el("div", { class: "nav-group" }, t("more")));
  for (const c of rest) items.push(row(c));
  $("nav").replaceChildren(...items);
}

function renderTop() {
  if (!state) return;
  const s = state;
  const pill = $("livePill");
  const src = s.live.state === "live" ? "live" : s.source;
  pill.className = "live-pill " + src;
  $("liveText").textContent = src === "live" ? t("live") : src === "save" ? t("srcSave") : t("none");
  $("readNow").hidden = !s.live.pid;
  updateTimes();
  const sum = s.summary;
  const hc = catState.get("gold_skulltulas");
  $("summary").replaceChildren(
    el("span", { class: "chip", title: t("hearts") }, icon("heart_container"), el("b", {}, String(sum.hearts)), sum.piecesHeld ? el("small", {}, ` +${sum.piecesHeld}/4`) : null),
    el("span", { class: "chip", title: t("tokens") }, icon("gold_skulltula"), el("b", {}, String(sum.tokens)), el("small", {}, `/${hc ? hc.total : 100}`)),
    el("span", { class: "chip pct", title: t("percent") }, ring(sum.percent / 100), el("b", {}, sum.percent.toFixed(1) + "%")));
  const parts = [];
  if (s.stage) parts.push("📍 " + s.stage.replace(/_/g, " "));
  if (s.slot) parts.push(t("slotSaved", { slot: s.slot, at: s.savedAt }));
  const code = s.live.code;
  if (code && code !== "live") parts.push(t("code." + code, { d: s.live.detail || "" }));
  $("detail").textContent = parts.join("  ·  ");
}

function ring(frac) {
  const r = 7, c = 2 * Math.PI * r;
  const ns = "http://www.w3.org/2000/svg";
  const svg = document.createElementNS(ns, "svg");
  svg.setAttribute("viewBox", "0 0 18 18"); svg.setAttribute("class", "ring");
  for (const [cls, len] of [["bg", c], ["fg", c * Math.min(1, Math.max(0, frac))]]) {
    const ci = document.createElementNS(ns, "circle");
    ci.setAttribute("cx", 9); ci.setAttribute("cy", 9); ci.setAttribute("r", r); ci.setAttribute("class", cls);
    ci.setAttribute("stroke-dasharray", `${len} ${c}`);
    svg.append(ci);
  }
  return svg;
}

function updateTimes() {
  if (!state) return;
  const l = state.live, parts = [];
  const now = Date.now() + clockSkew;
  if (l.every && l.every <= 5 && state.live.state === "live") { $("liveTimes").textContent = t("liveRealtime"); return; }
  if (l.lastRead) parts.push(t("liveRead", { at: new Date(l.lastRead - clockSkew).toLocaleTimeString([], { hour: "2-digit", minute: "2-digit" }) }));
  if (l.nextRead) {
    const secs = Math.max(0, Math.round((l.nextRead - now) / 1000));
    parts.push(t("liveNext", { in: `${Math.floor(secs / 60)}:${String(secs % 60).padStart(2, "0")}` }));
  } else if (l.every && l.pid) parts.push(t("liveEveryShort", { every: human(l.every) }));
  $("liveTimes").textContent = parts.join(" · ");
}
function human(secs) { return secs % 3600 === 0 ? `${secs / 3600}h` : secs % 60 === 0 ? `${secs / 60} min` : `${secs}s`; }

function searchText() { return $("search").value.trim().toLowerCase(); }
function norm(s) { return s.normalize("NFD").replace(/[\u0300-\u036f]/g, "").toLowerCase(); }

function renderView() {
  const q = searchText();
  modalList = [];
  if (q) return renderSearch(norm(q));
  const cat = catalog.categories.find(c => c.id === prefs.view);
  if (!cat) return renderOverview();
  renderCategory(cat);
}

function toolbar() {
  const seg = el("div", { class: "seg", role: "group" }, ...["all", "child", "adult"].map(a =>
    el("button", { type: "button", class: prefs.age === a ? "on" : "", onclick: () => { prefs.age = a; savePrefs(); renderView(); } },
      a !== "all" ? icon(AGE_ICON[a], "ico sm") : null, t(a))));
  const toggle = (key, label) => el("label", { class: "toggle" },
    el("input", { type: "checkbox", checked: prefs[key], onchange: e => { prefs[key] = e.target.checked; savePrefs(); renderView(); } }), label);
  return el("div", { class: "toolbar" }, seg, toggle("missing", t("missingOnly")), toggle("byArea", t("byArea")));
}

function renderCategory(cat) {
  const s = catState.get(cat.id) || { done: 0, total: cat.items.length };
  const frac = s.total ? s.done / s.total : 0;
  const cc = counts(cat, i => i.age !== "adult"), ca = counts(cat, i => i.age !== "child");
  const head = el("div", { class: "cat-head" }, icon(cat.icon, "ico xl"),
    el("div", { class: "cat-title" },
      el("h1", {}, catLabel(cat)),
      el("div", { class: "cat-sub" }, el("b", {}, `${s.done}/${s.total}`),
        el("span", {}, t("ageSplit", { c: `${cc.done}/${cc.total}`, a: `${ca.done}/${ca.total}` }))),
      el("div", { class: "bar big" }, el("i", { style: `width:${100 * frac}%` }))),
    catNote(cat) ? el("p", { class: "cat-note" }, catNote(cat)) : null);
  const groups = [["child", t("child")], ["adult", t("adult")], ["both", t("both")]]
    .filter(([a]) => prefs.age === "all" || a === prefs.age || a === "both");
  const sections = [];
  for (const [age, label] of groups) {
    const all = cat.items.filter(i => i.age === age);
    if (!all.length) continue;
    const shown = all.filter(i => !prefs.missing || !st(i.id).done);
    const c = counts({ items: all });
    sections.push(el("section", { class: "age-section " + age },
      el("h2", { class: "age-head" }, icon(AGE_ICON[age], "ico md"), label, el("span", { class: "count" }, `${c.done}/${c.total}`),
        el("div", { class: "bar" }, el("i", { style: `width:${c.total ? 100 * c.done / c.total : 0}%` }))),
      shown.length ? grid(shown, cat) : el("p", { class: "empty" }, t("allDone"))));
  }
  $("view").replaceChildren(head, toolbar(), ...sections);
}

function grid(items, cat) {
  if (!prefs.byArea) return el("div", { class: "tiles" }, items.map(it => tile(it, cat)));
  const byArea = new Map();
  for (const it of items) {
    const a = it.area || "";
    if (!byArea.has(a)) byArea.set(a, []);
    byArea.get(a).push(it);
  }
  const out = [];
  for (const [a, list] of byArea) {
    out.push(el("h3", { class: "area-head", style: `--c:${areaColor(a)}` }, a ? areaName(a) : t("areaOther")));
    out.push(el("div", { class: "tiles" }, list.map(it => tile(it, cat))));
  }
  return el("div", {}, out);
}

function tile(it, cat, showCat = false) {
  const s = st(it.id);
  const idx = modalList.length;
  modalList.push(it.id);
  const missing = s.state === "no" || (it.hand && !s.done);
  const cls = ["tile", s.done ? "done" : missing ? "missing" : "unknown"];
  if (s.manual) cls.push("manual");
  const mark = s.done ? "✔" : missing ? "" : "?";
  return el("button", { type: "button", class: cls.join(" "), style: `--c:${areaColor(it.area)}`, onclick: () => openItem(idx) },
    el("span", { class: "tile-ico" }, icon(it.icon)),
    el("span", { class: "tile-body" },
      el("span", { class: "tile-title" }, it.number ? el("span", { class: "num" }, "#" + it.number) : null, itemTitle(it)),
      el("span", { class: "tile-meta" },
        showCat ? el("span", { class: "tag" }, catLabel(cat)) : null,
        it.area && (!prefs.byArea || showCat) ? el("span", { class: "area-tag" }, areaName(it.area)) : null,
        prefs.age === "all" || showCat ? el("span", { class: "age-tag " + it.age, title: t(it.age) }, icon(AGE_ICON[it.age], "ico xs")) : null,
        it.night ? el("span", { class: "night", title: t("night") }, "☾") : null,
        media[it.id]?.length ? el("span", { class: "has-media", title: t("media") }, "▶") : null)),
    el("span", { class: "tile-mark" }, mark));
}

function renderOverview() {
  const imp = catalog.categories.filter(c => c.important);
  let cd = 0, ct = 0, ad = 0, at = 0;
  for (const c of imp) {
    const a = counts(c, i => i.age !== "adult"), b = counts(c, i => i.age !== "child");
    cd += a.done; ct += a.total; ad += b.done; at += b.total;
  }
  const tiles = imp.map(c => {
    const s = catState.get(c.id) || { done: 0, total: c.items.length };
    const a = counts(c, i => i.age !== "adult"), b = counts(c, i => i.age !== "child");
    return el("a", { href: "#" + c.id, class: "ov-card" + (s.total && s.done >= s.total ? " complete" : "") },
      icon(c.icon, "ico lg"),
      el("div", { class: "ov-body" },
        el("div", { class: "ov-title" }, catLabel(c)),
        el("div", { class: "ov-count" }, el("b", {}, String(s.done)), ` / ${s.total}`),
        el("div", { class: "bar" }, el("i", { style: `width:${s.total ? 100 * s.done / s.total : 0}%` })),
        el("div", { class: "ov-ages" },
          el("span", {}, icon("kokiri_sword", "ico xs"), `${a.done}/${a.total}`),
          el("span", {}, icon("master_sword", "ico xs"), `${b.done}/${b.total}`))));
  });
  const ages = el("div", { class: "ov-ages-big" },
    el("div", { class: "age-big child" }, icon("kokiri_sword", "ico lg"), el("div", {}, el("div", { class: "lbl" }, t("child")),
      el("b", {}, `${cd}/${ct}`), el("div", { class: "bar" }, el("i", { style: `width:${ct ? 100 * cd / ct : 0}%` })))),
    el("div", { class: "age-big adult" }, icon("master_sword", "ico lg"), el("div", {}, el("div", { class: "lbl" }, t("adult")),
      el("b", {}, `${ad}/${at}`), el("div", { class: "bar" }, el("i", { style: `width:${at ? 100 * ad / at : 0}%` })))));
  const recent = el("section", { class: "panel" }, el("h2", {}, "✨ " + t("recentFound")),
    found.length ? el("div", { class: "tiles" }, found.slice(0, 12).map(f => { const x = itemIndex.get(f.id); return tile(x.item, x.cat, true); }))
      : el("p", { class: "empty" }, t("recentNone")));
  const ch = state?.changes || [];
  const flags = ch.length ? el("details", { class: "panel flags" },
    el("summary", {}, t("flags"), el("small", {}, " — " + t("flagsHint"))),
    el("ol", {}, ch.map(c => el("li", {}, `${c.at} `, c.stage ? `[${c.stage}] ` : "", el("b", {}, c.key), ` ${c.what}`, c.label ? ` — ${c.label}` : "")))) : null;
  $("view").replaceChildren(...[el("h1", { class: "ov-h" }, t("overview")), ages, el("div", { class: "ov-grid" }, tiles), recent, flags].filter(Boolean));
}

function renderSearch(q) {
  const out = [];
  for (const cat of catalog.categories) {
    const hits = cat.items.filter(it => ageOk(it) && (!prefs.missing || !st(it.id).done) &&
      norm([itemTitle(it), it.title, areaName(it.area || ""), it.area || "", itemWhere(it), catLabel(cat)].join(" ")).includes(q));
    if (!hits.length) continue;
    out.push(el("h2", { class: "search-head" }, icon(cat.icon, "ico md"), catLabel(cat), el("span", { class: "count" }, String(hits.length))));
    out.push(el("div", { class: "tiles" }, hits.map(it => tile(it, cat))));
  }
  $("view").replaceChildren(toolbar(), ...(out.length ? out : [el("p", { class: "empty" }, t("nothing"))]));
}

// ---------- the item window ----------
function openItem(idx) {
  modalAt = idx;
  renderModal();
  if (!$("itemModal").open) $("itemModal").showModal();
}

function renderModal() {
  const id = modalList[modalAt];
  const x = itemIndex.get(id);
  if (!x) return;
  const { item: it, cat } = x;
  const s = st(id);
  const stText = s.manual ? t("stHand") : s.done ? t("stDone") : s.state === "no" || it.hand ? t("stMissing") : t("stUnknown");
  const body = [];
  body.push(el("div", { class: "m-head", style: `--c:${areaColor(it.area)}` },
    el("div", { class: "m-ico" }, icon(it.icon, "ico xl")),
    el("div", {},
      el("div", { class: "m-cat" }, icon(cat.icon, "ico xs"), catLabel(cat), it.number ? ` · #${it.number}` : ""),
      el("h2", {}, itemTitle(it)),
      el("div", { class: "chips" },
        el("span", { class: "pill " + (s.done ? "ok" : s.state === "no" || it.hand ? "no" : "unk") }, (s.done ? "✔ " : "") + stText),
        el("span", { class: "pill age " + it.age }, icon(AGE_ICON[it.age], "ico xs"), t(it.age)),
        it.area ? el("span", { class: "pill area" }, areaName(it.area)) : null,
        it.night ? el("span", { class: "pill night" }, "☾ " + t("night")) : null,
        el("span", { class: "pill src" }, tickable(it) ? t("byHand") : t("readFromGame")),
        it.guess ? el("span", { class: "pill warn" }, t("guess")) : null,
        it.unsure ? el("span", { class: "pill warn" }, t("unsure")) : null))));
  const where = itemWhere(it);
  if (where) body.push(section("🗺️ " + t("howToFind"), el("p", { class: "m-text" }, where)));
  const note = itemNote(it);
  if (note) body.push(section("💡 " + t("tip"), el("p", { class: "m-text" }, note)));
  if (it.needs) body.push(section("🎒 " + t("needs"), needsView(it.needs)));
  if (it.route?.length) {
    const start = it.route[0];
    body.push(section("🧭 " + t("route"),
      el("p", { class: "hint" }, t("routeFrom", { start: areaName(start), age: t("ageStart." + (it.age === "adult" ? "adult" : "child")) })),
      el("div", { class: "route" }, it.route.map((r, i) => [i ? el("span", { class: "arrow" }, "→") : null,
        el("span", { class: "stop", style: `--c:${areaColor(r)}` }, areaName(r))])),
      it.warp ? el("p", { class: "hint" }, "🎵 " + t("warp", { song: labelName(it.warp) })) : null));
  }
  body.push(section("🎬 " + t("media"), mediaView(it)));
  const qEn = `Zelda Ocarina of Time remake ${it.title} ${it.area || ""} ${cat.label}`;
  const qPt = `Zelda Ocarina of Time ${itemTitle(it)} ${areaName(it.area || "")} ${catLabel(cat)}`;
  body.push(el("div", { class: "m-links" },
    el("a", { class: "btn yt", target: "_blank", rel: "noopener", href: "https://www.youtube.com/results?search_query=" + encodeURIComponent(qEn) }, "▶ " + t("searchVideo")),
    prefs.lang !== "en" ? el("a", { class: "btn yt", target: "_blank", rel: "noopener", href: "https://www.youtube.com/results?search_query=" + encodeURIComponent(qPt) }, "▶ " + t("searchVideoPt")) : null,
    el("a", { class: "btn", target: "_blank", rel: "noopener", href: "https://duckduckgo.com/?q=" + encodeURIComponent(qEn + " guide") }, "🔎 " + t("searchWeb")),
    tickable(it) ? el("button", { type: "button", class: "btn primary", onclick: () => tick(id, !s.manual) }, s.manual ? t("untick") : "✔ " + t("tickDone")) : null));
  $("itemBody").replaceChildren(...body);
  $("itemPos").textContent = `${modalAt + 1} / ${modalList.length}`;
  $("prevItem").disabled = modalAt <= 0;
  $("nextItem").disabled = modalAt >= modalList.length - 1;
}

function section(title, ...content) { return el("section", { class: "m-sec" }, el("h3", {}, title), ...content); }

// needs: "(child and Boomerang) or (adult and Hookshot)" -> one line per option
function needsView(expr) {
  const options = splitTop(expr, " or ");
  return el("div", { class: "needs" }, options.map((opt, i) => el("div", { class: "need-opt" },
    i ? el("span", { class: "or" }, t("orOption")) : null,
    splitTop(unwrap(opt), " and ").map(part => needChip(unwrap(part))))));
}
function splitTop(s, sep) {
  const out = []; let depth = 0, start = 0;
  for (let i = 0; i < s.length; i++) {
    if (s[i] === "(") depth++; else if (s[i] === ")") depth--;
    else if (depth === 0 && s.startsWith(sep, i)) { out.push(s.slice(start, i)); start = i + sep.length; }
  }
  out.push(s.slice(start));
  return out.map(x => x.trim()).filter(Boolean);
}
function unwrap(s) {
  s = s.trim();
  while (s.startsWith("(") && s.endsWith(")")) {
    let depth = 0, ok = true;
    for (let i = 0; i < s.length - 1; i++) { if (s[i] === "(") depth++; else if (s[i] === ")") depth--; if (depth === 0) { ok = false; break; } }
    if (!ok) break;
    s = s.slice(1, -1).trim();
  }
  return s;
}
function needWord(w) {
  if (w === "child" || w === "adult") return t("needWords." + w);
  const m = /^(\w+)>=(\d+)$/.exec(w);
  if (m) return m[1] === "Tokens" ? t("needWords.tokens", { n: m[2] }) : `${labelName(m[1])} ≥ ${m[2]}`;
  return labelName(w);
}
function needChip(part) {
  if (/\s(and|or)\s/.test(part)) { // nested: translate words in place
    const text = part.replace(/\w+>=\d+|\w+/g, w => (w === "and" ? "+" : w === "or" ? "/" : needWord(w)));
    return el("span", { class: "need" }, text);
  }
  const cls = part === "child" || part === "adult" ? "need age " + part : "need";
  return el("span", { class: cls }, part === "child" || part === "adult" ? icon(AGE_ICON[part], "ico xs") : null, needWord(part));
}

function mediaView(it) {
  const links = media[it.id] || [];
  const list = links.map(u => el("div", { class: "media" }, embed(u),
    el("div", { class: "media-foot" }, el("a", { href: u, target: "_blank", rel: "noopener" }, shortUrl(u)),
      el("button", { type: "button", class: "mini-btn", onclick: () => saveMedia(it.id, u, true) }, t("mediaRemove")))));
  const input = el("input", { type: "url", placeholder: t("mediaPlaceholder") });
  const err = el("span", { class: "error" });
  const form = el("form", { class: "media-add", onsubmit: async e => {
    e.preventDefault();
    try { await saveMedia(it.id, input.value, false); } catch (x) { err.textContent = x.message; }
  } }, input, el("button", { type: "submit", class: "btn" }, t("mediaAdd")), err);
  return el("div", {}, links.length ? el("div", { class: "media-list" }, list) : el("p", { class: "hint" }, t("mediaNone")), form);
}
function shortUrl(u) { try { const x = new URL(u); return x.host + x.pathname.slice(0, 30); } catch { return u; } }
function youtubeId(u) {
  try {
    const x = new URL(u);
    let id = null;
    if (x.hostname === "youtu.be") id = x.pathname.slice(1);
    else if (/(^|\.)youtube(-nocookie)?\.com$/.test(x.hostname)) {
      id = x.searchParams.get("v") || (x.pathname.match(/^\/(embed|shorts|live)\/([\w-]+)/) || [])[2];
    }
    if (!id || !/^[\w-]{6,20}$/.test(id)) return null;
    const tm = x.searchParams.get("t") || x.searchParams.get("start") || "";
    const m = /^(?:(\d+)h)?(?:(\d+)m)?(?:(\d+)s?)?$/.exec(tm);
    const start = m ? (+(m[1] || 0)) * 3600 + (+(m[2] || 0)) * 60 + (+(m[3] || 0)) : 0;
    return { id, start };
  } catch { return null; }
}
function embed(u) {
  const yt = youtubeId(u);
  if (yt) return el("iframe", { class: "yt-frame", src: `https://www.youtube-nocookie.com/embed/${yt.id}${yt.start ? "?start=" + yt.start : ""}`,
    allow: "encrypted-media; picture-in-picture; fullscreen", allowfullscreen: true, loading: "lazy", referrerpolicy: "strict-origin-when-cross-origin", title: "YouTube" });
  if (/\.(png|jpe?g|gif|webp|avif)(\?|$)/i.test(u)) return el("a", { href: u, target: "_blank", rel: "noopener" }, el("img", { class: "pic", src: u, alt: "", loading: "lazy" }));
  if (/\.(mp4|webm)(\?|$)/i.test(u)) return el("video", { class: "pic", src: u, controls: true, preload: "metadata" });
  return null;
}
async function saveMedia(id, url, remove) {
  const r = await fetch("api/media", { method: "POST", body: JSON.stringify({ id, url, remove }) });
  if (!r.ok) throw new Error(await r.text());
  media = await r.json();
  renderModal(); renderView();
}

async function tick(id, done) {
  await fetch("api/manual", { method: "POST", body: JSON.stringify({ id, done }) });
}

function toast(id) {
  const x = itemIndex.get(id);
  const n = el("div", { class: "toast" }, icon(x.item.icon, "ico md"),
    el("div", {}, el("small", {}, t("found") + " · " + catLabel(x.cat)), el("b", {}, itemTitle(x.item))));
  $("toasts").append(n);
  setTimeout(() => n.classList.add("out"), 5000);
  setTimeout(() => n.remove(), 5600);
}

// ---------- the start button ----------
let control = null; // the last /api/config: can this page start the game, is it set up
async function loadControl() {
  try { control = await (await fetch("api/config")).json(); } catch { control = null; }
  renderLaunch();
  return control;
}
function renderLaunch() {
  const b = $("launchBtn");
  if (!control) { b.hidden = true; return; }
  b.hidden = false;
  const running = !!(state && state.live.pid);
  let label = t("launch"), sub = t("launchSub"), cls = "launch-btn";
  if (running) { label = t("gameOpen"); sub = t("gameOpenSub"); cls += " running"; }
  else if (!control.program) { label = t("setGame"); sub = t("setGameSub"); cls += " setup"; }
  $("launchLabel").textContent = label; $("launchSub").textContent = sub;
  b.className = cls;
  b.disabled = running || !control.canControl;
  b.title = control.canControl ? "" : t("launchOnly");
}
$("launchBtn").addEventListener("click", async () => {
  if (!control?.program) return openSettings();
  const b = $("launchBtn");
  b.disabled = true;
  try { await post("api/launch"); }
  catch (e) { toastText(e.message); b.disabled = false; }
});
function toastText(text) {
  const n = el("div", { class: "toast warn" }, el("div", {}, el("b", {}, text)));
  $("toasts").append(n);
  setTimeout(() => n.classList.add("out"), 6000);
  setTimeout(() => n.remove(), 6600);
}

// ---------- settings ----------
async function openSettings() {
  $("settingsError").textContent = "";
  const c = await loadControl();
  if (!c) return;
  $("welcome").hidden = !c.firstRun; $("settingsTitle").hidden = c.firstRun;
  const host = $("listenHost");
  if (![...host.options].some(o => o.value === c.listenHost)) host.append(el("option", { value: c.listenHost }, c.listenHost));
  host.value = c.listenHost || "127.0.0.1";
  $("listenPort").value = c.listenPort || 8787;
  $("gamePath").value = c.gamePath; $("saveDir").value = c.saveDir; $("gamePrefix").value = c.gamePrefix || "";
  $("liveEvery").value = c.liveEvery.replace(/(\D)0s$/, "$1").replace(/(\D)0m$/, "$1") || "1s";
  $("program").textContent = c.program ? t("starts", { p: c.program }) : (c.programError || t("notSet"));
  $("foundSaves").textContent = c.foundSaves ? t("foundSaves", { p: c.foundSaves }) : t("noSaves");
  $("controlNote").textContent = c.canControl ? "" : t("controlOnly");
  for (const id of ["gamePath", "gamePrefix", "saveDir", "liveEvery", "listenHost", "listenPort", "saveSettings"]) $(id).disabled = !c.canControl;
  $("catToggles").replaceChildren(...catalog.categories.filter(c => !c.important).map(cat => {
    const box = el("input", { type: "checkbox", checked: !prefs.hidden.includes(cat.id) });
    box.addEventListener("change", () => {
      prefs.hidden = box.checked ? prefs.hidden.filter(x => x !== cat.id) : [...prefs.hidden, cat.id];
      savePrefs(); renderNav();
    });
    return el("label", {}, box, icon(cat.icon, "ico xs"), catLabel(cat));
  }));
  if (!$("settings").open) $("settings").showModal();
}

async function post(url, body) {
  const r = await fetch(url, { method: "POST", body: body && JSON.stringify(body) });
  if (!r.ok) throw new Error(await r.text());
  return r;
}

// ---------- wiring ----------
function go(view) {
  prefs.view = view; savePrefs();
  $("search").value = "";
  renderNav(); renderView();
  document.querySelector(".main").scrollTo?.(0, 0);
  window.scrollTo(0, 0);
}
// #<card> or #<card>/<row id>: a card, or a row's window (shareable links);
// #settings opens the settings (the tray's "Configurações")
function fromHash() {
  const [v, item] = decodeURIComponent(location.hash.slice(1)).split("/");
  if (v === "settings") { history.replaceState(null, "", location.pathname + "#" + prefs.view); openSettings(); return; }
  if (v && v !== prefs.view && (v === "overview" || catalog.categories.some(c => c.id === v))) go(v);
  if (item && itemIndex.has(item)) {
    if (!state) { pendingItem = item; return; }
    renderView();
    const i = modalList.indexOf(item);
    if (i >= 0) openItem(i);
  }
}
let pendingItem = null;
window.addEventListener("hashchange", fromHash);
document.addEventListener("click", e => {
  const a = e.target.closest("[data-view]");
  if (a && location.hash === "#" + a.dataset.view) { e.preventDefault(); go(a.dataset.view); }
  if (e.target.closest("[data-close]")) e.target.closest("dialog").close();
});
for (const d of document.querySelectorAll("dialog")) d.addEventListener("click", e => { if (e.target === d) d.close(); });
$("prevItem").addEventListener("click", () => openItem(Math.max(0, modalAt - 1)));
$("nextItem").addEventListener("click", () => openItem(Math.min(modalList.length - 1, modalAt + 1)));
document.addEventListener("keydown", e => {
  if ($("itemModal").open && !/INPUT|TEXTAREA/.test(document.activeElement.tagName)) {
    if (e.key === "ArrowLeft" && modalAt > 0) openItem(modalAt - 1);
    if (e.key === "ArrowRight" && modalAt < modalList.length - 1) openItem(modalAt + 1);
  } else if (e.key === "/" && document.activeElement !== $("search")) { e.preventDefault(); $("search").focus(); }
});
for (const b of document.querySelectorAll("[data-lang]")) b.addEventListener("click", () => setLang(b.dataset.lang));
$("readNow").addEventListener("click", () => fetch("api/refresh", { method: "POST" }));
$("search").addEventListener("input", () => { renderNav(); renderView(); });
$("openSettings").addEventListener("click", openSettings);
$("saveSettings").addEventListener("click", async () => {
  const before = control || {};
  const body = { gamePath: $("gamePath").value, gamePrefix: $("gamePrefix").value, saveDir: $("saveDir").value,
    liveEvery: $("liveEvery").value, listenHost: $("listenHost").value, listenPort: Number($("listenPort").value) };
  try {
    const r = await post("api/config", body);
    const c = await r.json();
    if (c.listenPort !== before.listenPort || c.listenHost !== before.listenHost) {
      // served somewhere else now: go there
      const host = c.listenHost === "0.0.0.0" || c.listenHost === "::" ? location.hostname : c.listenHost;
      const url = `${location.protocol}//${host.includes(":") ? "[" + host + "]" : host}:${c.listenPort}/`;
      $("settingsError").textContent = t("moved", { url });
      setTimeout(() => { location.href = url; }, 1200);
      return;
    }
    $("settings").close();
    await loadControl();
  } catch (e) { $("settingsError").textContent = e.message; }
});
setInterval(updateTimes, 1000);

let renderQueued = false;
function onState(s) {
  applyState(s);
  if (renderQueued) return;
  renderQueued = true;
  requestAnimationFrame(() => {
    renderQueued = false;
    // keep the open window's list and scroll: re-render the view only when the window is closed
    renderNav(); renderTop(); renderLaunch();
    if ($("itemModal").open) renderModal(); else renderView();
    if (pendingItem) { const i = modalList.indexOf(pendingItem); pendingItem = null; if (i >= 0) openItem(i); }
  });
}

async function start() {
  const [cat, med] = await Promise.all([fetch("api/catalog").then(r => r.json()), fetch("api/media").then(r => r.json()).catch(() => ({}))]);
  catalog = cat; media = med || {};
  for (const c of catalog.categories) for (const it of c.items) itemIndex.set(it.id, { item: it, cat: c });
  const v = decodeURIComponent(location.hash.slice(1)).split("/")[0];
  if (v && (v === "overview" || catalog.categories.some(c => c.id === v))) prefs.view = v;
  await setLang(prefs.lang);
  const c = await loadControl();
  if (c?.firstRun && c.canControl) openSettings(); // first run: the settings before anything else
  fromHash();
  const es = new EventSource("api/events");
  es.onmessage = ev => onState(JSON.parse(ev.data));
  es.onerror = () => { $("livePill").className = "live-pill offline"; $("liveText").textContent = t("offline"); };
}
start();
