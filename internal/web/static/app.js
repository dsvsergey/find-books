import { setupAdding } from "./add.js";
import { authorList, filterEntries, fold, formatHash, moveIndex, parseHash, pickFile, seriesList, sortEntries, tileColor } from "./logic.js";
import { setupPhone } from "./phone.js";

const CHUNK = 120;
const DEBOUNCE = 150;
const tileWidth = 126, colGap = 16, rowGap = 20; // as in style.css

const $ = (id) => document.getElementById(id);

let text = {};
let lang = "en";
let entries = [];
let byFile = new Map(); // a key of any file -> its entry
let stamp = ""; // of the index the list was made from
let libraries = [];
let state = parseHash(location.hash);
let found = null; // search results: [{key, works}], null without a query
let shown = []; // [{entry, works}]
let drawn = 0;
let drawnColumns = 0;
let fileKey = ""; // the chosen format of the selected book
let side = ""; // "authors" or "series" while its list is open

function t(id, ...args) {
  let s = text[id];
  for (const a of args) s = s.replace("%s", () => a);
  return s;
}

function el(tag, props = {}, ...children) {
  const e = document.createElement(tag);
  for (const [k, v] of Object.entries(props)) {
    if (k === "class") e.className = v;
    else if (k.startsWith("on")) e.addEventListener(k.slice(2), v);
    else if (v === true) e.setAttribute(k, "");
    else if (v !== false && v !== null && v !== undefined) e.setAttribute(k, v);
  }
  e.append(...children.filter((c) => c !== null && c !== undefined));
  return e;
}

// ---- talking to findbooks

async function api(path, options) {
  let r, body;
  try {
    r = await fetch(path, options);
    body = await r.json();
  } catch (err) {
    if (err.name === "AbortError") throw err;
    body = {};
    if (!r || r.ok || r.status === 403) {
      // gone, cut off, or started again with another key
      $("stopped").hidden = false;
      throw err;
    }
  }
  $("stopped").hidden = true;
  if (!r.ok) throw Object.assign(new Error(body.error || String(r.status)), { status: r.status, shown: body.error });
  return body;
}

async function loadList() {
  const d = await api("/api/list");
  ({ text, lang, libraries, entries, stamp } = d);
  byFile = new Map(entries.flatMap((e) => e.files.map((f) => [f.key, e])));
}

// ---- address

let addressTimer = 0;

function setState(change) {
  state = { ...state, ...change };
  // not at once: Safari allows 100 changes of the address in 10 seconds
  clearTimeout(addressTimer);
  addressTimer = setTimeout(writeAddress, 300);
}

function writeAddress() {
  clearTimeout(addressTimer);
  try {
    history.replaceState(null, "", location.pathname + formatHash(state));
  } catch {
    addressTimer = setTimeout(writeAddress, 3000);
  }
}

window.addEventListener("pagehide", writeAddress);
window.addEventListener("hashchange", () => {
  clearTimeout(addressTimer);
  state = parseHash(location.hash);
  $("q").value = state.q;
  refresh();
});

// ---- search

let searchTimer = 0;
let searching = null;

function searchSoon() {
  clearTimeout(searchTimer);
  searchTimer = setTimeout(refresh, DEBOUNCE);
}

async function runSearch() {
  searching?.abort();
  if (!state.q.trim()) {
    found = null;
    return true;
  }
  const mine = (searching = new AbortController());
  const p = new URLSearchParams({ q: state.q });
  if (state.lib !== null) p.set("lib", state.lib);
  if (state.author !== null) p.set("author", state.author);
  if (state.series !== null) p.set("series", state.series);
  try {
    const answer = await api("/api/search?" + p, { signal: mine.signal });
    if (answer.stamp !== stamp) await loadList();
    if (mine.signal.aborted) return false;
    found = answer.results;
    return true;
  } catch (err) {
    if (err.name !== "AbortError" && err.shown) showError(err.shown);
    return false;
  }
}

// ---- the list

function compute() {
  if (found) return found.flatMap((f) => (byFile.has(f.key) && (!state.only || state.only.has(f.key)) ? [{ entry: byFile.get(f.key), works: f.works }] : []));
  return sortEntries(filterEntries(entries, state), state.sort, state.desc, lang).map((entry) => ({ entry, works: [] }));
}

