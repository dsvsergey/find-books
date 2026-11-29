import test from "node:test";
import assert from "node:assert/strict";
import { authorList, filterEntries, fold, formatSize, isBook, sortDownloads, formatHash, minutesLeft, moveIndex, parseHash, pickFile, seriesList, sortEntries, tileColor } from "../static/logic.js";

let n = 0;
const e = (o) => ({ key: "k" + n++, lib: 1, title: "", authors: [], series: "", num: "", year: "", files: [], ...o });
const titles = (l) => l.map((x) => x.title);
const order = (l, ...a) => titles(sortEntries(l, ...a));

test("authors sort by the last word, authorless last", () => {
  const l = [e({ title: "1" }), e({ title: "2", authors: ["Василий Головачев"] }), e({ title: "3", authors: ["Кир Булычев"] })];
  assert.deepEqual(order(l, "author", false, "uk"), ["3", "2", "1"]);
  assert.deepEqual(order(l, "author", true, "uk"), ["2", "3", "1"]);
});

test("within an author: series, then number as a number, then title", () => {
  const a = ["А Б"];
  const l = [
    e({ title: "x", authors: a, series: "С", num: "10" }), e({ title: "y", authors: a, series: "С", num: "2" }),
    e({ title: "half", authors: a, series: "С", num: "1.5" }), e({ title: "none", authors: a, series: "С" }),
    e({ title: "Б", authors: a }), e({ title: "А", authors: a }), e({ title: "r", authors: a, series: "Р", num: "1" }),
  ];
  assert.deepEqual(order(l, "author", false, "uk"), ["r", "half", "y", "x", "none", "А", "Б"]);
  assert.deepEqual(order(l, "series", false, "uk"), ["r", "half", "y", "x", "none", "А", "Б"]);
  // the other way round the parts of a series still go from the first to the last
  assert.deepEqual(order(l, "series", true, "uk"), ["half", "y", "x", "none", "r", "А", "Б"]);
});

test("titles follow the Ukrainian alphabet", () => {
  const l = ["І", "Ґ", "Ж", "Г", "Є", "Д", "Е", "И"].map((t) => e({ title: t }));
  assert.deepEqual(order(l, "title", false, "uk"), ["Г", "Ґ", "Д", "Е", "Є", "Ж", "И", "І"]);
});

test("years: unknown last both ways; sorting does not change its input", () => {
  const l = [e({ title: "n" }), e({ title: "b", year: "1999" }), e({ title: "a", year: "1950" })];
  assert.deepEqual(order(l, "year", false, "uk"), ["a", "b", "n"]);
  assert.deepEqual(order(l, "year", true, "uk"), ["b", "a", "n"]);
  assert.deepEqual(titles(l), ["n", "b", "a"]);
});

test("filters combine", () => {
  const l = [e({ title: "1", lib: 1, authors: ["Йон Є", "В Г"], series: "С" }), e({ title: "2", lib: 2, authors: ["Йон Є"], series: "С" }), e({ title: "3" })];
  const f = (o) => titles(filterEntries(l, { lib: null, author: null, series: null, ...o }));
  assert.deepEqual(f({}), ["1", "2", "3"]);
  assert.deepEqual(f({ author: " йон є ".normalize("NFD") }), ["1", "2"]);
  assert.deepEqual(f({ author: "йон є", lib: 2 }), ["2"]);
  assert.deepEqual(f({ author: "" }), ["3"]);
  assert.deepEqual(f({ series: "С", author: "В Г" }), ["1"]);
  assert.equal(fold(" ЙЄ "), "йє");
});

test("author and series lists", () => {
  const l = [e({ authors: ["Кир Булычев", "А Я"], series: "Я" }), e({ authors: ["кир булычев"], series: "А" }), e({}), e({ authors: ["Б Г"], series: "Я" })];
  assert.deepEqual(authorList(l, "uk"), [{ name: "Кир Булычев", count: 2 }, { name: "Б Г", count: 1 }, { name: "А Я", count: 1 }, { name: "", count: 1 }]);
  assert.deepEqual(seriesList(l, "uk"), [{ name: "А", count: 1 }, { name: "Я", count: 2 }]);
});

const base = { lib: null, author: null, series: null, q: "", sort: "author", desc: false, view: "grid", key: "", only: null };

