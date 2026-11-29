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
  let running = ""; // id of the job the progress strip shows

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

  function drawMain(m) {
    $("main-dir").textContent = m.dir;
    problem(m.problem);
  }

  function problem(text) {
    $("main-problem").textContent = text || "";
    $("main-problem").hidden = !text;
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
      ({ items, hidden, checking } = d);
      listError = d.error;
      drawDownloads();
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
    $("add-selected").disabled = !selected.size;
    $("select-new").disabled = !items.some(isNew);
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

  async function addFiles(files, errors = []) {
    files = [...files];
    const ids = new Array(files.length);
    const skipped = [];
    let next = 0, done = 0;
    const note = () => {
      if (files.length) showProgress(t("uploading", String(done), String(files.length)), "");
    };
    note();
    const worker = async () => {
      while (next < files.length) {
        const n = next++, f = files[n];
        try {
          if (f.size > MAX_SIZE) throw { shown: t("fileTooBig") };
          const u = await api("/api/upload?" + new URLSearchParams({ name: f.name }), { method: "POST", body: f });
          if (u.skipped) skipped.push({ name: f.name, why: t("copyMark", u.copy.format.toUpperCase(), u.copy.library) });
          else ids[n] = u.id;
        } catch (err) {
          errors.push({ name: f.name, why: err.shown || t("unreachable") });
        }
        done++;
        note();
      }
    };
    await Promise.all(Array.from({ length: AT_ONCE }, worker));
    await addAll(ids.filter(Boolean), [], skipped, errors);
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
    hideProgress();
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

  function showProgress(text, id) {
    running = id;
    $("progress-text").textContent = text;
    $("cancel").hidden = !id;
    $("progress").hidden = false;
  }

  function hideProgress() {
    running = "";
    $("progress").hidden = true;
  }

  function showSummary(lines) {
    $("summary-text").replaceChildren(...lines.map((l) => el("p", {}, l)));
    $("summary").hidden = !lines.length;
  }

  // poll follows the jobs of the server while there are any.
  async function poll() {
    if (polling) return;
    polling = true;
    let shown = "";
    try {
      for (;;) {
        const s = await api("/api/status");
        if (shown && s.job?.id !== shown) await page.changed();
        shown = s.job?.id ?? "";
        if (s.job) showJob(s.job);
        else if (running) hideProgress();
        if (!s.job && !s.queued) return;
        await sleep(POLL);
      }
    } catch {
      // the "stopped" strip already says it
    } finally {
      polling = false;
    }
  }

  function showJob(j) {
    let text = t("jobWaiting");
    if (j.kind === "add" && j.total) text = t("addingJob", String(Math.min(j.done + 1, j.total)), String(j.total), j.what);
    if (j.kind === "scan" && j.what) text = t("scanningJob", j.what, String(j.done), String(j.total));
    showProgress(text, j.id);
  }

  async function rescan() {
    showSummary([]);
    try {
      const { id } = await post("/api/rescan", {});
      poll();
      const last = await finished(id);
      const sum = (k) => String((last.result ?? []).reduce((n, l) => n + l[k], 0));
      showSummary([last.error || t("scanDone", sum("added"), sum("updated"), sum("removed"))]);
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
      depth++;
      $("drop").hidden = false;
    });
    document.addEventListener("dragover", (e) => {
      if (!withFiles(e)) return;
      e.preventDefault();
      e.dataTransfer.dropEffect = "copy";
    });
    document.addEventListener("dragleave", (e) => {
      if (withFiles(e) && --depth <= 0) endDrop();
    });
    document.addEventListener("drop", (e) => {
      if (!withFiles(e)) return;
      e.preventDefault();
      endDrop();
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
    $("cancel").addEventListener("click", () => post("/api/cancel", { id: running }).catch(() => {}));
    $("summary-close").addEventListener("click", () => showSummary([]));
    wireDrop();
    drawStale();
    poll();
  }

  return { start, close, drawStale };
}