async function refresh() {
  clearTimeout(searchTimer);
  if (!(await runSearch())) return;
  // the book may have got a better format, and with it another key
  const entry = byFile.get(state.key);
  if (entry && entry.key !== state.key) setState({ key: entry.key });
  shown = compute();
  keepFocus(() => {
    drawSide();
    drawBar();
    drawList();
    drawPanel();
  });
}

// keepFocus redraws and gives the keyboard focus to the new copy of what had
// it (the same data-f), or to the list if that is gone.
function keepFocus(draw, fallback) {
  const f = document.activeElement?.dataset.f;
  draw();
  if (f === undefined) return;
  const e = [...document.querySelectorAll("[data-f]")].find((e) => e.dataset.f === f && !e.disabled);
  if (e) e.focus({ preventScroll: true });
  else if (fallback) fallback.focus();
  else focusList();
}

function drawBar() {
  for (const [id, view] of [["grid-view", "grid"], ["table-view", "table"]]) $(id).setAttribute("aria-pressed", state.view === view);
  $("sort").value = state.sort;
  $("sort").disabled = found !== null;
  const chips = [];
  if (state.author !== null) chips.push(chip(state.author || t("noAuthor"), { author: null }));
  if (state.series !== null) chips.push(chip(state.series, { series: null }));
  if (state.only) chips.unshift(chip(t("justAdded"), { only: null }));
  $("chips").replaceChildren(el("span", { class: "count" }, String(shown.length)), ...chips);
}

function chip(name, change) {
  return el("button", { class: "chip", "data-f": "chip " + name, "aria-label": t("clearFilter", name), onclick: () => apply(change) }, name, el("span", { "aria-hidden": "true" }, " ×"));
}

// apply changes what is listed.
function apply(change) {
  setState(change);
  return refresh();
}

const more = new IntersectionObserver((seen) => {
  if (seen.some((s) => s.isIntersecting)) drawMore();
}, { rootMargin: "1200px" });

function drawList() {
  const table = state.view === "table";
  $("grid").hidden = table;
  $("table").hidden = !table;
  $("grid").replaceChildren();
  $("rows").replaceChildren();
  drawHead();
  drawn = 0;
  drawnColumns = columns();
  $("grid").style.setProperty("--columns", drawnColumns);
  $("main").scrollTop = 0;
  const i = selectedIndex();
  drawMore(i + 1);
  const empty = entries.length === 0 ? t("emptyIndex") : shown.length === 0 ? t("nothing") : "";
  $("empty").textContent = empty;
  $("empty").hidden = !empty;
  markSelected(i >= 0);
}

const list = () => (state.view === "table" ? $("rows") : $("grid"));

// drawMore adds items by portions, at least up to the first `upTo`. A portion
// of tiles is a grid of its own with whole rows: laying out one grid of
// thousands of tiles whenever a cover arrives takes a fifth of a second.
function drawMore(upTo = 0) {
  if (drawn >= shown.length) return;
  do {
    if (state.view === "table") {
      $("rows").append(...items(row, CHUNK));
    } else {
      const cols = drawnColumns;
      const part = el("div", { class: "part", role: "presentation" }, ...items(tile, Math.ceil(CHUNK / cols) * cols));
      const first = $("grid").firstElementChild;
      $("grid").append(part);
      // how tall it is while off screen
      const rows = Math.ceil(part.children.length / cols);
      const rowHeight = (first ?? part).firstElementChild.offsetHeight;
      part.style.containIntrinsicBlockSize = `auto ${rows * rowHeight + (rows - 1) * rowGap}px`;
    }
  } while (drawn < Math.min(upTo, shown.length));
  // observe anew: an unchanged intersection is not reported again
  more.unobserve($("sentinel"));
  if (drawn < shown.length) more.observe($("sentinel"));
}

function items(make, count) {
  const out = [];
  for (const end = Math.min(shown.length, drawn + count); drawn < end; drawn++) out.push(make(shown[drawn], drawn));
  return out;
}

function colorTile(entry) {
  return el("div", { class: "cover c" + tileColor(entry.key), "aria-hidden": "true" }, el("b", {}, entry.title), el("i", {}, entry.authors.join(", ")));
}

function coverOf(entry, eager) {
  if (!entry.cover) return colorTile(entry);
  const img = el("img", { class: "cover", alt: "", draggable: "false", decoding: "async", loading: eager ? "eager" : "lazy" });
  img.addEventListener("error", () => img.replaceWith(colorTile(entry)), { once: true });
  img.src = "/api/cover?" + new URLSearchParams({ key: entry.cover.key, v: entry.cover.ver });
  return img;
}