test("hash round trip", () => {
  for (const s of [
    base, { ...base, lib: 3, q: `"<#%&=?+ 📚`, author: "", view: "table", sort: "year", desc: true, key: "MQ-_x" },
    { ...base, author: "Йон & Є#%", series: "a=b+c d" }, { ...base, q: "Ё".normalize("NFD") },
  ]) assert.deepEqual(parseHash(formatHash(s)), s);
  assert.equal(formatHash(base), "");
});

test("a broken hash gives the default state", () => {
  for (const h of ["", "#", "#%E0%A4%A", "#sort=evil&view=x&lib=abc", "#lib=-1", "#__proto__=1"]) assert.deepEqual(parseHash(h), base);
});

test("tile colour is stable and in range", () => {
  for (const k of ["", "a", "MQDQl9Cx0ZbRgNC60LA", "📚"]) {
    assert.equal(tileColor(k), tileColor(k));
    assert.ok(Number.isInteger(tileColor(k)) && tileColor(k) >= 0 && tileColor(k) < 12);
  }
  assert.ok(new Set(Array.from({ length: 200 }, (_, i) => tileColor("k" + i))).size > 8);
});

test("arrows move inside an uneven grid", () => {
  const go = (i, key) => moveIndex(i, key, 4, 10); // rows 0-3, 4-7, 8-9
  assert.equal(go(0, "ArrowLeft"), 0);
  assert.equal(go(3, "ArrowRight"), 4);
  assert.equal(go(9, "ArrowRight"), 9);
  assert.equal(go(1, "ArrowUp"), 1);
  assert.equal(go(5, "ArrowUp"), 1);
  assert.equal(go(5, "ArrowDown"), 9);
  assert.equal(go(7, "ArrowDown"), 9);
  assert.equal(go(8, "ArrowDown"), 8);
  assert.equal(go(5, "Home"), 0);
  assert.equal(go(5, "End"), 9);
  assert.equal(go(-1, "ArrowRight"), 0);
  assert.equal(go(5, "x"), 5);
  assert.equal(moveIndex(-1, "ArrowDown", 4, 0), -1);
});

test("picks the wanted file or the first one", () => {
  const b = e({ files: [{ key: "a" }, { key: "b" }] });
  assert.equal(pickFile(b, "b").key, "b");
  assert.equal(pickFile(b, "gone").key, "a");
});

test("just added: a filter that is not kept in the address", () => {
  const l = [e({ title: "1", key: "a" }), e({ title: "2", key: "b", lib: 2 }), e({ title: "3", key: "c" })];
  const only = new Set(["a", "b"]);
  const f = (o) => titles(filterEntries(l, { lib: null, author: null, series: null, only, ...o }));
  assert.deepEqual(f({}), ["1", "2"]);
  assert.deepEqual(f({ lib: 2 }), ["2"]);
  assert.deepEqual(f({ only: null }), ["1", "2", "3"]);
  assert.equal(formatHash({ ...base, only }), "");
});

test("downloads: books, documents, copies, errors; order kept", () => {
  const d = (id, format, copy = null, error = "") => ({ id, format, copy, error, checking: false });
  const l = [d("copy", "fb2", {}), d("paper", "pdf"), d("new1", "fb2"), d("bad", "", null, "x"), d("new2", "epub"), d("txt", "txt")];
  assert.deepEqual(sortDownloads(l).map((x) => x.id), ["new1", "new2", "paper", "txt", "copy", "bad"]);
  for (const f of ["fb2", "epub", "mobi", "djvu"]) assert.ok(isBook({ format: f }), f);
  for (const f of ["pdf", "txt", "rtf", "doc", "docx", ""]) assert.ok(!isBook({ format: f }), f);
});

test("sizes", () => {
  assert.equal(formatSize(0, "uk"), "0 КБ");
  assert.equal(formatSize(1500, "uk"), "2 КБ");
  assert.equal(formatSize(1234567, "uk"), "1,2 МБ");
  assert.equal(formatSize(1234567, "en"), "1.2 MB");
});

test("minutes left", () => {
  for (const [s, m] of [[600, 10], [61, 2], [60, 1], [1, 1], [0, 0]]) assert.equal(minutesLeft(s), m);
});
