// OoT Companion page: one EventSource, the checklist drawn from each state.
"use strict";

const DEFAULT_CARDS = ["heart_pieces", "heart_containers", "gold_skulltulas", "magic_beans_planted",
  "great_fairies", "fairy_fountains", "grottos", "dungeons"];
const prefs = Object.assign({ cards: DEFAULT_CARDS, missing: false, byArea: true, collapsed: [] },
  JSON.parse(localStorage.getItem("ootc") || "{}"));
const savePrefs = () => localStorage.setItem("ootc", JSON.stringify(prefs));
const $ = id => document.getElementById(id);
let state = null;
let previousDone = new Set();

function el(tag, props = {}, ...children) {
  const e = document.createElement(tag);
  for (const [k, v] of Object.entries(props)) {
    if (k === "class") e.className = v;
    else if (k.startsWith("on")) e.addEventListener(k.slice(2), v);
    else e.setAttribute(k, v);
  }
  for (const c of children) if (c != null) e.append(c);
  return e;
}

const SOURCE_TEXT = { live: "● Live", save: "○ Save", none: "No save" };

function render() {
  if (!state) return;
  const s = state;
  const badge = $("source");
  badge.textContent = SOURCE_TEXT[s.source] || s.source;
  badge.className = "badge " + s.source;
  $("stage").textContent = s.stage ? "📍 " + s.stage.replace(/_/g, " ") : "";
  const parts = [];
  if (s.source === "save" || s.live.state === "live") {
    if (s.slot) parts.push(`${s.slot}, saved ${s.savedAt}`);
  }
  if (s.live.detail) parts.push(s.live.detail);
  $("liveDetail").textContent = parts.join(" · ");

  const sum = s.summary;
  $("summary").replaceChildren(
    el("span", {}, "♥ ", el("b", {}, String(sum.hearts)), sum.piecesHeld ? ` +${sum.piecesHeld}/4` : ""),
    el("span", {}, "🕷 ", el("b", {}, String(sum.tokens)), " tokens"),
    el("span", {}, "100%: ", el("b", {}, sum.percent.toFixed(1) + "%")));

  const q = $("search").value.trim().toLowerCase();
  const nowDone = new Set();
  const cards = [];
  for (const cat of s.categories) {
    for (const it of cat.items) if (it.done) nowDone.add(it.id);
    if (!prefs.cards.includes(cat.id)) continue;
    cards.push(card(cat, q));
  }
  $("cards").replaceChildren(...cards.filter(Boolean));
  previousDone = nowDone;

  $("changes").replaceChildren(...s.changes.map(c => el("li", {},
    `${c.at} `, c.stage ? `[${c.stage}] ` : "", el("b", {}, c.key), ` ${c.what}`, c.label ? ` — ${c.label}` : "")));
  $("changesBox").hidden = s.changes.length === 0;
}

function card(cat, q) {
  const total = cat.total, done = cat.done;
  const collapsed = prefs.collapsed.includes(cat.id);
  const head = el("h2", { onclick: () => toggleCollapsed(cat.id) }, cat.label,
    el("span", { class: "count" }, cat.kind === "counter" && cat.value == null && !cat.items.length ? "?" : `${done}/${total}`));
  const box = el("section", { class: "card" + (done >= total && total ? " complete" : "") + (collapsed ? " collapsed" : "") },
    head, el("div", { class: "bar" }, el("i", { style: `width:${total ? (100 * done / total) : 0}%` })));
  if (cat.note) box.append(el("div", { class: "note" }, cat.note));
  const items = cat.items.filter(it => (!prefs.missing || !it.done) &&
    (!q || (it.name + " " + (it.where || "")).toLowerCase().includes(q)));
  if (q && !items.length && !cat.label.toLowerCase().includes(q)) return null;
  const list = el("ul");
  let area = null;
  const sorted = prefs.byArea ? [...items].sort((a, b) => areaOf(a).localeCompare(areaOf(b))) : items;
  for (const it of sorted) {
    if (prefs.byArea && areaOf(it) !== area) {
      area = areaOf(it);
      if (area) list.append(el("li", { class: "area" }, area));
    }
    list.append(row(it));
  }
  if (cat.items.length && !items.length) list.append(el("li", { class: "area" }, prefs.missing ? "All done" : "Nothing matches"));
  box.append(list);
  return box;
}