function tile({ entry, works }, i) {
  return el("div", { class: "tile", role: "option", id: "i" + i, "aria-selected": "false", title: entry.title, onclick: () => choose(i), ondblclick: () => act("/api/open") },
    coverOf(entry), el("b", {}, entry.title), el("i", {}, entry.authors.join(", ")),
    found ? el("em", { class: works.length ? "" : "none" }, works.map((w) => w.title).join(" · ") || "\u00a0") : null);
}

const seriesText = (e) => (e.num ? `${e.series} · ${e.num}` : e.series);

function row({ entry, works }, i) {
  return el("tr", { id: "i" + i, "aria-selected": "false", onclick: () => choose(i), ondblclick: () => act("/api/open") },
    el("td", { title: entry.title }, entry.title, works.length ? el("em", {}, works.map((w) => w.title).join(" · ")) : null),
    el("td", { title: entry.authors.join(", ") }, entry.authors.join(", ")), el("td", {}, seriesText(entry)), el("td", {}, entry.year),
    el("td", {}, entry.files.map((f) => f.format.toUpperCase()).join(" ")));
}

function drawHead() {
  const head = [["title", t("colTitle")], ["author", t("colAuthor")], ["series", t("colSeries")], ["year", t("colYear")]].map(([by, name]) => {
    const on = !found && state.sort === by;
    return el("th", { "aria-sort": on ? (state.desc ? "descending" : "ascending") : false },
      el("button", { "data-f": "head " + by, disabled: found !== null, onclick: () => apply({ sort: by, desc: state.sort === by && !state.desc }) }, name, on ? (state.desc ? " ↓" : " ↑") : ""));
  });
  $("head").replaceChildren(...head, el("th", {}, t("colFormats")));
}

// ---- selection

const selectedIndex = () => shown.findIndex((s) => s.entry.key === state.key);

function choose(i) {
  if (i < 0 || i >= shown.length) return;
  if (i >= drawn) drawMore(i + 1);
  if (shown[i].entry.key !== state.key) fileKey = "";
  setState({ key: shown[i].entry.key });
  markSelected(true);
  drawPanel();
}

function markSelected(scroll) {
  for (const e of list().querySelectorAll("[aria-selected=true]")) e.setAttribute("aria-selected", "false");
  const i = selectedIndex();
  const item = i >= 0 ? $("i" + i) : null;
  for (const box of [$("grid"), $("table")]) box.removeAttribute("aria-activedescendant");
  if (!item) return;
  item.setAttribute("aria-selected", "true");
  (state.view === "table" ? $("table") : $("grid")).setAttribute("aria-activedescendant", item.id);
  if (scroll) item.scrollIntoView({ block: "nearest" });
}

// measured before a list is drawn; drawnColumns is what it was drawn with
const columns = () => (state.view === "table" ? 1 : Math.max(1, Math.floor(($("grid").clientWidth + colGap) / (tileWidth + colGap))));

// ---- the book

let loading = null;

const library = (id) => libraries.find((l) => l.id === id);

function showError(message) {
  $("error").textContent = message || "";
  $("error").hidden = !message;
}

function drawPanel() {
  loading?.abort();
  showError("");
  const entry = byFile.get(state.key);
  phone.bookShown(entry);
  if (!entry) {
    $("book").replaceChildren(el("p", { class: "muted" }, t("pickBook")));
    return;
  }
  const file = pickFile(entry, fileKey);
  const lib = library(entry.lib);
  const online = lib?.online;
  const links = (names, change) => names.flatMap((n, i) => [i ? ", " : null, el("button", { class: "link", "data-f": "link " + n, onclick: () => apply(change(n)) }, n)]);
  const details = [
    entry.authors.length ? el("p", {}, ...links(entry.authors, (author) => ({ author })).filter(Boolean)) : null,
    entry.series ? el("p", {}, ...links([entry.series], (series) => ({ series })), entry.num ? " · " + entry.num : "") : null,
    el("p", { class: "muted" }, [entry.year, entry.genres.join(", "), lib?.name].filter(Boolean).join(" · ")),
  ];
  const formats = entry.files.map((f) =>
    el("button", { class: "format", "data-f": "format " + f.key, "aria-pressed": String(f === file), onclick: () => { fileKey = f.key; keepFocus(drawPanel); } }, f.format.toUpperCase()));
  $("book").replaceChildren(
    coverOf(entry, true), el("h2", {}, entry.title), ...details.filter(Boolean),
    el("div", { class: "formats", role: "group", "aria-label": t("formats") }, ...formats),
    el("div", { class: "actions" },
      el("button", { class: "primary", "data-f": "open", disabled: !online, onclick: () => act("/api/open") }, t("open")),
      el("button", { "data-f": "phone", disabled: !online, onclick: () => phone.open({ fileKey: file.key, title: entry.title }) }, t("phone")),
      el("button", { "data-f": "reveal", disabled: !online, onclick: () => act("/api/reveal") }, t("reveal"))),
    ...(online ? [] : [el("p", { class: "muted" }, t("offline", lib?.volume ?? ""))]),
    el("div", { id: "annotation" }), el("div", { id: "works" }));
  loadBook(entry);
}

