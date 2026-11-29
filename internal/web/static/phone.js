// Sending a book to the phone: the window with the QR code.
import { formatSize, minutesLeft } from "./logic.js";

const POLL = 1000;
const MISSES = 3; // failed polls in a row that mean findbooks is gone

// setupPhone wires the window. page is what it needs from the rest of the page.
export function setupPhone(page) {
  const { api, t, $ } = page;
  const box = $("phone");
  const post = (path, body, signal) => api(path, { method: "POST", headers: { "Content-Type": "application/json" }, body: JSON.stringify(body), signal });
  let book = null; // {fileKey, title}
  let id = ""; // of the share shown or asked for
  let request = null; // in progress
  let timer = 0;
  let missed = 0;
  let live = false; // the address shown can be used

  // ids are made here: a share can be closed before findbooks has answered.
  const newID = () => [...crypto.getRandomValues(new Uint8Array(16))].map((b) => b.toString(16).padStart(2, "0")).join("");

  const states = {
    waiting: () => t("phoneWaiting"),
    opened: () => t("phoneOpened"),
    done: () => t("phoneDone"),
    broken: () => t("phoneBroken"),
    nonet: () => t("phoneNoNet"),
    nolisten: () => t("phoneNoListen"),
    closed: () => t("phoneClosed"),
  };

  function note(message, bad) {
    $("phone-note").textContent = message;
    $("phone-note").className = bad ? "problem" : "muted";
  }

  function setState(message, name) {
    const focused = document.activeElement;
    if ($("phone-state").textContent !== message) $("phone-state").textContent = message;
    $("phone-state").className = name;
    live = ["waiting", "opened", "done", "broken"].includes(name);
    $("phone-code").hidden = !live;
    $("phone-minutes").hidden = !live;
    $("phone-new").hidden = live || name === "busy";
    $("phone-copy").disabled = !live && name !== "nonet" && name !== "nolisten";
    // what is hidden or disabled now must not take the keyboard along
    if (box.contains(focused) && (focused.disabled || !focused.checkVisibility())) $("phone-close").focus();
  }

  function drawState({ state, left }) {
    setState(states[state](), state);
    $("phone-minutes").textContent = t("phoneMinutes", minutesLeft(left));
  }

  // forget ends the share that was shown or asked for.
  function forget() {
    request?.abort();
    request = null;
    clearTimeout(timer);
    if (id) post("/api/share/close", { id }).catch(() => {}); // it ends by itself too
    id = "";
  }

  // share makes a new address; change is what the user chose.
  async function share(change = {}) {
    request?.abort();
    clearTimeout(timer);
    const before = id;
    const mine = (id = newID());
    request = new AbortController();
    missed = 0;
    note("", false);
    setState(t("phonePreparing"), "busy");
    // the old address must die even if the new one fails to appear
    if (before) post("/api/share/close", { id: before }).catch(() => {});
    let s;
    try {
      s = await post("/api/share", { id: mine, key: book.fileKey, ...change }, request.signal);
    } catch (err) {
      if (mine === id) failed(err);
      return;
    }
    if (mine !== id) return;
    request = null;
    $("phone-file").textContent = `${s.name} · ${formatSize(s.size, page.lang())}`;
    $("phone-zip-line").hidden = !s.fb2;
    $("phone-zip").checked = s.zip;
    $("phone-address").textContent = s.url;
    if (s.url) $("phone-qr").src = "/api/share/qr?id=" + mine;
    else $("phone-qr").removeAttribute("src");
    const networks = $("phone-network");
    $("phone-network-line").hidden = s.addresses.length < 2;
    if (document.activeElement !== networks || networks.options.length !== s.addresses.length)
      networks.replaceChildren(...s.addresses.map((a) => page.el("option", { value: a }, a)));
    networks.value = s.address;
    drawState(s);
    timer = setTimeout(poll, POLL, mine);
  }

  function failed(err) {
    if (err.name === "AbortError") return;
    request = null;
    setState(err.shown || "findbooks: " + t("stopped"), "failed");
    if (err.status === 409) page.offline();
  }

  async function poll(mine) {
    if (mine !== id) return;
    let s;
    try {
      s = await api("/api/share?" + new URLSearchParams({ id: mine }));
    } catch (err) {
      if (mine !== id) return;
      if (err.shown || ++missed >= MISSES) failed(err);
      else timer = setTimeout(poll, POLL, mine);
      return;
    }
    if (mine !== id) return;
    missed = 0;
    drawState(s);
    if (s.state !== "closed") timer = setTimeout(poll, POLL, mine);
  }

  // chosen is the network the user sees, if it may be asked for again.
  const chosen = () => (live && !$("phone-network-line").hidden ? { address: $("phone-network").value } : {});

  async function copyFile() {
    const mine = id;
    note("", false);
    try {
      await post("/api/share/copy", { id: mine });
      if (mine === id) note(t("phoneFileCopied"), false);
    } catch (err) {
      if (mine === id) note(err.shown || "findbooks: " + t("stopped"), true);
    }
  }

  async function copyAddress() {
    try {
      await navigator.clipboard.writeText($("phone-address").textContent);
      note(t("phoneAddressCopied"), false);
    } catch {
      note(t("phoneNoClipboard"), true);
    }
  }

  function open(of) {
    if (box.open) return;
    book = of;
    $("phone-title").textContent = of.title;
    $("phone-file").textContent = "";
    $("phone-zip-line").hidden = $("phone-network-line").hidden = true;
    box.showModal();
    $("phone-close").focus();
    share();
  }

  function close() {
    if (box.open) box.close();
    ended();
  }

  function ended() {
    if (!book) return;
    forget();
    book = null;
    $("phone-qr").removeAttribute("src");
    $("phone-address").textContent = "";
    page.closed();
  }

  // Chrome fires "close" with the next frame, which a hidden tab does not draw
  box.addEventListener("close", () => box.open || ended());
  box.addEventListener("cancel", (e) => {
    e.preventDefault();
    close();
  });
  $("phone-close").addEventListener("click", close);
  $("phone-new").addEventListener("click", () => share());
  $("phone-zip").addEventListener("change", () => share({ ...chosen(), zip: $("phone-zip").checked }));
  $("phone-network").addEventListener("change", () => share({ address: $("phone-network").value }));
  $("phone-copy").addEventListener("click", copyFile);
  $("phone-copy-address").addEventListener("click", copyAddress);
  // JSON, not text: otherwise the browser sends "Origin: null" and findbooks refuses
  window.addEventListener("pagehide", () => {
    if (id) navigator.sendBeacon("/api/share/close", new Blob([JSON.stringify({ id })], { type: "application/json" }));
  });

  return {
    open,
    close,
    isOpen: () => box.open,
    // bookShown: the page shows this book now.
    bookShown(entry) {
      if (book && !entry?.files.some((f) => f.key === book.fileKey)) close();
    },
  };
}
