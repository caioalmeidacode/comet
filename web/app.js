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
  view: localStorage.getItem("comet_place") || "capture",
  filter: "all",
  jobs: {},
};

const VIEWS = {};
function view(name, def) { VIEWS[name] = def; }

const PLACES = [["capture", "Capture"], ["edit", "Edit"], ["download", "Download"], ["files", "Files"]];
const EDITORS = {
  cut: { title: "Cut a video", text: "Trim the ends, take parts out of the middle, crop the picture, turn it into a GIF.", kinds: "an MP4, MOV, MKV, AVI or WMV", accept: "video", type: ["video"] },
  audio: { title: "Edit sound", text: "Censor a word, cut, fade and level a song, a podcast or the sound of a video.", kinds: "an MP3, WAV, M4A, FLAC, WMA or a video", accept: "audio", type: ["audio", "video"] },
  optimize: { title: "Optimize GIFs and pictures", text: "Fit a size limit and keep them looking as good as they can. Takes many at once.", kinds: "GIFs, PNGs or JPEGs", accept: "optimize", type: ["gif", "image"] },
};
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
  el.textContent = text;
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
    <div class="slate"><b>${esc(it.name)}</b><span>${facts(it)}</span><span class="grow"></span>${acts.map(([a, l]) => `<button class="btn" data-act="${a}">${l}</button>`).join("")}<button class="btn icon" data-close title="Close">${svg("x")}</button></div>`;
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
  return [it.width && `${it.width}×${it.height}`, it.duration && secs(it.duration), bytes(it.bytes)].filter(Boolean).join(", ");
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

const pendingJobs = kinds => Object.values(S.jobs).filter(j => !j.done && kinds.includes(j.kind)).length;

const HINTS = {
  cut: [["Space", "Play"], ["[", "Start here"], ["]", "End here"], ["Del", "Remove selection"]],
  audio: [["Space", "Play"], ["Ctrl+Z", "Undo"], ["Ctrl+Y", "Redo"]],
};

function renderHead() {
  const head = $("#bar"), ed = EDITORS[S.view];
  if (ed) {
    const d = VIEWS[S.view].open();
    head.className = "in-tool";
    head.innerHTML = `<button class="back" data-go="edit">${svg("back")}Edit</button><h1>${ed.title}</h1>${d ? `<p><b>${esc(d.name)}</b>${d.facts}</p>` : ""}<span class="hatch"></span>${d ? d.actions : ""}`;
    VIEWS[S.view].bindHead?.(head);
  } else {
    const count = { edit: pendingJobs(["gif", "image", "video", "audio"]), download: pendingJobs(["download"]) };
    if (!$("#logo")) {
      head.className = "";
      head.innerHTML = `<div class="mark"><canvas id="logo"></canvas><b>Comet</b></div><nav id="nav"></nav><div class="bar-end"><button class="btn" id="to-settings" data-go="settings">Settings</button></div>`;
      Comet.attach($("#logo"), { line: 1.1, scale: 1.3 });
    }
    $("#nav").innerHTML = PLACES.map(([v, l]) => `<button data-go="${v}" ${S.view === v ? `aria-current="page"` : ""}>${l}${count[v] ? `<i>${count[v]}</i>` : ""}</button>`).join("");
    $("#to-settings").setAttribute("aria-pressed", String(S.view === "settings"));
  }
  $$("[data-go]", head).forEach(b => b.onclick = () => go(b.dataset.go));
  const lib = S.st.library, keys = ed ? (VIEWS[S.view].open() && HINTS[S.view]) || [] : [[S.st.hotkey, `Record ${S.st.settings.format === "gif" ? "a GIF" : "a video"}`], ["PrtSc", "Print"]];
  $("#hints").innerHTML = `<span>${lib.length} ${lib.length === 1 ? "file" : "files"}, ${bytes(lib.reduce((a, i) => a + i.bytes, 0))}</span>${keys.map(([k, t]) => `<div>${keysHTML(k)}${t}</div>`).join("")}`;
}

function go(v, keepScroll) {
  S.view = VIEWS[v] ? v : "capture";
  localStorage.setItem("comet_place", EDITORS[S.view] ? "edit" : S.view);
  render(keepScroll);
}

function render(keepScroll) {
  if (!S.st) return;
  if (!VIEWS[S.view]) S.view = "capture";
  if (S.rendered && S.rendered !== S.view) { VIEWS[S.rendered]?.leave?.(); closeSheet(); }
  S.rendered = S.view;
  renderHead();
  const main = $("#main");
  const old = $(".view", main);
  const scroll = keepScroll && old ? old.scrollTop : 0;
  const d = VIEWS[S.view];
  main.innerHTML = `<div class="view ${S.view}">${d.html()}</div>`;
  $(".view", main).scrollTop = scroll;
  d.bind();
}

function thumb(it) {
  if (it.type === "video") return `<video src="${media(it.id)}#t=0.1" muted preload="metadata" playsinline loop></video>`;
  if (it.type === "audio") return svg("wave");
  return `<img loading="lazy" src="${media(it.id)}" alt="">`;
}

function fileHTML(it) {
  const name = it.name.replace(/^Comet (?=\d)/, "").replace(/\.[^.]+$/, "");
  return `<button class="file" data-id="${esc(it.id)}" title="${esc(it.name)}\n${facts(it)}"><span class="pic">${thumb(it)}</span><b>${esc(name)}</b><span>${KIND[it.kind] || it.kind}, ${it.duration ? secs(it.duration) : bytes(it.bytes)}</span></button>`;
}

function bindFiles(root, fn) {
  $$(".file", root).forEach(f => {
    const v = $("video", f);
    if (v) { f.onmouseenter = () => v.play().catch(() => { }); f.onmouseleave = () => v.pause(); }
    f.onclick = () => { const it = itemById(f.dataset.id); if (it) fn(it); };
  });
}

function itemById(id) { return S.st.library.find(i => i.id === id); }

async function itemAction(a, id, btn) {
  if (a === "copy") { act(() => api("POST", `/api/items/${id}/copy`), "Copied. Paste it anywhere with Ctrl+V."); return false; }
  if (a === "reveal") { act(() => api("POST", `/api/items/${id}/reveal`)); return false; }
  if (a === "optimize") { go("optimize"); Opt.add([id]); return true; }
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
  if (j.stage === "download") return `Downloading, ${Math.round(j.progress * 100)}%`;
  return ({ queued: "Waiting", start: "Starting…", setup: "Preparing the downloader…", probe: "Reaching the site…", convert: "Converting…", load: "Reading…", search: "Looking for the best balance…", decode: "Reading the video…" }[j.stage]) || `Saving, ${Math.round(j.progress * 100)}%`;
}

const progress = (v, unknown) => `<div class="meter ${unknown ? "indet" : ""}"><i style="--v:${v}"></i></div>`;
const working = text => `<div class="phase"><span class="dot live"></span>${text}</div>`;

function jobRow(j) {
  const it = j.item;
  const saved = it && j.before ? Math.max(0, 100 - it.bytes / j.before * 100) : 0;
  const right = !j.done ? `<button class="btn sm" data-cancel="${j.id}">Cancel</button>`
    : it ? `<span>${j.before && (j.kind === "gif" || j.kind === "image") ? `${bytes(j.before)} to ` : ""}${bytes(it.bytes)}</span><b class="${j.fits ? "" : "over"}">${j.fits ? (saved >= 1 ? `${nf(saved)}% smaller` : "Done") : "Above the limit"}</b>` : "";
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
    const bar = $(".meter i", el); if (bar) bar.style.setProperty("--v", j.progress);
    const st = $(".st", el); if (st) st.textContent = stageText(j);
    return;
  }
  if (el) { el.outerHTML = jobRow(j); bindJobs(document); }
  VIEWS[S.view].onJob?.(j, prev);
  if (!EDITORS[S.view] && (!prev || prev.done !== j.done)) renderHead();
}

function captureText() {
  const c = S.st.capture, gif = c.format === "gif";
  return {
    picking: ["Choose what to record", "Drag an area, or click a window or a screen"],
    ready: ["Ready", `${c.width} × ${c.height}. Start from the bar on the screen`],
    recording: ["Recording", `${clock(c.elapsed)}${gif ? `, ${c.frames} frames` : c.audio ? ", with sound" : ""}`],
    paused: ["Paused", clock(c.elapsed)],
    encoding: ["Saving", gif ? `${Math.round(c.progress * 100)}%` : "Finishing the video"],
  }[c.phase] || ["Working", ""];
}

function captureBlock() {
  const [state, detail] = captureText();
  return `<div class="state ${S.st.capture.phase}" id="cap-state"><b>${state}</b><span>${esc(detail)}</span></div>`;
}

const row = (label, control, hint) => `<div class="opt"><div><b>${label}</b>${hint ? `<span>${hint}</span>` : ""}</div>${control}</div>`;
const onOff = (id, on, label) => `<button class="switch" id="${id}" role="switch" aria-checked="${!!on}" aria-label="${esc(label)}"><i></i></button>`;
function bindOnOff(id, fn) {
  const el = $("#" + id);
  if (el) el.onclick = () => { const v = el.getAttribute("aria-checked") !== "true"; el.setAttribute("aria-checked", String(v)); fn(v); };
}
const keysHTML = combo => `<span class="kb">${combo.split("+").map(k => `<kbd>${esc(k)}</kbd>`).join("")}</span>`;

const DRAWING = {
  mp4: `<svg class="drawing" viewBox="0 0 200 120" aria-hidden="true"><path class="thick" d="M12 34V12h26M162 12h26v22M188 86v22h-26M38 108H12V86"/><circle class="solid" cx="100" cy="60" r="21"/></svg>`,
  gif: `<svg class="drawing" viewBox="0 0 200 120" aria-hidden="true"><rect x="64" y="10" width="124" height="74" class="faint"/><rect x="42" y="22" width="124" height="74" class="mid"/><rect x="20" y="34" width="124" height="74" class="front"/><path class="solid" d="M70 53v36l31-18z"/></svg>`,
  shot: `<svg class="drawing" viewBox="0 0 200 120" aria-hidden="true"><rect x="12" y="12" width="176" height="96" class="faint"/><rect x="44" y="32" width="92" height="54" class="dash"/><path class="solid" d="M130 78v29l7-7 5 11 6-3-5-10h10z"/></svg>`,
};

function machine(format) {
  const s = S.st.settings, c = S.st.capture, gif = format === "gif", busy = c.phase !== "idle", mine = busy && (c.format || s.format) === format;
  const opts = gif ? [
    row("Frames per second", seg("gfps", [[15, "15"], [20, "20"], [30, "30"], [50, "50"]], s.gifFps)),
    row("Size", seg("scale", [[100, "Full"], [75, "75%"], [50, "50%"]], s.scale)),
    row("Colors", seg("dither", DITHER, s.dither)),
    row("Stops after", seg("max", [[30, "30 s"], [60, "1 min"], [120, "2 min"], [300, "5 min"]], s.maxSeconds)),
  ] : [
    row("Frames per second", seg("fps", [[24, "24"], [30, "30"], [60, "60"]], s.fps)),
    row("Quality", seg("vq", QUALITY, s.videoQuality)),
    row("Stops after", seg("vmin", [[15, "15 min"], [60, "1 h"], [180, "3 h"]], s.videoMinutes)),
    row("Computer sound", onOff("sys", s.systemAudio, "Computer sound")),
    row("Microphone", onOff("mic", s.microphone, "Microphone")),
  ];
  return `<section class="machine ${mine ? "live" : ""}">
    ${DRAWING[format]}
    <h2>${gif ? "GIF" : "Video"}</h2><p>${gif ? "A short, silent loop that plays anywhere." : "An area, a window or a whole screen, with sound."}</p>
    ${mine ? captureBlock() : `<button class="play" data-start="${format}" ${busy ? "disabled" : ""}>${svg("rec")}Record</button>`}
    <div class="short">${s.format === format ? `${keysHTML(S.st.hotkey)}starts and stops` : `<button class="link" data-hot="${format}">Use the shortcut for ${gif ? "GIFs" : "videos"}</button>`}</div>
    <div class="opts">${opts.join("")}</div>
  </section>`;
}

view("capture", {
  html() {
    const s = S.st.settings;
    return `<div class="machines">${machine("mp4")}${machine("gif")}
      <section class="machine">
        ${DRAWING.shot}
        <h2>Print</h2><p>A picture of the screen, frozen while you choose.</p>
        <button class="play" data-shot="">${svg("shot")}Print</button>
        <div class="short" id="print-short">${s.printKey ? `${keysHTML("PrtSc")}does the same` : "The PrtSc key is off"}</div>
        <div class="opts">
          <button class="opt" data-shot="screen"><div><b>Print every screen</b></div>${keysHTML("Ctrl+PrtSc")}</button>
          ${row("Print the active window", keysHTML("Alt+PrtSc"))}
          ${row("Copy it", onOff("pc", s.shotClipboard, "Copy to the clipboard"))}
          ${row("Save a file", onOff("ps", s.shotSave, "Save a file"))}
          ${row("Answer the PrtSc key", onOff("pk", s.printKey, "Answer the Print Screen key"), `<button class="link" id="ps-settings">Windows answers it too?</button>`)}
        </div>
      </section></div>
      <div class="both"><b>Video and GIF</b><span class="hatch"></span>${row("Wait before choosing", seg("delay", [[0, "No"], [3, "3 s"], [5, "5 s"], [10, "10 s"]], s.delay))}${row("Show the cursor", onOff("cursor", s.cursor, "Show the cursor"))}</div>`;
  },
  bind() {
    $$("[data-start]").forEach(b => b.onclick = async () => {
      if (S.st.settings.format !== b.dataset.start && !await saveSettings({ format: b.dataset.start })) return;
      act(() => api("POST", "/api/capture"));
    });
    $$("[data-hot]").forEach(b => b.onclick = () => saveSettings({ format: b.dataset.hot }).then(() => render(true)));
    $$("[data-shot]").forEach(b => b.onclick = () => act(() => api("POST", "/api/shot", { mode: b.dataset.shot })));
    for (const [name, key] of [["fps", "fps"], ["gfps", "gifFps"], ["scale", "scale"], ["dither", "dither"], ["max", "maxSeconds"], ["vmin", "videoMinutes"], ["vq", "videoQuality"], ["delay", "delay"]]) bindSeg(document, name, v => saveSettings({ [key]: +v }));
    for (const [id, key] of [["cursor", "cursor"], ["sys", "systemAudio"], ["mic", "microphone"], ["pk", "printKey"], ["pc", "shotClipboard"], ["ps", "shotSave"]]) bindOnOff(id, v => saveSettings({ [key]: v }).then(() => { if (id === "pk") render(true); }));
    $("#ps-settings").onclick = () => { toast("Turn off the Print Screen option on the Windows page that opens."); act(() => api("POST", "/api/system/printscreen")); };
  },
});

const TOOL = { cut: () => VideoEd, audio: () => AudioEd, optimize: () => Opt };

view("edit", {
  html() {
    return Object.entries(EDITORS).map(([id, e]) => {
      const open = VIEWS[id].open(), list = S.st.library.filter(i => e.type.includes(i.type)).slice(0, 12);
      return `<section class="tool" data-tool="${id}">
        <div class="about"><h2>${e.title}</h2><p>${e.text}</p>
          <div class="btns">${open ? `<button class="btn primary" data-resume title="${esc(open.name)}">Continue</button>` : ""}<button class="btn ${open ? "" : "primary"}" data-choose>Choose ${id === "optimize" ? "files" : "a file"}</button></div></div>
        <div class="recent">${list.map(fileHTML).join("") || `<p>Drop ${e.kinds} here. What you capture and download shows up here too.</p>`}</div>
      </section>`;
    }).join("");
  },
  bind() {
    $$("[data-tool]").forEach(el => {
      const id = el.dataset.tool, many = id === "optimize";
      const files = fs => { if (fs.length) { go(id); TOOL[id]().upload(fs); } };
      $("[data-choose]", el).onclick = () => pickFiles(ACCEPT[EDITORS[id].accept], many, files);
      const resume = $("[data-resume]", el);
      if (resume) resume.onclick = () => go(id);
      el.ondragover = ev => { ev.preventDefault(); el.classList.add("over"); };
      el.ondragleave = ev => { if (!el.contains(ev.relatedTarget)) el.classList.remove("over"); };
      el.ondrop = ev => { ev.preventDefault(); el.classList.remove("over"); const fs = [...ev.dataTransfer.files]; files(many ? fs : fs.slice(0, 1)); };
      bindFiles(el, it => { if (many) { go(id); Opt.add([it.id]); } else TOOL[id]().open(it.id); });
      const strip = $(".recent", el);
      strip.onwheel = ev => { if (!ev.deltaX && strip.scrollWidth > strip.clientWidth) { strip.scrollLeft += ev.deltaY; ev.preventDefault(); } };
    });
  },
});

view("files", {
  html() {
    const lib = S.st.library, total = lib.reduce((a, i) => a + i.bytes, 0);
    const list = S.filter === "all" ? lib : lib.filter(i => i.type === S.filter);
    if (!lib.length) return `<div class="blank"><h2>No files yet</h2><p>Everything you record, print, download or export is kept here.</p><button class="btn primary" id="first">Capture something</button></div>`;
    return `<div class="bar">${seg("filter", [["all", "All"], ["video", "Videos"], ["gif", "GIFs"], ["image", "Pictures"], ["audio", "Sounds"]], S.filter)}<span class="grow"></span><span class="soft">${lib.length} ${lib.length === 1 ? "file" : "files"}, ${bytes(total)}</span><button class="btn" id="open-folder">Open folder</button></div>
      <div class="grid">${list.map(fileHTML).join("") || `<p class="soft">Nothing of this kind yet.</p>`}</div>`;
  },
  bind() {
    bindSeg(document, "filter", v => { S.filter = v; render(); });
    const folder = $("#open-folder"), first = $("#first");
    if (folder) folder.onclick = () => act(() => api("POST", "/api/folder/open"));
    if (first) first.onclick = () => go("capture");
    bindFiles($("#main"), preview);
  },
});

view("settings", {
  html() {
    const keys = [[S.st.hotkey, `Record ${S.st.settings.format === "gif" ? "a GIF" : "a video"}; again to stop and save`], ["PrtSc", "Print an area, a window or a screen"], ["Alt+PrtSc", "Print the active window"], ["Ctrl+PrtSc", "Print every screen"], ["Esc", "Cancel the choice or close the recording bar"], ["Enter", "Start or stop, with the recording bar in focus"], ["Space", "Play and pause while cutting or editing sound"]];
    return `<section class="panel"><h2>Where files go</h2><p class="path">${esc(S.st.settings.outputDir)}</p>
        <div class="btns"><button class="btn" id="choose">Change folder</button><button class="btn" id="open-folder">Open folder</button></div></section>
      <section class="panel"><h2>Shortcuts</h2><p>The first four also work with the window closed, while Comet is in the tray.</p>
        <dl>${keys.map(([k, t]) => `<dt>${keysHTML(k)}</dt><dd>${t}</dd>`).join("")}</dl></section>`;
  },
  bind() {
    $("#choose").onclick = async () => { const r = await act(() => api("POST", "/api/folder/choose")); if (r) { S.st = r; render(true); } };
    $("#open-folder").onclick = () => act(() => api("POST", "/api/folder/open"));
  },
});

function sheet(title, html, bind) {
  closeSheet();
  const el = document.createElement("div");
  el.id = "sheet";
  el.innerHTML = `<div class="sheet" role="dialog" aria-label="${esc(title)}"><div class="modal-head"><h2>${title}</h2><button class="btn icon" data-close title="Close">${svg("x")}</button></div><div class="sheet-body"></div></div>`;
  const body = $(".sheet-body", el);
  el.draw = () => { body.innerHTML = html(); bind(body, el.draw); bindJobs(body); };
  el.onmousedown = e => { if (e.target === el) closeSheet(); };
  el.keys = e => { e.stopPropagation(); if (e.key === "Escape") closeSheet(); };
  addEventListener("keydown", el.keys, true);
  $("#bar").inert = $("#main").inert = true;
  $("[data-close]", el).onclick = closeSheet;
  document.body.appendChild(el);
  el.draw();
  ($(".btn.primary", body) || $("[data-close]", el)).focus();
}
function closeSheet() {
  const el = $("#sheet");
  if (!el) return;
  removeEventListener("keydown", el.keys, true);
  $("#bar").inert = $("#main").inert = false;
  el.remove();
}

function onCapture(c) {
  const was = S.st.capture;
  S.st.capture = c;
  if (S.view !== "capture") return;
  if ((was.phase === "idle") !== (c.phase === "idle") || was.format !== c.format) { render(true); return; }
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
      if (S.view === "files" || S.view === "edit") render(true);
      const top = ev.data[0];
      if (fresh && top && (top.kind === "capture" || top.kind === "video")) toast(`${top.name} saved, ${bytes(top.bytes)}`);
    } else if (ev.type === "capture") onCapture(ev.data);
    else if (ev.type === "job") onJob(ev.data);
    else if (ev.type === "setup") Dl.onSetup(ev.data);
    else if (ev.type === "jobs") { S.jobs = {}; ev.data.forEach(j => S.jobs[j.id] = j); render(true); }
  };
}

window.addEventListener("DOMContentLoaded", () => {
  connect();
});
