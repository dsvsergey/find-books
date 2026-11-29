// The page's logic without the page: sorting, filtering, the address.

export const fold = (s) => s.normalize("NFC").trim().toLowerCase();

const lastWord = (name) => name.slice(name.lastIndexOf(" ") + 1);

// blank values go last whichever way the rest is sorted.
function blanksLast(a, b, compare) {
  if (!a || !b) return (a ? 0 : 1) - (b ? 0 : 1);
  return compare(a, b);
}

const number = (s) => {
  const n = parseFloat(s.replace(",", "."));
  return Number.isNaN(n) ? Infinity : n;
};

function byNumber(a, b) {
  const x = number(a), y = number(b);
  return x === y ? 0 : x - y;
}

export function sortEntries(entries, by, desc, lang) {
  const text = new Intl.Collator(lang, { numeric: true }).compare;
  const dir = desc ? -1 : 1;
  const author = (d) => (a, b) =>
    blanksLast(a.authors[0], b.authors[0], (x, y) => d * (text(lastWord(x), lastWord(y)) || text(x, y)));
  const series = (d) => (a, b) =>
    blanksLast(a.series, b.series, (x, y) => d * text(x, y)) || byNumber(a.num, b.num);
  const title = (d) => (a, b) => d * text(a.title, b.title);
  const year = (d) => (a, b) => blanksLast(a.year, b.year, (x, y) => d * byNumber(x, y));
  const chains = {
    author: [author(dir), series(1), title(1)],
    title: [title(dir), author(1)],
    series: [series(dir), title(1), author(1)],
    year: [year(dir), author(1), series(1), title(1)],
  };
  const chain = chains[by];
  return entries.toSorted((a, b) => {
    for (const compare of chain) {
      const c = compare(a, b);
      if (c) return c;
    }
    return 0;
  });
}

export function filterEntries(entries, { lib, author, series, only }) {
  const wanted = author === null ? null : fold(author);
  return entries.filter((e) =>
    (!only || only.has(e.key)) &&
    (lib === null || e.lib === lib) &&
    (series === null || e.series === series) &&
    (wanted === null || (wanted === "" ? e.authors.length === 0 : e.authors.some((a) => fold(a) === wanted))));
}

export function authorList(entries, lang) {
  const found = new Map();
  let none = 0;
  for (const e of entries) {
    if (!e.authors.length) none++;
    for (const a of e.authors) {
      const f = fold(a);
      const known = found.get(f);
      if (known) known.count++;
      else found.set(f, { name: a, count: 1 });
    }
  }
  const text = new Intl.Collator(lang).compare;
  const out = [...found.values()].sort((a, b) => text(lastWord(a.name), lastWord(b.name)) || text(a.name, b.name));
  if (none) out.push({ name: "", count: none });
  return out;
}

export function seriesList(entries, lang) {
  const found = new Map();
  for (const e of entries) if (e.series) found.set(e.series, (found.get(e.series) || 0) + 1);
  const text = new Intl.Collator(lang, { numeric: true }).compare;
  return [...found].map(([name, count]) => ({ name, count })).sort((a, b) => text(a.name, b.name));
}

export function parseHash(hash) {
  const p = new URLSearchParams(hash.replace(/^#/, ""));
  const one = (name, allowed) => (allowed.includes(p.get(name)) ? p.get(name) : allowed[0]);
  return {
    lib: /^[1-9]\d*$/.test(p.get("lib") || "") ? Number(p.get("lib")) : null,
    author: p.get("author"),
    series: p.get("series") || null,
    q: p.get("q") || "",
    sort: one("sort", ["author", "title", "series", "year"]),
    desc: p.get("desc") === "1",
    view: one("view", ["grid", "table"]),
    key: p.get("key") || "",
    only: null, // just added books; not kept in the address
  };
}

export function formatHash(s) {
  const p = new URLSearchParams();
  if (s.lib !== null) p.set("lib", s.lib);
  if (s.author !== null) p.set("author", s.author);
  if (s.series !== null) p.set("series", s.series);
  if (s.q) p.set("q", s.q);
  if (s.sort !== "author") p.set("sort", s.sort);
  if (s.desc) p.set("desc", "1");
  if (s.view !== "grid") p.set("view", s.view);
  if (s.key) p.set("key", s.key);
  const text = p.toString();
  return text && "#" + text;
}

// tileColor gives a book without a cover its own lasting colour, 0 to 11.
export function tileColor(key) {
  let h = 2166136261;
  for (let i = 0; i < key.length; i++) h = Math.imul(h ^ key.charCodeAt(i), 16777619);
  return (h >>> 0) % 12;
}

// moveIndex moves the selection i among count tiles in rows of cols.
export function moveIndex(i, key, cols, count) {
  if (!count) return -1;
  const moves = { ArrowLeft: i - 1, ArrowRight: i + 1, ArrowUp: i - cols, ArrowDown: i + cols, Home: 0, End: count - 1 };
  if (!(key in moves)) return i;
  if (i < 0) return 0;
  const to = moves[key];
  if (to < 0) return i;
  if (to < count) return to;
  // down from above an uneven last row ends on its last tile
  const lastRow = Math.floor((count - 1) / cols);
  return key === "ArrowDown" && Math.floor(i / cols) < lastRow ? count - 1 : i;
}

export const pickFile = (entry, fileKey) => entry.files.find((f) => f.key === fileKey) || entry.files[0];

// isBook tells e-books from documents, which are seldom books.
export const isBook = (d) => ["fb2", "epub", "mobi", "djvu"].includes(d.format);

export function sortDownloads(items) {
  const rank = (d) => (d.error ? 3 : d.copy ? 2 : isBook(d) || d.checking ? 0 : 1);
  return items.toSorted((a, b) => rank(a) - rank(b));
}

export function formatSize(bytes, lang) {
  const [kb, mb] = lang === "uk" ? ["КБ", "МБ"] : ["KB", "MB"];
  if (bytes < 1e6) return `${Math.ceil(bytes / 1000)} ${kb}`;
  return `${(bytes / 1e6).toLocaleString(lang, { maximumFractionDigits: 1 })} ${mb}`;
}

export const minutesLeft = (seconds) => Math.ceil(seconds / 60);
