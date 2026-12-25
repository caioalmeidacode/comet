"use strict";

const qs = new URLSearchParams(location.search);
const TOKEN = qs.get("t") || sessionStorage.getItem("comet_t") || "";
sessionStorage.setItem("comet_t", TOKEN);
if (qs.has("t")) history.replaceState(null, "", "/");

async function api(method, path, body, raw) {
  const opt = { method, headers: { "X-Comet": TOKEN } };
  if (raw) { opt.body = body; Object.assign(opt.headers, raw); }
  else if (body !== undefined) { opt.body = JSON.stringify(body); opt.headers["Content-Type"] = "application/json"; }
  const r = await fetch(path, opt);
  let data = null;
  try { data = await r.json(); } catch { }
  if (!r.ok) throw new Error((data && data.error) || `Error ${r.status}`);
  return data;
}

const $ = (s, el = document) => el.querySelector(s);
const $$ = (s, el = document) => [...el.querySelectorAll(s)];
const esc = s => String(s ?? "").replace(/[&<>"']/g, c => ({ "&": "&amp;", "<": "&lt;", ">": "&gt;", '"': "&quot;", "'": "&#39;" }[c]));
const media = id => `/media/${encodeURIComponent(id)}?t=${encodeURIComponent(TOKEN)}`;

const S = {
  st: null,
  view: localStorage.getItem("comet_view") || "record",
  filter: "all",
  jobs: {},
};

const VIEWS = {};
function view(name, def) { VIEWS[name] = def; }

const MODES = [
  [["video", "Video"], ["gif", "GIF"], ["shot", "Print"]],
  [["download", "Download"], ["optimize", "Optimize"], ["cut", "Cut"], ["audio", "Sound"]],
  [["library", "Contact sheet"], ["settings", "Setup"]],
];
const DITHER = [[0, "Sharp"], [0.55, "Balanced"], [0.85, "Gradients"]];
const QUALITY = [[0.06, "Light"], [0.12, "Standard"], [0.22, "High"]];
const KIND = { capture: "GIF", video: "Video", optimized: "Optimized", png: "Print", shot: "Print", edited: "Edited", audio: "Sound", download: "Download" };
const ACCEPT = {
  optimize: "image/gif,image/png,image/jpeg,.gif,.png,.jpg,.jpeg",
  video: "video/*,.mp4,.mov,.m4v,.mkv,.avi,.wmv,.webm",
  audio: "audio/*,video/*,.mp3,.wav,.m4a,.aac,.flac,.wma,.ogg,.opus,.mp4,.mov,.mkv",
};

function toast(text, kind = "info", ms = 3800) {
  const el = document.createElement("div");
  el.className = "toast " + kind;
  el.innerHTML = `${esc(text)}`;
  $("#toasts").appendChild(el);
  setTimeout(() => { el.classList.add("out"); setTimeout(() => el.remove(), 260); }, ms);
}

async function act(fn, ok) {
  try { const r = await fn(); if (ok) toast(ok); return r; } catch (e) { toast(e.message, "error", 6000); return null; }
}

function nf(v, d = 0) { return new Intl.NumberFormat("en-US", { minimumFractionDigits: d, maximumFractionDigits: d }).format(v); }
function bytes(b) {
  if (b == null) return "—";
  if (b >= 1048576) return `${nf(b / 1048576, b >= 104857600 ? 0 : 1)} MB`;
  if (b >= 1024) return `${nf(b / 1024)} KB`;
  return `${b} B`;
}
function secs(ms) { return ms >= 60000 ? `${Math.floor(ms / 60000)}:${String(Math.floor(ms / 1000) % 60).padStart(2, "0")}` : `${nf(ms / 1000, 1)} s`; }
function clock(ms) { const s = Math.floor(ms / 1000); return `${String(Math.floor(s / 60)).padStart(2, "0")}:${String(s % 60).padStart(2, "0")}`; }
function stamp(ms) { const t = Math.max(0, ms) / 1000; return `${Math.floor(t / 60)}:${(t % 60).toFixed(2).padStart(5, "0")}`; }

function seg(name, options, value) {
  return `<div class="seg" data-seg="${name}">${options.map(([v, l]) =>
    `<button data-v="${esc(v)}" class="${String(v) === String(value) ? "on" : ""}">${l}</button>`).join("")}</div>`;
}
function bindSeg(root, name, fn) {
  const s = $(`[data-seg="${name}"]`, root);
  if (!s) return;
  s.onclick = e => {
    const b = e.target.closest("button"); if (!b) return;
    $$("button", s).forEach(x => x.classList.toggle("on", x === b));
    fn(b.dataset.v);
  };
}
async function saveSettings(patch) {
  const r = await act(() => api("POST", "/api/settings", { ...S.st.settings, ...patch }));
  if (r) S.st = r;
  return r;
}

function preview(it) {
  $(".lightbox")?.remove();
  const lb = document.createElement("div");
  lb.className = "lightbox";
  const t = it.type || "image", stored = itemById(it.id);
  const acts = [];
  if (t === "gif" || t === "image") acts.push(["optimize", "Optimize"]);
  if (t === "video") acts.push(["cut", "Cut"]);
  if (t === "audio" || t === "video") acts.push(["audio", "Edit sound"]);
  if (stored) acts.push(["copy", "Copy"], ["reveal", "Show in folder"], ["delete", "Delete"]);
  lb.innerHTML = `<div class="shown">${t === "video" ? `<video src="${media(it.id)}" controls autoplay></video>` : t === "audio" ? `<audio src="${media(it.id)}" controls autoplay></audio>` : `<img src="${media(it.id)}" alt="">`}</div>
    <div class="slate"><b>${esc(it.name)}</b><span class="mono">${facts(it)}</span><span class="grow"></span>${acts.map(([a, l]) => `<button class="btn" data-act="${a}">${l}</button>`).join("")}<button class="btn icon" data-close title="Close">${svg("x")}</button></div>`;
  const onKey = e => { if (e.key === "Escape") close(); };
  const close = () => { lb.remove(); removeEventListener("keydown", onKey); };
  addEventListener("keydown", onKey);
  lb.onclick = e => {
    const b = e.target.closest("[data-act]");
    if (b) { itemAction(b.dataset.act, it.id, b).then(done => done && close()); return; }
    if (e.target === lb || e.target.classList.contains("shown") || e.target.closest("[data-close]")) close();
  };
  document.body.appendChild(lb);
}

function facts(it) {
  return [it.width && `${it.width}×${it.height}`, it.duration && secs(it.duration), bytes(it.bytes)].filter(Boolean).join("  ");
}

function pickFiles(accept, multiple, fn) {
  const input = document.createElement("input");
  input.type = "file"; input.accept = accept; input.multiple = multiple;
  input.onchange = () => fn([...input.files]);
  input.click();
}

function dropZone(el, accept, multiple, fn) {
  if (!el) return;
  el.onclick = () => pickFiles(accept, multiple, fn);
  el.ondragover = e => { e.preventDefault(); el.classList.add("over"); };
  el.ondragleave = () => el.classList.remove("over");
  el.ondrop = e => { e.preventDefault(); el.classList.remove("over"); const fs = [...e.dataTransfer.files]; fn(multiple ? fs : fs.slice(0, 1)); };
}

async function upload(file) {
  return api("POST", "/api/upload", file, { "X-Name": encodeURIComponent(file.name).replace(/%20/g, " "), "Content-Type": "application/octet-stream" });
}

function modeOn(m) {
  if (m === "video" || m === "gif") return S.view === "record" && (S.st.settings.format === "gif") === (m === "gif");
  return S.view === m;
}

function renderModes() {
  const pending = Object.values(S.jobs).filter(j => !j.done);
  const count = m => pending.filter(j => m === "download" ? j.kind === "download" : m === "optimize" && (j.kind === "gif" || j.kind === "image")).length;
  $("#modes").innerHTML = MODES.map(g => `<div>${g.map(([m, l]) => `<button data-mode="${m}" class="${modeOn(m) ? "on" : ""}">${l}${count(m) ? `<i>${count(m)}</i>` : ""}</button>`).join("")}</div>`).join("");
}

async function setMode(m) {
  if (m === "video" || m === "gif") {
    const format = m === "gif" ? "gif" : "mp4";
    if (S.st.settings.format !== format) await saveSettings({ format });
    go("record");
  } else go(m);
}

function go(v, keepScroll) {
  S.view = VIEWS[v] ? v : "record";
  localStorage.setItem("comet_view", S.view);
  render(keepScroll);
}

function render(keepScroll) {
  if (!S.st) return;
  if (!VIEWS[S.view]) S.view = "record";
  renderModes();
  renderFilm();
  const main = $("#main");
  const old = $(".view", main);
  const scroll = keepScroll && old ? old.scrollTop : 0;
  const d = VIEWS[S.view];
  if (S.rendered && S.rendered !== S.view) VIEWS[S.rendered]?.leave?.();
  S.rendered = S.view;
  main.innerHTML = `<div class="view ${S.view}">${d.html()}</div>`;
  $(".view", main).scrollTop = scroll;
  d.bind();
}

function thumb(it) {
  if (it.type === "video") return `<video src="${media(it.id)}#t=0.1" muted preload="metadata" playsinline loop></video>`;
  if (it.type === "audio") return svg("wave");
  return `<img loading="lazy" src="${media(it.id)}" alt="">`;
}

const usable = it => VIEWS[S.view]?.takes?.(it) ?? true;

function frameHTML(it, n) {
  return `<button class="frame ${usable(it) ? "" : "dim"}" data-id="${esc(it.id)}" title="${esc(it.name)}\n${facts(it)}"><span class="shot-img">${thumb(it)}</span><span class="edge"><b>${n}</b>${KIND[it.kind] || it.kind}<span>${it.duration ? secs(it.duration) : bytes(it.bytes)}</span></span></button>`;
}

function renderFilm() {
  const lib = S.st.library, film = $("#film");
  const sig = JSON.stringify([S.view, lib.map(i => [i.id, i.bytes])]);
  if (film.dataset.sig === sig) return;
  const x = film.scrollLeft;
  film.dataset.sig = sig;
  film.innerHTML = lib.length ? lib.slice(0, 60).map((it, i) => frameHTML(it, lib.length - i)).join("") : `<p>The film is empty. Everything you record, print, download or edit shows up here.</p>`;
  film.scrollLeft = x;
  bindFrames(film);
}

function bindFrames(root) {
  $$(".frame", root).forEach(f => {
    const v = $("video", f);
    if (v) { f.onmouseenter = () => v.play().catch(() => { }); f.onmouseleave = () => v.pause(); }
    f.onclick = () => {
      const it = itemById(f.dataset.id);
      if (!it) return;
      const d = VIEWS[S.view];
      if (d.takes && root.id === "film" && d.takes(it)) d.take(it); else preview(it);
    };
  });
}

function itemById(id) { return S.st.library.find(i => i.id === id); }

async function itemAction(a, id, btn) {
  if (a === "copy") { act(() => api("POST", `/api/items/${id}/copy`), "Copied. Paste it anywhere with Ctrl+V."); return false; }
  if (a === "reveal") { act(() => api("POST", `/api/items/${id}/reveal`)); return false; }
  if (a === "optimize") { Opt.add([id]); go("optimize"); return true; }
  if (a === "cut") { VideoEd.open(id); return true; }
  if (a === "audio") { AudioEd.open(id); return true; }
  if (a === "delete") {
    if (!btn.classList.contains("armed")) {
      btn.classList.add("armed"); btn.textContent = "Delete the file?";
      setTimeout(() => { btn.classList.remove("armed"); btn.textContent = "Delete"; }, 2500);
      return false;
    }
    const r = await act(() => api("DELETE", `/api/items/${id}`));
    if (r) { S.st = r; render(true); }
    return !!r;
  }
  return false;
}

function stageText(j) {
  if (j.done) return j.error ? (j.error === "canceled" ? "Canceled" : j.error) : "Done";
  if (j.stage === "download") return `Downloading  ${Math.round(j.progress * 100)}%`;
  return ({ queued: "Waiting", start: "Starting…", setup: "Preparing the downloader…", probe: "Reaching the site…", convert: "Converting…", load: "Reading…", search: "Looking for the best balance…", decode: "Reading the video…" }[j.stage]) || `Writing  ${Math.round(j.progress * 100)}%`;
}

const progress = (v, unknown) => `<div class="progress ${unknown ? "unknown" : ""}"><i style="--v:${v}"></i></div>`;
const working = text => `<div class="phase"><span class="dot live"></span>${text}</div>`;

function jobRow(j) {
  const it = j.item;
  const saved = it && j.before ? Math.max(0, 100 - it.bytes / j.before * 100) : 0;
  const right = !j.done ? `<button class="btn sm" data-cancel="${j.id}">Cancel</button>`
    : it ? `<span class="mono">${j.before ? `${bytes(j.before)} → ` : ""}${bytes(it.bytes)}</span><b class="${j.fits ? "" : "over"}">${j.fits ? (saved >= 1 ? `${nf(saved)}% smaller` : "Done") : "Above the limit"}</b>` : "";
  return `<div class="job ${j.done && j.error ? "err" : ""}" data-job="${j.id}">
    <div class="jh"><span class="jn">${esc((it && it.name) || j.name || "file")}</span><span class="grow"></span>${right}</div>
    ${!j.done ? `<div class="phase"><span class="st">${esc(stageText(j))}</span></div>${progress(j.progress, ["search", "queued", "setup", "probe", "convert"].includes(j.stage))}` : ""}
    ${j.done && j.error ? `<div class="jerr">${esc(stageText(j))}</div>` : ""}
    ${j.note ? `<div class="hint">${esc(j.note)}</div>` : ""}
    ${it ? `<div class="row"><button class="btn sm" data-res="view" data-item="${it.id}">Open</button><button class="btn sm" data-res="copy" data-item="${it.id}">Copy</button><button class="btn sm" data-res="reveal" data-item="${it.id}">Show in folder</button></div>` : ""}
  </div>`;
}

function bindJobs(root) {
  $$("[data-cancel]", root).forEach(b => b.onclick = () => api("POST", `/api/jobs/${b.dataset.cancel}/cancel`).catch(() => { }));
  $$("[data-res]", root).forEach(b => b.onclick = () => {
    const id = b.dataset.item, it = itemById(id) || Object.values(S.jobs).map(j => j.item).find(x => x && x.id === id);
    if (b.dataset.res === "view") { if (it) preview(it); return; }
    itemAction(b.dataset.res, id, b);
  });
}

function onJob(j) {
  const prev = S.jobs[j.id];
  S.jobs[j.id] = j;
  const el = $(`[data-job="${j.id}"]`);
  if (el && prev && prev.done === j.done && prev.stage === j.stage) {
    const bar = $(".progress i", el); if (bar) bar.style.setProperty("--v", j.progress);
    const st = $(".st", el); if (st) st.textContent = stageText(j);
    return;
  }
  if (el) { el.outerHTML = jobRow(j); bindJobs($("#main")); }
  VIEWS[S.view].onJob?.(j, prev);
  if (!prev || prev.done !== j.done) renderModes();
}

function captureText() {
  const c = S.st.capture, gif = c.format === "gif";
  return {
    idle: ["Standby", ""],
    picking: ["Framing", "Choose what to record"],
    ready: ["Framed", `${c.width} × ${c.height}. Start from the bar on the screen.`],
    recording: ["Rec", `${clock(c.elapsed)}${gif ? `  ${c.frames} frames` : c.audio ? "  with sound" : ""}`],
    paused: ["Paused", clock(c.elapsed)],
    encoding: ["Writing", gif ? `${Math.round(c.progress * 100)}%` : "Finishing the video"],
  }[c.phase] || ["Standby", ""];
}

function captureBlock() {
  const c = S.st.capture, [state, detail] = captureText();
  return `<div id="cap-state" class="${c.phase}"><b>${state}</b><span class="mono">${esc(detail)}</span>${c.phase === "encoding" && c.format === "gif" ? progress(c.progress) : ""}</div>`;
}

const param = (label, control, hint) => `<div class="param" ${hint ? `title="${esc(hint)}"` : ""}><span>${label}</span>${control}</div>`;
const onOff = (id, on) => `<div class="seg toggle" id="${id}" data-on="${on ? 1 : 0}"><button class="${on ? "" : "on"}">Off</button><button class="${on ? "on" : ""}">On</button></div>`;
function bindOnOff(id, fn) {
  const el = $("#" + id);
  if (!el) return;
  const [off, on] = $$("button", el);
  const set = v => { off.classList.toggle("on", !v); on.classList.toggle("on", v); fn(v); };
  off.onclick = () => set(false);
  on.onclick = () => set(true);
}

const keysHTML = combo => combo.split("+").map(k => `<kbd>${esc(k)}</kbd>`).join("");

view("record", {
  html() {
    const s = S.st.settings, busy = S.st.capture.phase !== "idle", gif = s.format === "gif";
    const params = gif ? [
      param("Frames per second", seg("fps", [[15, "15"], [20, "20"], [30, "30"], [50, "50"]], Math.min(s.fps, 50))),
      param("Size", seg("scale", [[100, "100%"], [75, "75%"], [50, "50%"]], s.scale)),
      param("Colors", seg("dither", DITHER, s.dither)),
      param("Longest take", seg("max", [[30, "30 s"], [60, "1 min"], [120, "2 min"], [300, "5 min"]], s.maxSeconds)),
    ] : [
      param("Frames per second", seg("fps", [[24, "24"], [30, "30"], [60, "60"]], s.fps)),
      param("Quality", seg("vq", QUALITY, s.videoQuality)),
      param("Computer sound", onOff("sys", s.systemAudio), "Everything the computer plays: game, video, call."),
      param("Microphone", onOff("mic", s.microphone), "The default Windows microphone, mixed with the computer sound."),
    ];
    params.push(param("Self-timer", seg("delay", [[0, "Off"], [3, "3 s"], [5, "5 s"], [10, "10 s"]], s.delay)), param("Cursor", onOff("cursor", s.cursor)));
    return `<div class="finder">
      <div class="glass">
        <i class="c tl"></i><i class="c tr"></i><i class="c bl"></i><i class="c br"></i><i class="cross"></i>
        ${captureBlock()}
        <div class="hud mono">${gif ? "GIF" : "MP4"}  ${gif ? Math.min(s.fps, 50) : s.fps} fps</div>
        <p>${gif ? "Frame a region, a window or a screen. One palette serves the whole animation." : "Frame a region, a window or a whole screen."} The frame and the bar stay out of the take.</p>
      </div>
      <div class="grip">
        <button id="rec" class="shutter ${busy ? "busy" : ""}" ${busy ? "disabled" : ""} aria-label="New take"></button>
        <div class="kb">${keysHTML(S.st.hotkey)}</div><span>again to stop</span>
      </div>
      <div class="params">${params.join("")}</div>
    </div>`;
  },
  bind() {
    $("#rec").onclick = () => act(() => api("POST", "/api/capture"));
    const save = (name, key) => bindSeg(document, name, v => saveSettings({ [key]: +v }).then(() => render(true)));
    save("fps", "fps"); save("scale", "scale"); save("dither", "dither"); save("max", "maxSeconds"); save("vq", "videoQuality"); save("delay", "delay");
    bindOnOff("cursor", v => saveSettings({ cursor: v }));
    bindOnOff("sys", v => saveSettings({ systemAudio: v }));
    bindOnOff("mic", v => saveSettings({ microphone: v }));
  },
});

view("shot", {
  html() {
    const s = S.st.settings;
    return `<div class="finder">
      <div class="glass prints">
        <button class="target" data-shot=""><i class="d region"><u></u></i><b>Region</b><span>Drag, or click a window or a screen</span><span class="kb"><kbd>PrtSc</kbd></span></button>
        <div class="target"><i class="d window"><u></u></i><b>Active window</b><span>Only by the keyboard</span><span class="kb"><kbd>Alt</kbd><kbd>PrtSc</kbd></span></div>
        <button class="target" data-shot="screen"><i class="d screens"><u></u><u></u></i><b>All screens</b><span>Every monitor in one picture</span><span class="kb"><kbd>Ctrl</kbd><kbd>PrtSc</kbd></span></button>
      </div>
      <div class="grip">
        <button id="rec" class="shutter still" aria-label="Print a region"></button>
        <div class="kb"><kbd>PrtSc</kbd></div><span>freezes the screen</span>
      </div>
      <div class="params">
        ${param("Take over PrtSc", onOff("pk", s.printKey), "Comet answers the key while it is open, even in the tray.")}
        ${param("Copy to clipboard", onOff("pc", s.shotClipboard), "Paste with Ctrl+V.")}
        ${param("Save the file", onOff("ps", s.shotSave), "A PNG in the output folder, named by date and time.")}
        <div class="param wide"><span>If the Windows Snipping Tool still opens too, turn off the Print Screen option in the Windows keyboard settings.</span><button class="btn sm" id="ps-settings">Open that setting</button></div>
      </div>
    </div>`;
  },
  bind() {
    $$("[data-shot]").forEach(b => b.onclick = () => act(() => api("POST", "/api/shot", { mode: b.dataset.shot })));
    $("#rec").onclick = () => act(() => api("POST", "/api/shot", { mode: "" }));
    bindOnOff("pk", v => saveSettings({ printKey: v }));
    bindOnOff("pc", v => saveSettings({ shotClipboard: v }));
    bindOnOff("ps", v => saveSettings({ shotSave: v }));
    $("#ps-settings").onclick = () => act(() => api("POST", "/api/system/printscreen"));
  },
});

view("library", {
  html() {
    const lib = S.st.library, total = lib.reduce((a, i) => a + i.bytes, 0);
    const list = S.filter === "all" ? lib : lib.filter(i => i.type === S.filter);
    return `<div class="bar">${seg("filter", [["all", "All"], ["video", "Videos"], ["gif", "GIFs"], ["image", "Pictures"], ["audio", "Sounds"]], S.filter)}<span class="grow"></span><span class="mono">${lib.length} ${lib.length === 1 ? "file" : "files"}, ${bytes(total)}</span><button class="btn" id="open-folder">Open folder</button></div>
      <div class="sheet">${list.map(it => frameHTML(it, lib.length - lib.indexOf(it))).join("") || `<p class="none">Nothing of this kind yet.</p>`}</div>`;
  },
  bind() {
    bindSeg(document, "filter", v => { S.filter = v; render(true); });
    $("#open-folder").onclick = () => act(() => api("POST", "/api/folder/open"));
    bindFrames($(".sheet"));
  },
});

const setting = (label, hint, control) => `<div class="setting"><div><b>${label}</b>${hint ? `<span>${hint}</span>` : ""}</div>${control}</div>`;
const number = (id, value, step) => `<input class="input num" id="${id}" type="number" min="0" step="${step}" value="${value}">`;

view("settings", {
  html() {
    const s = S.st.settings;
    return `<div class="setup">
      <section><h2>Output folder</h2>
        <p class="path mono">${esc(s.outputDir)}</p>
        <div class="row"><button class="btn" id="choose">Change</button><button class="btn" id="open-folder">Open</button></div>
        <h2>Files</h2>
        ${setting("Sound", "MP3 plays everywhere, M4A is smaller, WAV loses nothing", seg("d-afmt", [["mp3", "MP3"], ["m4a", "M4A"], ["wav", "WAV"]], s.audioFormat))}
        ${setting("Longest video take", "", seg("d-vmin", [[15, "15 min"], [60, "1 h"], [180, "3 h"]], s.videoMinutes))}
      </section>
      <section><h2>Optimize starts with</h2>
        ${setting("GIF, largest file", "MB; 0 for no limit", number("d-mb", s.optimizeMB, 0.5))}
        ${setting("GIF, longest side", "pixels; 0 keeps the size", number("d-px", s.optimizePx, 10))}
        ${setting("Picture, largest file", "MB; 0 only recompresses", number("d-imb", s.imageMB, 0.1))}
        ${setting("Picture, longest side", "pixels; 0 keeps the size", number("d-ipx", s.imagePx, 10))}
        ${setting("Picture format", "", seg("d-ifmt", [["", "Same"], ["png", "PNG"], ["jpeg", "JPEG"]], s.imageFormat))}
        ${setting("Colors", "", seg("d-dither", DITHER, s.optimizeDither))}
      </section>
      <section><h2>Keys</h2>
        <p class="hint">They work with the window closed, while Comet is in the tray.</p>
        <dl class="keys">
          <dt>${keysHTML(S.st.hotkey)}</dt><dd>New take; while recording, stop and save</dd>
          <dt><kbd>PrtSc</kbd></dt><dd>Print a region, window or screen</dd>
          <dt><kbd>Alt</kbd><kbd>PrtSc</kbd></dt><dd>Print the active window</dd>
          <dt><kbd>Ctrl</kbd><kbd>PrtSc</kbd></dt><dd>Print every screen</dd>
          <dt><kbd>Esc</kbd></dt><dd>Cancel the framing or close the bar</dd>
          <dt><kbd>Enter</kbd></dt><dd>Start or stop, with the bar in focus</dd>
          <dt><kbd>Space</kbd></dt><dd>Play and pause in Cut and Sound</dd>
        </dl>
      </section>
    </div>`;
  },
  bind() {
    $("#choose").onclick = async () => { const r = await act(() => api("POST", "/api/folder/choose")); if (r) { S.st = r; render(true); } };
    $("#open-folder").onclick = () => act(() => api("POST", "/api/folder/open"));
    const reset = () => { Opt.resetLimits(); };
    $("#d-mb").onchange = e => saveSettings({ optimizeMB: +e.target.value || 0 }).then(reset);
    $("#d-px").onchange = e => saveSettings({ optimizePx: Math.round(+e.target.value || 0) }).then(reset);
    $("#d-imb").onchange = e => saveSettings({ imageMB: +e.target.value || 0 }).then(reset);
    $("#d-ipx").onchange = e => saveSettings({ imagePx: Math.round(+e.target.value || 0) }).then(reset);
    bindSeg(document, "d-ifmt", v => saveSettings({ imageFormat: v }).then(reset));
    bindSeg(document, "d-dither", v => saveSettings({ optimizeDither: +v }).then(reset));
    bindSeg(document, "d-afmt", v => saveSettings({ audioFormat: v }));
    bindSeg(document, "d-vmin", v => saveSettings({ videoMinutes: +v }));
  },
});

function onCapture(c) {
  const was = S.st.capture.phase;
  S.st.capture = c;
  if (S.view !== "record") return;
  if ((was === "idle") !== (c.phase === "idle")) { render(true); return; }
  const el = $("#cap-state");
  if (el) el.outerHTML = captureBlock();
}

function connect() {
  const es = new EventSource("/api/events?t=" + encodeURIComponent(TOKEN));
  es.onmessage = e => {
    const ev = JSON.parse(e.data);
    if (ev.type === "state") {
      S.st = ev.data;
      S.jobs = {};
      (ev.data.jobs || []).forEach(j => S.jobs[j.id] = j);
      render();
    } else if (ev.type === "library") {
      const fresh = ev.data.length > (S.st.library || []).length;
      S.st.library = ev.data;
      if (S.view === "library") render(true); else renderFilm();
      const top = ev.data[0];
      if (fresh && top && (top.kind === "capture" || top.kind === "video")) toast(`${top.name} saved, ${bytes(top.bytes)}`);
    } else if (ev.type === "capture") onCapture(ev.data);
    else if (ev.type === "job") onJob(ev.data);
    else if (ev.type === "setup") Dl.onSetup(ev.data);
    else if (ev.type === "jobs") { S.jobs = {}; ev.data.forEach(j => S.jobs[j.id] = j); render(true); }
  };
}

window.addEventListener("DOMContentLoaded", () => {
  Comet.attach($("#logo"), { line: 1.1, scale: 1.3 });
  $("#modes").onclick = e => { const b = e.target.closest("[data-mode]"); if (b) setMode(b.dataset.mode); };
  $("#film").addEventListener("wheel", e => { if (!e.deltaX) { $("#film").scrollLeft += e.deltaY; e.preventDefault(); } }, { passive: false });
  connect();
});