let reloadedFor = ""; // the last book change the list was reloaded for

async function loadBook(entry) {
  const mine = (loading = new AbortController());
  let b;
  try {
    b = await api("/api/book?" + new URLSearchParams({ key: entry.key }), { signal: mine.signal });
  } catch (err) {
    if (err.name !== "AbortError") showError(err.shown);
    return;
  }
  if (mine.signal.aborted) return;
  const change = b.key + " " + b.ver;
  if ((b.key !== entry.key || b.ver !== entry.ver) && change !== reloadedFor) {
    // re-read since the list was loaded
    reloadedFor = change;
    try {
      await loadList();
    } catch {
      return;
    }
    await refresh();
    return;
  }
  $("annotation").replaceChildren(...(b.annotation || t("noAnnotation")).split("\n\n").map((p) => el("p", { class: b.annotation ? "" : "muted" }, p)));
  if (b.works.length) {
    const hit = new Set(shown.find((s) => s.entry.key === entry.key)?.works.map((w) => w.ord));
    let author = null;
    const items = b.works.map((w, i) => {
      const own = w.author && fold(w.author) !== author;
      author = fold(w.author);
      return el("li", { class: hit.has(i) ? "hit" : "" }, w.title, own ? el("span", { class: "muted" }, " — " + w.author) : null);
    });
    $("works").replaceChildren(el("h3", {}, t("works")), el("ol", {}, ...items));
    $("works").querySelector(".hit")?.scrollIntoView({ block: "nearest" });
  }
}

async function act(path) {
  const entry = byFile.get(state.key);
  if (!entry || !library(entry.lib)?.online) return;
  showError("");
  try {
    await api(path, { method: "POST", headers: { "Content-Type": "application/json" }, body: JSON.stringify({ key: pickFile(entry, fileKey).key }) });
  } catch (err) {
    showError(err.shown);
    if (err.status === 409) refreshLibraries();
  }
}

// ---- left side

function drawSide() {
  const item = (name, count, on, change, mark) =>
    el("button", { class: "item", "data-f": "lib " + change.lib, "aria-current": on ? "true" : false, onclick: () => apply(change) },
      el("span", {}, mark ? "○ " + name : name), el("span", { class: "count" }, String(count)));
  $("libs").replaceChildren(
    item(t("allBooks"), entries.length, state.lib === null && state.author === null && state.series === null && !state.only, { lib: null, author: null, series: null, only: null }),
    ...libraries.map((l) => item(l.name, l.count, state.lib === l.id, { lib: l.id }, !l.online)));
  for (const b of [$("authors-tab"), $("series-tab")]) b.setAttribute("aria-expanded", String(b.dataset.side === side));
  $("side-box").hidden = !side;
  if (side) drawNames();
}

function drawNames() {
  const scope = filterEntries(entries, { lib: state.lib, author: null, series: null });
  const authors = side === "authors";
  const names = authors ? authorList(scope, lang) : seriesList(scope, lang);
  const part = fold($("side-filter").value);
  $("names").replaceChildren(...names
    .filter((n) => !part || fold(n.name || t("noAuthor")).includes(part))
    .map((n) => {
      const on = authors ? state.author !== null && fold(state.author) === fold(n.name) : state.series === n.name;
      const change = authors ? { author: on ? null : n.name } : { series: on ? null : n.name };
      return el("button", { class: "item", "data-f": "name " + n.name, "aria-current": on ? "true" : false, onclick: () => apply(change) },
        el("span", {}, n.name || t("noAuthor")), el("span", { class: "count" }, String(n.count)));
    }));
}

