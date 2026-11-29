// Adding books: dropped or chosen files, the Downloads list, jobs.
import { formatSize, isBook, sortDownloads } from "./logic.js";

const POLL = 400;
const AT_ONCE = 4; // uploads
const MAX_SIZE = 500 * 2 ** 20;

const sleep = (ms) => new Promise((done) => setTimeout(done, ms));

// setupAdding wires the part of the page for adding books. page is what it
// needs from the rest of the page.
export function setupAdding(page) {
  const { api, t, el, $, keepFocus } = page;
  const post = (path, body) => api(path, { method: "POST", headers: { "Content-Type": "application/json" }, body: JSON.stringify(body) });
  let items = []; // of Downloads
  let hidden = 0;
  let checking = false;
  let listError = "";
  const selected = new Set();
  let polling = false;
  let pollAgain = false;
  let mainProblem = "";

  // ---- the box

  async function open() {
    $("add-box").hidden = false;
    $("add").setAttribute("aria-expanded", "true");
    $("choose-files").focus();
    drawDownloads();
    await Promise.allSettled([loadMain(), loadDownloads()]);
  }

  // close says whether there was something to close.
  function close() {
    if ($("add-box").hidden) return false;
    $("add-box").hidden = true;
    $("add").setAttribute("aria-expanded", "false");
    $("add").focus();
    return true;
  }

  function problem(text) {
    $("main-problem").textContent = text || "";
    $("main-problem").hidden = !text;
  }

  function drawMain(m) {
    $("main-dir").textContent = m.dir;
    mainProblem = m.problem;
    problem(m.problem);
    $("choose-files").disabled = Boolean(mainProblem);
    drawButtons();
  }

  async function loadMain() {
    drawMain(await api("/api/main"));
  }

  async function changeMain() {
    $("change-main").disabled = true;
    try {
      const m = await post("/api/main/choose", {});
      if (!m.canceled) drawMain(m);
    } catch (err) {
      problem(err.shown);
    } finally {
      $("change-main").disabled = false;
    }
  }

  // ---- Downloads

  let listing = 0;

  async function loadDownloads() {
    const mine = ++listing;
    selected.clear();
    checking = true;
    drawDownloads();
    for (let fresh = "?fresh=1"; mine === listing; fresh = "") {
      let d;
      try {
        d = await api("/api/downloads" + fresh);
      } catch {
        checking = false;
        drawDownloads();
        return;
      }
      if (mine !== listing) return;
      const before = JSON.stringify([items, hidden, checking, listError]);
      ({ items, hidden, checking } = d);
      listError = d.error;
      if (JSON.stringify([items, hidden, checking, listError]) !== before) drawDownloads();
      if (!checking || $("add-box").hidden) return;
      await sleep(POLL);
    }
  }

  function drawDownloads() {
    for (const id of selected) if (!items.some((i) => i.id === id)) selected.delete(id);
    const notes = [];
    if (listError) notes.push(listError);
    else if (checking) notes.push(t("checking"));
    else if (!items.length) notes.push(t("downloadsEmpty"));
    if (hidden) notes.push(t("downloadsHidden", String(hidden)));
    $("downloads-note").textContent = notes.join(" · ");
    keepFocus(() => $("downloads").replaceChildren(...sortDownloads(items).map(line)), $("choose-files"));
    drawButtons();
  }

  function drawButtons() {
    $("add-selected").textContent = t("addSelected", String(selected.size));
    $("add-selected").disabled = !selected.size || Boolean(mainProblem);
    $("select-new").disabled = checking || !items.some(isNew);
  }

  // documents are never taken without being ticked one by one
  const isNew = (i) => isBook(i) && !i.copy && !i.error && !i.checking;

  function line(i) {
    const box = el("input", { type: "checkbox", "data-f": "download " + i.id, checked: selected.has(i.id), disabled: Boolean(i.error),
      onchange: () => { if (box.checked) selected.add(i.id); else selected.delete(i.id); drawButtons(); } });
    const mark = i.error || (i.checking ? t("checking") : i.copy ? t("copyMark", i.copy.format.toUpperCase(), i.copy.library) : "");
    return el("label", {}, box, el("span", { title: i.title }, i.title || i.name), el("span", {}, i.authors.join(", ")), el("span", { class: "muted", title: i.name }, i.name),
      el("span", {}, i.format.toUpperCase()), el("span", { class: "muted" }, formatSize(i.size, page.lang())), el("span", { class: i.error ? "bad" : "muted", title: mark }, mark));
  }

  async function addSelected() {
    const downloads = [...selected];
    if (!downloads.length) return;
    selected.clear();
    drawDownloads();
    $("choose-files").focus();
    await addAll([], downloads, [], []);
    if (!$("add-box").hidden) loadDownloads();
  }

  // ---- files

  let waiting = []; // {file, n, batch}: to be uploaded, of all drops
  let workers = 0;
  let sent = 0, toSend = 0; // of the current run of uploads
  let uploading = new AbortController();

  // addFiles uploads the files and adds them together. Several drops share
  // the workers: a browser has only six connections for everything.
  async function addFiles(files, errors = []) {
    const batch = { ids: new Array(files.length), skipped: [], errors, left: files.length };
    const done = new Promise((all) => { batch.done = all; });
    toSend += files.length;
    waiting.push(...files.map((file, n) => ({ file, n, batch })));
    if (!files.length) batch.done();
    while (workers < AT_ONCE && workers < waiting.length) work();
    drawProgress();
    await done;
    await addAll(batch.ids.filter(Boolean), [], batch.skipped, batch.errors);
  }

  async function work() {
    workers++;
    for (let w; (w = waiting.shift()); ) {
      await send(w);
      if (--w.batch.left === 0) w.batch.done();
      sent++;
      drawProgress();
    }
    if (--workers === 0) {
      sent = toSend = 0;
      drawProgress();
    }
  }

  async function send({ file, n, batch }) {
    const { signal } = uploading;
    try {
      if (file.size > MAX_SIZE) throw { shown: t("fileTooBig") };
      // a file that cannot be read looks like a server that is gone
      await file.slice(0, 1).arrayBuffer().catch(() => { throw { shown: t("unreachable") }; });
      const u = await api("/api/upload?" + new URLSearchParams({ name: file.name }), { method: "POST", body: file, signal });
      if (u.skipped) batch.skipped.push({ name: file.name, why: t("copyMark", u.copy.format.toUpperCase(), u.copy.library) });
      else batch.ids[n] = u.id;
    } catch (err) {
      batch.errors.push({ name: file.name, why: err.name === "AbortError" ? t("canceled") : err.shown || t("unreachable") });
      if (err instanceof TypeError) api("/api/status").catch(() => {}); // is it really gone?
    }
  }

  function cancelUploads() {
    for (const w of waiting) {
      w.batch.errors.push({ name: w.file.name, why: t("canceled") });
      if (--w.batch.left === 0) w.batch.done();
    }
    waiting = [];
    uploading.abort();
    uploading = new AbortController();
  }

  async function addAll(uploads, downloads, skipped, errors) {
    let r = { added: [], skipped: [], errors: [] };
    let failed = "";
    if (uploads.length || downloads.length) {
      try {
        const { id } = await post("/api/add", { uploads, downloads });
        poll();
        const last = await finished(id);
        r = last.result ?? r;
        failed = last.error;
      } catch (err) {
        failed = err.shown || t("unreachable");
      }
    }
    const lines = [];
    if (failed) lines.push(failed);
    if (r.added.length) lines.push(t("sumAdded", r.added.map((a) => a.title).slice(0, 5).join(", ") + (r.added.length > 5 ? ` … (${r.added.length})` : "")));
    for (const a of r.added) {
      if (a.broken) lines.push(t("sumBroken", a.title));
      if (a.copy) lines.push(t("sumCopy", a.title, a.copy.format.toUpperCase(), a.copy.library));
    }
    for (const s of [...skipped, ...r.skipped]) lines.push(t("sumSkipped", s.name, s.why));
    for (const e of [...errors, ...r.errors]) lines.push(t("sumError", e.name, e.why));
    showSummary(lines);
    if (r.added.length) await page.show(r.added.map((a) => a.key)).catch(() => {});
  }

  async function finished(id) {
    for (;;) {
      const s = await api("/api/status?" + new URLSearchParams({ id }));
      if (s.last) return s.last;
      await sleep(POLL);
    }
  }

  // ---- progress

  let job = null; // the running job of the server

  function drawProgress() {
    let text = "";
    if (sent < toSend) text = t("uploading", String(sent), String(toSend));
    else if (job) text = jobText(job);
    $("progress").hidden = !text;
    if ($("progress-text").textContent !== text) $("progress-text").textContent = text;
  }

  function jobText(j) {
    if (j.kind === "add" && j.total) return t("addingJob", String(Math.min(j.done + 1, j.total)), String(j.total), j.what);
    if (j.kind === "scan" && j.what) return t("scanningJob", j.what, String(j.done), String(j.total));
    return t("jobWaiting");
  }

  function cancel() {
    if (sent < toSend) cancelUploads();
    else if (job) post("/api/cancel", { id: job.id }).catch(() => {});
  }

  // showSummary adds to what is shown: it stays until it is closed.
  function showSummary(lines) {
    $("summary-text").append(...lines.map((l) => el("p", {}, l)));
    while ($("summary-text").children.length > 200) $("summary-text").firstChild.remove();
    $("summary").hidden = !$("summary-text").children.length;
    $("summary-text").scrollTop = 1e6;
  }

  function closeSummary() {
    $("summary-text").replaceChildren();
    showSummary([]);
  }

  // poll follows the jobs of the server while there are any.
  async function poll() {
    pollAgain = true;
    if (polling) return;
    polling = true;
    try {
      while (pollAgain) {
        pollAgain = false;
        const s = await api("/api/status");
        const ended = job && s.job?.id !== job.id;
        job = s.job;
        drawProgress();
        if (ended) await page.changed();
        if (job || s.queued) {
          pollAgain = true;
          await sleep(POLL);
        }
      }
    } catch {
      job = null; // the "stopped" strip already says why
      drawProgress();
    } finally {
      polling = false;
    }
  }

  async function rescan() {
    try {
      const { id } = await post("/api/rescan", {});
      poll();
      const last = await finished(id);
      const libs = last.result ?? [];
      const sum = (k) => String(libs.reduce((n, l) => n + l[k], 0));
      const lines = [last.error || t("scanDone", sum("added"), sum("updated"), sum("removed"))];
      for (const l of libs) {
        if (l.failed) lines.push(t("scanFailed", l.name));
        else if (l.problems) lines.push(t("scanProblems", l.name, String(l.problems)));
      }
      showSummary(lines);
      await page.changed();
    } catch (err) {
      if (err.shown) showSummary([err.shown]);
    }
  }

  function drawStale() {
    const old = page.libraries().filter((l) => l.stale && l.online).map((l) => l.name);
    $("stale").hidden = !old.length;
    if (old.length) $("stale").replaceChildren(el("span", {}, t("staleLibrary", old.join(", "))), el("button", { onclick: () => { $("stale").hidden = true; rescan(); } }, t("reread")));
  }

  // ---- dropping

  const withFiles = (e) => e.dataTransfer?.types.includes("Files");
  let depth = 0;

  function wireDrop() {
    document.addEventListener("dragenter", (e) => {
      if (!withFiles(e)) return;
      e.preventDefault();
      if (page.blocked()) return;
      depth++;
      $("drop").hidden = false;
    });
    document.addEventListener("dragover", (e) => {
      if (!withFiles(e)) return;
      e.preventDefault();
      e.dataTransfer.dropEffect = page.blocked() ? "none" : "copy";
    });
    document.addEventListener("dragleave", (e) => {
      if (withFiles(e) && depth && --depth <= 0) endDrop();
    });
    document.addEventListener("drop", (e) => {
      if (!withFiles(e)) return;
      e.preventDefault();
      endDrop();
      if (page.blocked()) return;
      const files = [], errors = [];
      for (const i of e.dataTransfer.items) {
        if (i.kind !== "file") continue;
        const f = i.getAsFile();
        if (i.webkitGetAsEntry?.()?.isDirectory) errors.push({ name: f?.name ?? "", why: t("noFolders") });
        else if (f) files.push(f);
      }
      addFiles(files, errors);
    });
  }

  function endDrop() {
    depth = 0;
    $("drop").hidden = true;
  }

  function start() {
    $("add").addEventListener("click", () => close() || open());
    $("add-close").addEventListener("click", close);
    $("change-main").addEventListener("click", changeMain);
    $("choose-files").addEventListener("click", () => $("files").click());
    $("files").addEventListener("change", () => {
      const files = [...$("files").files];
      $("files").value = "";
      if (files.length) addFiles(files);
    });
    $("select-new").addEventListener("click", () => {
      for (const i of items) if (isNew(i)) selected.add(i.id);
      drawDownloads();
    });
    $("add-selected").addEventListener("click", addSelected);
    $("rescan").addEventListener("click", rescan);
    $("cancel").addEventListener("click", cancel);
    $("summary-close").addEventListener("click", closeSummary);
    wireDrop();
    drawStale();
    poll();
  }

  return { start, close, drawStale };
}