function areaOf(it) {
  const i = it.name.indexOf(": ");
  return i > 0 ? it.name.slice(0, i) : "";
}

function row(it) {
  const tickable = it.state === "unmapped" || it.state === "unknown" || it.manual;
  const cls = ["item", it.manual ? "manual" : it.state];
  if (tickable) cls.push("tickable");
  if (it.done && previousDone.size && !previousDone.has(it.id)) cls.push("fresh");
  const mark = it.done ? "✔" : it.state === "no" ? "○" : "·";
  const name = prefs.byArea ? it.name.replace(/^[^:]+: /, "") : it.name;
  const li = el("li", { class: cls.join(" "), title: tickable ? "Not read from the game: click to tick it by hand" : "" },
    el("span", { class: "mark" }, mark),
    el("span", {}, el("span", { class: "name" }, name), it.guess ? el("span", { class: "guess" }, "guess") : null,
      it.where ? el("span", { class: "where" }, it.where) : null));
  if (tickable) li.addEventListener("click", () => tick(it.id, !it.manual));
  return li;
}

function toggleCollapsed(id) {
  prefs.collapsed = prefs.collapsed.includes(id) ? prefs.collapsed.filter(x => x !== id) : [...prefs.collapsed, id];
  savePrefs(); render();
}

async function tick(id, done) {
  await fetch("api/manual", { method: "POST", body: JSON.stringify({ id, done }) });
}

// ---------- settings ----------
async function openSettings() {
  $("settingsError").textContent = "";
  const c = await (await fetch("api/config")).json();
  $("gamePath").value = c.gamePath; $("saveDir").value = c.saveDir;
  $("program").textContent = c.program ? "Starts: " + c.program : (c.programError || "Not set: the page follows the saves only.");
  $("foundSaves").textContent = c.foundSaves ? "Found: " + c.foundSaves : "No save folder found yet.";
  $("controlNote").textContent = c.canControl ? "" : "Settings and starting the game work only on the computer running the companion.";
  for (const id of ["gamePath", "saveDir", "saveSettings", "launch"]) $(id).disabled = !c.canControl;
  $("launch").disabled = !c.canControl || !c.program || (state && state.live.pid);
  $("catToggles").replaceChildren(...(state ? state.categories : []).map(cat => {
    const box = el("input", { type: "checkbox" });
    box.checked = prefs.cards.includes(cat.id);
    box.addEventListener("change", () => {
      prefs.cards = box.checked ? [...prefs.cards, cat.id] : prefs.cards.filter(x => x !== cat.id);
      savePrefs(); render();
    });
    return el("label", {}, box, cat.label);
  }));
  $("settings").showModal();
}

async function post(url, body) {
  const r = await fetch(url, { method: "POST", body: body && JSON.stringify(body) });
  if (!r.ok) throw new Error(await r.text());
  return r;
}

$("saveSettings").addEventListener("click", async () => {
  try { await post("api/config", { gamePath: $("gamePath").value, saveDir: $("saveDir").value }); await openSettings(); }
  catch (e) { $("settingsError").textContent = e.message; }
});
$("launch").addEventListener("click", async () => {
  try { await post("api/launch"); $("settings").close(); }
  catch (e) { $("settingsError").textContent = e.message; }
});
$("openSettings").addEventListener("click", openSettings);
$("search").addEventListener("input", render);
for (const id of ["missing", "byArea"]) {
  $(id).checked = prefs[id];
  $(id).addEventListener("change", () => { prefs[id] = $(id).checked; savePrefs(); render(); });
}

// ---------- updates ----------
function connect() {
  const es = new EventSource("api/events");
  es.onmessage = ev => { state = JSON.parse(ev.data); render(); };
  es.onerror = () => { $("source").textContent = "offline"; $("source").className = "badge"; };
}
connect();