async function refreshLibraries() {
  try {
    const d = await api("/api/libraries");
    if (d.stamp !== stamp) {
      await loadList();
      await refresh();
      return;
    }
    const changed = JSON.stringify(d.libraries) !== JSON.stringify(libraries);
    libraries = d.libraries;
    adding.drawStale();
    if (changed) keepFocus(() => { drawSide(); drawPanel(); });
  } catch {
    // the "stopped" strip already says it
  }
}

// ---- page

function setTexts() {
  document.documentElement.lang = lang;
  for (const e of document.querySelectorAll("[data-t]")) e.textContent = text[e.dataset.t];
  for (const e of document.querySelectorAll("[data-t-alt]")) e.alt = text[e.dataset.tAlt];
  for (const e of document.querySelectorAll("[data-t-label]")) e.setAttribute("aria-label", text[e.dataset.tLabel]);
  for (const e of document.querySelectorAll("[data-t-hint]")) {
    e.placeholder = text[e.dataset.tHint];
    e.setAttribute("aria-label", text[e.dataset.tHint]);
  }
}

function wire() {
  $("q").addEventListener("input", () => {
    setState({ q: $("q").value });
    searchSoon();
  });
  $("sort").addEventListener("change", () => apply({ sort: $("sort").value, desc: false }));
  $("grid-view").addEventListener("click", () => apply({ view: "grid" }));
  $("table-view").addEventListener("click", () => apply({ view: "table" }));
  for (const b of [$("authors-tab"), $("series-tab")])
    b.addEventListener("click", () => {
      side = side === b.dataset.side ? "" : b.dataset.side;
      $("side-filter").value = "";
      drawSide();
    });
  $("side-filter").addEventListener("input", drawNames);
  window.addEventListener("focus", refreshLibraries);
  new ResizeObserver(() => {
    if (columns() !== drawnColumns) drawList();
  }).observe($("main"));
  document.addEventListener("keydown", onKey);
}

function onKey(e) {
  if (phone.isOpen()) return; // the dialog has its own keys
  if (e.ctrlKey || e.metaKey || e.altKey || e.isComposing) return;
  const typing = e.target.matches("input, select");
  if ((e.key === "/" || e.code === "Slash" && !e.shiftKey) && !typing) {
    $("q").focus();
    $("q").select();
  } else if (e.key === "Escape") {
    if (e.target.closest("#add-box")) adding.close();
    else if (e.target === $("side-filter") && $("side-filter").value) {
      $("side-filter").value = "";
      drawNames();
    } else if (state.q) {
      $("q").value = "";
      apply({ q: "" });
    } else if (adding.close()) {
      // the box for adding is what was closed
    } else apply({ author: null, series: null, only: null });
  } else if (e.key === "ArrowDown" && e.target === $("q")) {
    focusList();
    if (selectedIndex() < 0) choose(0);
  } else if (e.target === $("grid") || e.target === $("table")) {
    if (e.key === "Enter") act("/api/open");
    else {
      const i = selectedIndex();
      const to = moveIndex(i, e.key, drawnColumns, shown.length);
      if (to === i) return;
      choose(to);
    }
  } else return;
  e.preventDefault();
}

const focusList = () => (state.view === "table" ? $("table") : $("grid")).focus();

const adding = setupAdding({
  api, t, el, $, keepFocus,
  lang: () => lang,
  libraries: () => libraries,
  changed: refreshLibraries,
  blocked: () => phone.isOpen(),
  // show puts just added books in sight.
  async show(keys) {
    await loadList();
    const all = keys.map((k) => byFile.get(k)?.key).filter(Boolean);
    $("q").value = "";
    fileKey = "";
    await apply({ q: "", lib: null, author: null, series: null, key: (!phone.isOpen() && all[0]) || state.key, only: all.length > 1 || state.only ? new Set([...(state.only ?? []), ...all]) : null });
  },
});

const phone = setupPhone({
  api, t, el, $,
  lang: () => lang,
  offline: refreshLibraries,
  closed() {
    const b = document.querySelector('[data-f="phone"]');
    if (b && !b.disabled) b.focus({ preventScroll: true });
    else focusList();
  },
});

async function start() {
  try {
    await loadList();
  } catch {
    $("stopped").hidden = false;
    return;
  }
  setTexts();
  $("q").value = state.q;
  wire();
  await refresh();
  adding.start();
  document.body.classList.add("ready");
}

start();
