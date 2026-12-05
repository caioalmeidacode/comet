"use strict";

const qs = new URLSearchParams(location.search);
const TOKEN = qs.get("t") || sessionStorage.getItem("pe_t") || "";
sessionStorage.setItem("pe_t", TOKEN);
if (qs.has("t")) history.replaceState(null, "", "/");

async function api(method, path, body, raw) {
  const opt = { method, headers: { "X-Comet": TOKEN } };
  if (raw) { opt.body = body; Object.assign(opt.headers, raw); }
  else if (body !== undefined) { opt.body = JSON.stringify(body); opt.headers["Content-Type"] = "application/json"; }
  const r = await fetch(path, opt);
  let data = null;
  try { data = await r.json(); } catch { }
  if (!r.ok) throw new Error((data && data.error) || `Erro ${r.status}`);
  return data;
}

const $ = (s, el = document) => el.querySelector(s);
const $$ = (s, el = document) => [...el.querySelectorAll(s)];
const esc = s => String(s ?? "").replace(/[&<>"']/g, c => ({ "&": "&amp;", "<": "&lt;", ">": "&gt;", '"': "&quot;", "'": "&#39;" }[c]));
const media = id => `/media/${encodeURIComponent(id)}?t=${encodeURIComponent(TOKEN)}`;

const S = {
  st: null,
  view: localStorage.getItem("pe_view") || "record",
  filter: "all",
  jobs: {},
};

const VIEWS = {};
const ORDER = ["record", "shot", "download", "optimize", "video", "audio", "library", "settings"];
function view(name, def) { VIEWS[name] = def; }

const DITHER = [[0, "Nítido"], [0.55, "Equilibrado"], [0.85, "Degradês"]];
const KIND = { capture: "GIF", video: "Vídeo", optimized: "Otimizado", png: "Print", shot: "Print", edited: "Editado", audio: "Áudio", download: "Baixado" };
const ACCEPT = {
  optimize: "image/gif,image/png,image/jpeg,.gif,.png,.jpg,.jpeg",
  video: "video/*,.mp4,.mov,.m4v,.mkv,.avi,.wmv,.webm",
  audio: "audio/*,video/*,.mp3,.wav,.m4a,.aac,.flac,.wma,.ogg,.opus,.mp4,.mov,.mkv",
};

function toast(text, kind = "info", ms = 3800) {
  const el = document.createElement("div");
  el.className = "toast " + kind;
  el.innerHTML = `${svg(kind === "error" ? "alert" : "check")}<div>${esc(text)}</div>`;
  $("#toasts").appendChild(el);
  setTimeout(() => { el.classList.add("out"); setTimeout(() => el.remove(), 260); }, ms);
}

async function act(fn, ok) {
  try { const r = await fn(); if (ok) toast(ok); return r; } catch (e) { toast(e.message, "error", 6000); return null; }
}

function nf(v, d = 0) { return new Intl.NumberFormat("pt-BR", { minimumFractionDigits: d, maximumFractionDigits: d }).format(v); }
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
  return `<div class="seg" data-seg="${name}"><span class="pill"></span>${options.map(([v, l]) =>
    `<button data-v="${esc(v)}" class="${String(v) === String(value) ? "on" : ""}">${l}</button>`).join("")}</div>`;
}
function placePills(root = document) {
  requestAnimationFrame(() => $$(".seg", root).forEach(s => {
    const on = $("button.on", s), pill = $(".pill", s);
    if (!pill) return;
    if (!on) { pill.style.width = "0px"; return; }
    pill.style.left = on.offsetLeft + "px"; pill.style.width = on.offsetWidth + "px";
  }));
}
function bindSeg(root, name, fn) {
  const s = $(`[data-seg="${name}"]`, root);
  if (!s) return;
  s.onclick = e => {
    const b = e.target.closest("button"); if (!b) return;
    $$("button", s).forEach(x => x.classList.toggle("on", x === b));
    placePills(s.parentElement);
    fn(b.dataset.v);
  };
}
function sw(id, on) { return `<button class="switch ${on ? "on" : ""}" id="${id}"></button>`; }
function bindSwitch(id, fn) {
  const el = $("#" + id);
  if (el) el.onclick = () => { el.classList.toggle("on"); fn(el.classList.contains("on")); };
}

async function saveSettings(patch) {
  const r = await act(() => api("POST", "/api/settings", { ...S.st.settings, ...patch }));
  if (r) S.st = r;
  return r;
}

function lightbox(it) {
  const lb = document.createElement("div");
  lb.className = "lightbox";
  const t = it.type || "image";
  lb.innerHTML = t === "video" ? `<video src="${media(it.id)}" controls autoplay></video>` : t === "audio" ? `<audio src="${media(it.id)}" controls autoplay></audio>` : `<img src="${media(it.id)}" alt="">`;
  lb.onclick = e => { if (e.target === lb) lb.remove(); };
  document.body.appendChild(lb);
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

function renderSidebar() {
  const sb = $("#sidebar");
  if (!$(".brand", sb)) {
    sb.innerHTML = `
      <div class="brand"><canvas id="logo"></canvas><div class="word">Comet</div></div>
      <nav class="nav" id="nav"></nav>
      <div class="side-status" id="side-status"></div>`;
    Comet.attach($("#logo"), { line: 1.1, scale: 1.3 });
  }
  $("#nav").innerHTML = ORDER.filter(v => VIEWS[v]).map(v => {
    const d = VIEWS[v];
    const n = d.count ? d.count() : 0;
    return `${d.gap ? `<div class="nav-label">${d.gap}</div>` : ""}<button class="nav-item ${S.view === v ? "active" : ""}" data-nav="${v}">${svg(d.icon)}<span>${d.label}</span>${n ? `<span class="cnt">${n}</span>` : ""}</button>`;
  }).join("");
  $$("#nav [data-nav]").forEach(b => b.onclick = () => go(b.dataset.nav));
  const total = S.st.library.reduce((a, i) => a + i.bytes, 0);
  const busy = Object.values(S.jobs).filter(j => !j.done).length;
  $("#side-status").innerHTML = `<div class="row"><span>Gravar</span><b>${esc(S.st.hotkey)}</b></div><div class="row"><span>Print</span><b>${S.st.settings.printKey ? "PrtSc" : "—"}</b></div><div class="row"><span>Arquivos</span><b>${S.st.library.length} · ${bytes(total)}</b></div>${busy ? `<div class="row"><span>Na fila</span><b>${busy}</b></div>` : ""}`;
}

function go(v, keepScroll) {
  S.view = VIEWS[v] ? v : "record";
  localStorage.setItem("pe_view", S.view);
  render(keepScroll);
}

function render(keepScroll) {
  if (!S.st) return;
  if (!VIEWS[S.view]) S.view = "record";
  renderSidebar();
  const main = $("#main");
  const old = $(".view", main);
  const scroll = keepScroll && old ? old.scrollTop : 0;
  const d = VIEWS[S.view];
  if (S.rendered && S.rendered !== S.view) VIEWS[S.rendered]?.leave?.();
  S.rendered = S.view;
  main.innerHTML = `<div class="view ${keepScroll ? "" : "enter"} ${d.wide ? "wide" : ""}">${d.html()}</div>`;
  $(".view", main).scrollTop = scroll;
  d.bind();
  bindCards(main);
  placePills(main);
  $$("canvas[data-comet]", main).forEach(c => Comet.attach(c, { speed: 0.7 }));
}

function emptyHTML(title, text) {
  return `<div class="empty"><canvas data-comet></canvas><h3>${esc(title)}</h3><p>${text}</p></div>`;
}

function thumb(it) {
  if (it.type === "video") return `<video src="${media(it.id)}#t=0.1" muted preload="metadata" playsinline loop></video><span class="play">${svg("play")}</span>`;
  if (it.type === "audio") return `<div class="aud">${svg("music")}</div>`;
  return `<img loading="lazy" src="${media(it.id)}" alt="">`;
}

function card(it, i) {
  const solid = it.kind === "optimized" || it.kind === "edited";
  const acts = [];
  if (it.type === "gif" || it.type === "image") acts.push(["optimize", "wand", "Otimizar"]);
  if (it.type === "video") acts.push(["video", "scissors", "Editar vídeo"]);
  if (it.type === "audio" || it.type === "video") acts.push(["audio", "wave", "Editar áudio"]);
  acts.push(["copy", "copy", "Copiar"], ["reveal", "folder", "Mostrar na pasta"], ["delete", "trash", "Apagar"]);
  return `<div class="gif" style="--i:${i}" data-id="${esc(it.id)}" data-type="${it.type}">
    <div class="thumb" data-zoom>${thumb(it)}</div>
    <span class="badge ${solid ? "solid" : ""}">${KIND[it.kind] || it.kind}</span>
    <div class="acts">${acts.map(([a, ic, t]) => `<button data-act="${a}" title="${t}">${svg(ic)}</button>`).join("")}</div>
    <div class="meta"><div class="nm ${solid && it.kind === "optimized" ? "mono" : ""}">${esc(it.name)}</div>
      <div class="info">${it.width ? `<span>${it.width}×${it.height}</span>` : ""}${it.duration ? `<span>${secs(it.duration)}</span>` : ""}<span>${bytes(it.bytes)}</span></div></div>
  </div>`;
}

function itemById(id) { return S.st.library.find(i => i.id === id); }

async function itemAction(a, id, btn) {
  const it = itemById(id);
  if (a === "copy") act(() => api("POST", `/api/items/${id}/copy`), "Copiado. Cole onde quiser com Ctrl+V.");
  if (a === "reveal") act(() => api("POST", `/api/items/${id}/reveal`));
  if (a === "optimize") { Opt.add([id]); go("optimize"); }
  if (a === "video") VideoEd.open(id);
  if (a === "audio") AudioEd.open(id);
  if (a === "view" && it) lightbox(it);
  if (a === "delete") {
    if (!btn.classList.contains("armed")) {
      btn.classList.add("armed"); btn.title = "Clique de novo para apagar";
      setTimeout(() => btn.classList.remove("armed"), 2500);
      return;
    }
    const r = await act(() => api("DELETE", `/api/items/${id}`));
    if (r) { S.st = r; render(true); }
  }
}

function bindCards(root) {
  $$(".gif[data-id]", root).forEach(c => {
    const id = c.dataset.id;
    $$("[data-act]", c).forEach(b => b.onclick = e => { e.stopPropagation(); itemAction(b.dataset.act, id, b); });
    const z = $("[data-zoom]", c);
    if (z) z.onclick = () => { const it = itemById(id); if (it) lightbox(it); };
    const v = $("video", c);
    if (v) { c.onmouseenter = () => v.play().catch(() => { }); c.onmouseleave = () => { v.pause(); }; }
  });
}

function stageText(j) {
  if (j.done) return j.error ? (j.error === "cancelado" ? "Cancelado" : j.error) : "Pronto";
  if (j.stage === "download") return `Baixando  ${Math.round(j.progress * 100)}%`;
  return ({ queued: "Na fila", start: "Começando…", setup: "Preparando o downloader…", probe: "Conectando ao site…", convert: "Convertendo…", load: "Lendo…", search: "Procurando o melhor equilíbrio…", decode: "Lendo o vídeo…" }[j.stage]) || `Gerando  ${Math.round(j.progress * 100)}%`;
}

function jobRow(j) {
  const it = j.item;
  const saved = it && j.before ? Math.max(0, 100 - it.bytes / j.before * 100) : 0;
  return `<div class="job ${j.done ? (j.error ? "err" : "ok") : "run"}" data-job="${j.id}">
    <div class="jh"><span class="jn">${esc(j.name || "arquivo")}</span><span class="grow"></span>
      ${!j.done ? `<button class="btn sm ghost" data-cancel="${j.id}">Cancelar</button>` : it ? `<span class="chip ${j.fits ? "solid" : ""}">${j.fits ? (saved >= 1 ? `${nf(saved)}% menor` : "Pronto") : "Acima do limite"}</span>` : ""}</div>
    ${!j.done ? `<div class="phase"><span class="dot live"></span><span class="st">${esc(stageText(j))}</span></div><div class="progress ${["search", "queued", "setup", "probe", "convert"].includes(j.stage) ? "indet" : ""}"><i style="--v:${j.progress}"></i></div>` : ""}
    ${j.done && j.error ? `<div class="jerr">${svg("alert")}${esc(stageText(j))}</div>` : ""}
    ${it ? `<div class="compare">${j.before ? `<div><span>Antes</span>${bytes(j.before)}</div>${svg("arrow")}` : ""}<div><span>${esc(it.name)}</span>${it.width ? `${it.width}×${it.height} · ` : ""}${bytes(it.bytes)}</div></div>
      ${j.note ? `<div class="note">${esc(j.note)}</div>` : ""}
      <div class="go-row"><button class="btn sm" data-res="copy" data-item="${it.id}">${svg("copy")}Copiar</button><button class="btn sm" data-res="reveal" data-item="${it.id}">${svg("folder")}Mostrar</button><button class="btn sm" data-res="view" data-item="${it.id}">${svg("external")}Ver</button></div>` : ""}
  </div>`;
}

function bindJobs(root) {
  $$("[data-cancel]", root).forEach(b => b.onclick = () => api("POST", `/api/jobs/${b.dataset.cancel}/cancel`).catch(() => { }));
  $$("[data-res]", root).forEach(b => b.onclick = () => {
    const id = b.dataset.item, it = itemById(id) || Object.values(S.jobs).map(j => j.item).find(x => x && x.id === id);
    if (b.dataset.res === "view") { if (it) lightbox(it); return; }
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
  if (j.done && (!prev || !prev.done)) renderSidebar();
}

function captureBlock() {
  const c = S.st.capture;
  const busy = c.phase !== "idle";
  const what = c.format === "gif" ? "GIF" : "vídeo";
  const text = {
    idle: "", picking: "Escolhendo a região…", ready: `Região de ${c.width} × ${c.height} pronta. Use a barra para gravar.`,
    recording: `Gravando ${what}  ${clock(c.elapsed)}${c.format === "gif" ? `  ·  ${c.frames} quadros` : c.audio ? "  ·  com som" : ""}`, paused: `Pausado  ${clock(c.elapsed)}`,
    encoding: c.format === "gif" ? `Gerando GIF  ${Math.round(c.progress * 100)}%` : "Finalizando o vídeo…",
  }[c.phase] || "";
  return `<div id="cap-state">${busy ? `<div class="phase"><span class="dot ${c.phase === "recording" ? "live" : ""}"></span>${esc(text)}</div>
    ${c.phase === "encoding" && c.format === "gif" ? `<div class="progress"><i style="--v:${c.progress}"></i></div>` : ""}` : ""}</div>`;
}

function recentGrid(filter, title, more, empty) {
  const recent = S.st.library.filter(filter);
  const list = recent.slice(0, 8);
  return `<div class="head2"><h3>${title}</h3>${recent.length > list.length ? `<button class="btn sm ghost" data-goto="${more}">Ver todos ${svg("arrow")}</button>` : ""}</div>
    ${list.length ? `<div class="gifs">${list.map(card).join("")}</div>` : emptyHTML(empty[0], empty[1])}`;
}

view("record", {
  label: "Gravar", icon: "record",
  html() {
    const s = S.st.settings, c = S.st.capture;
    const busy = c.phase !== "idle";
    const gif = s.format === "gif";
    const opts = gif ? `
      <div class="q" style="--i:1"><div class="ql">Quadros por segundo</div>${seg("fps", [[15, "15"], [20, "20"], [30, "30"], [50, "50"]], Math.min(s.fps, 50))}</div>
      <div class="q" style="--i:2"><div class="ql">Tamanho do GIF</div>${seg("scale", [[100, "100%"], [75, "75%"], [50, "50%"]], s.scale)}</div>
      <div class="q" style="--i:3"><div class="ql">Qualidade das cores</div>${seg("dither", DITHER, s.dither)}</div>
      <div class="q" style="--i:4"><div class="ql">Duração máxima</div>${seg("max", [[30, "30 s"], [60, "1 min"], [120, "2 min"], [300, "5 min"]], s.maxSeconds)}</div>` : `
      <div class="q" style="--i:1"><div class="ql">Quadros por segundo</div>${seg("fps", [[24, "24"], [30, "30"], [60, "60"]], s.fps)}</div>
      <div class="q" style="--i:2"><div class="ql">Qualidade</div>${seg("vq", [[0.06, "Leve"], [0.12, "Padrão"], [0.22, "Alta"]], s.videoQuality)}</div>
      <div class="q" style="--i:3"><div class="ql">Som do sistema ${sw("sys", s.systemAudio)}</div><div class="hint">Tudo que toca no computador: jogo, vídeo, chamada.</div></div>
      <div class="q" style="--i:4"><div class="ql">Microfone ${sw("mic", s.microphone)}</div><div class="hint">O microfone padrão do Windows, mixado com o som do sistema.</div></div>`;
    return `
    <div class="record">
      <button class="rec-btn ${busy ? "busy" : ""}" id="rec" ${busy ? "disabled" : ""} title="Nova gravação"><span class="core"></span></button>
      <div class="rec-info">
        <div class="row">${seg("format", [["mp4", `${svg("video")}Vídeo`], ["gif", `${svg("film")}GIF`]], s.format)}</div>
        <h2>${gif ? "Novo GIF" : "Novo vídeo"}</h2>
        <p>${gif ? "Escolha uma região, uma janela ou uma tela e grave um GIF leve, com uma paleta só para a animação inteira." : "Grave uma região, uma janela ou a tela inteira em MP4, com o som do computador e do microfone se quiser."} A borda e a barra nunca aparecem na gravação.</p>
        <div class="row"><span class="muted">Atalho global</span>${S.st.hotkey.split("+").map(k => `<kbd>${esc(k)}</kbd>`).join("")}<span class="muted">· aperte de novo para parar</span></div>
        ${captureBlock()}
      </div>
    </div>
    <div class="quick">
      ${opts}
      <div class="q" style="--i:5"><div class="ql">Atraso antes de escolher</div>${seg("delay", [[0, "Nenhum"], [3, "3 s"], [5, "5 s"], [10, "10 s"]], s.delay)}</div>
      <div class="q" style="--i:6"><div class="ql">Mostrar o cursor ${sw("cursor", s.cursor)}</div><div class="hint">O cursor real do Windows, com a forma certa (seta, texto, mão).</div></div>
    </div>
    ${recentGrid(i => i.type === "video" || i.type === "gif", "Recentes", "library", ["Nada gravado ainda", `Clique no botão branco ou aperte ${esc(S.st.hotkey)}.`])}`;
  },
  bind() {
    $("#rec").onclick = () => act(() => api("POST", "/api/capture"));
    bindSeg(document, "format", v => saveSettings({ format: v }).then(() => render(true)));
    bindSeg(document, "fps", v => saveSettings({ fps: +v }));
    bindSeg(document, "scale", v => saveSettings({ scale: +v }));
    bindSeg(document, "dither", v => saveSettings({ dither: +v }));
    bindSeg(document, "max", v => saveSettings({ maxSeconds: +v }));
    bindSeg(document, "vq", v => saveSettings({ videoQuality: +v }));
    bindSeg(document, "delay", v => saveSettings({ delay: +v }));
    bindSwitch("cursor", v => saveSettings({ cursor: v }));
    bindSwitch("sys", v => saveSettings({ systemAudio: v }));
    bindSwitch("mic", v => saveSettings({ microphone: v }));
    $$("[data-goto]").forEach(b => b.onclick = () => go(b.dataset.goto));
  },
});

view("shot", {
  label: "Print", icon: "camera",
  html() {
    const s = S.st.settings;
    return `
    <div class="page-head"><div><h1>Print</h1><div class="sub">Substitui o Print Screen do Windows: a tela congela, você escolhe a área e o print vai direto para a área de transferência e para a pasta.</div></div></div>
    <div class="shots">
      <button class="shot-btn" data-shot="">${svg("region")}<b>Região</b><span>arraste, ou clique numa janela ou tela</span><kbd>PrtSc</kbd></button>
      <button class="shot-btn" data-shot="screen">${svg("screen")}<b>Todas as telas</b><span>tudo que está em todos os monitores</span><kbd>Ctrl+PrtSc</kbd></button>
      <div class="shot-btn static">${svg("external")}<b>Janela ativa</b><span>a janela em foco, sem fundo</span><kbd>Alt+PrtSc</kbd></div>
    </div>
    <div class="quick">
      <div class="q" style="--i:0"><div class="ql">Usar a tecla Print Screen ${sw("pk", s.printKey)}</div><div class="hint">O Comet assume a tecla enquanto estiver aberto, mesmo na bandeja.</div></div>
      <div class="q" style="--i:1"><div class="ql">Copiar para a área de transferência ${sw("pc", s.shotClipboard)}</div><div class="hint">Cole com Ctrl+V no Discord, WhatsApp, Word ou onde quiser.</div></div>
      <div class="q" style="--i:2"><div class="ql">Salvar o arquivo ${sw("ps", s.shotSave)}</div><div class="hint">PNG na pasta dos arquivos, com data e hora no nome.</div></div>
    </div>
    <div class="callout">${svg("info")}<div>Se o Recorte do Windows ainda abrir junto, desligue <b>“Usar a tecla Print Screen para abrir a captura de tela”</b> nas configurações de teclado do Windows.</div><button class="btn sm" id="ps-settings">Abrir configuração</button></div>
    ${recentGrid(i => i.kind === "shot" || i.kind === "png", "Prints recentes", "library", ["Nenhum print ainda", "Aperte Print Screen ou clique em Região."])}`;
  },
  bind() {
    $$("[data-shot]").forEach(b => b.onclick = () => act(() => api("POST", "/api/shot", { mode: b.dataset.shot })));
    bindSwitch("pk", v => saveSettings({ printKey: v }).then(() => renderSidebar()));
    bindSwitch("pc", v => saveSettings({ shotClipboard: v }));
    bindSwitch("ps", v => saveSettings({ shotSave: v }));
    $("#ps-settings").onclick = () => act(() => api("POST", "/api/system/printscreen"));
    $$("[data-goto]").forEach(b => b.onclick = () => go(b.dataset.goto));
  },
});

view("library", {
  label: "Biblioteca", icon: "grid", gap: "Arquivos",
  count: () => S.st.library.length,
  html() {
    const lib = S.st.library;
    const list = S.filter === "all" ? lib : lib.filter(i => i.type === S.filter);
    return `
    <div class="page-head"><div><h1>Biblioteca</h1><div class="sub">Tudo que foi gravado, capturado, otimizado e editado. Passe o mouse num arquivo para copiar, abrir a pasta, editar ou apagar.</div></div>
      <button class="btn" id="open-folder">${svg("folder")}Abrir pasta</button></div>
    <div class="filters">${seg("filter", [["all", "Todos"], ["video", "Vídeos"], ["gif", "GIFs"], ["image", "Imagens"], ["audio", "Áudios"]], S.filter)}</div>
    ${list.length ? `<div class="gifs">${list.map(card).join("")}</div>` : emptyHTML("Nada por aqui", "Os arquivos aparecem aqui assim que você grava, captura ou edita.")}`;
  },
  bind() {
    bindSeg(document, "filter", v => { S.filter = v; render(true); });
    $("#open-folder").onclick = () => act(() => api("POST", "/api/folder/open"));
  },
});

view("settings", {
  label: "Ajustes", icon: "settings",
  html() {
    const s = S.st.settings;
    return `
    <div class="page-head"><div><h1>Ajustes</h1></div></div>
    <div class="sections">
      <div class="section" style="--i:0"><h3>${svg("folder")}Pasta dos arquivos</h3><div class="desc">Gravações, prints, arquivos otimizados e editados são salvos aqui.</div>
        <div class="path">${esc(s.outputDir)}</div>
        <div class="row"><button class="btn" id="choose">Alterar</button><button class="btn ghost" id="open-folder">${svg("external")}Abrir</button></div></div>
      <div class="section" style="--i:1"><h3>${svg("wand")}Padrões do Otimizar</h3><div class="desc">Valores que já vêm preenchidos no módulo Otimizar.</div>
        <div class="setting-row"><div><div class="sl">GIF · tamanho máximo (MB)</div><div class="sd">0 deixa sem limite</div></div><input class="input num" id="d-mb" type="number" min="0" step="0.5" value="${s.optimizeMB}"></div>
        <div class="setting-row"><div><div class="sl">GIF · lado máximo (px)</div><div class="sd">0 mantém as dimensões originais</div></div><input class="input num" id="d-px" type="number" min="0" step="10" value="${s.optimizePx}"></div>
        <div class="setting-row"><div><div class="sl">Imagem · tamanho máximo (MB)</div><div class="sd">0 só recomprime, sem limite</div></div><input class="input num" id="d-imb" type="number" min="0" step="0.1" value="${s.imageMB}"></div>
        <div class="setting-row"><div><div class="sl">Imagem · lado máximo (px)</div><div class="sd">0 mantém as dimensões originais</div></div><input class="input num" id="d-ipx" type="number" min="0" step="10" value="${s.imagePx}"></div>
        <div class="setting-row"><div><div class="sl">Imagem · formato</div></div>${seg("d-ifmt", [["", "Original"], ["png", "PNG"], ["jpeg", "JPEG"]], s.imageFormat)}</div>
        <div class="setting-row"><div><div class="sl">Cores</div></div>${seg("d-dither", DITHER, s.optimizeDither)}</div></div>
      <div class="section" style="--i:2"><h3>${svg("music")}Áudio</h3><div class="desc">Formato padrão ao exportar do editor de áudio.</div>
        <div class="setting-row"><div><div class="sl">Formato</div><div class="sd">MP3 toca em tudo; M4A é menor; WAV não perde nada</div></div>${seg("d-afmt", [["mp3", "MP3"], ["m4a", "M4A"], ["wav", "WAV"]], s.audioFormat)}</div>
        <div class="setting-row"><div><div class="sl">Vídeo · duração máxima da gravação</div></div>${seg("d-vmin", [[15, "15 min"], [60, "1 h"], [180, "3 h"]], s.videoMinutes)}</div></div>
      <div class="section" style="--i:3"><h3>${svg("record")}Atalhos</h3><div class="desc">Funcionam com o Comet fechado na bandeja.</div>
        <div class="keys">
          <div>${S.st.hotkey.split("+").map(k => `<kbd>${esc(k)}</kbd>`).join(" ")}</div><span>Nova gravação; durante a gravação, para e salva</span>
          <div><kbd>PrtSc</kbd></div><span>Print de uma região, janela ou tela</span>
          <div><kbd>Alt</kbd> <kbd>PrtSc</kbd></div><span>Print da janela ativa</span>
          <div><kbd>Ctrl</kbd> <kbd>PrtSc</kbd></div><span>Print de todas as telas</span>
          <div><kbd>Esc</kbd></div><span>Cancela a seleção ou fecha a barra de gravação</span>
          <div><kbd>Enter</kbd></div><span>Com a barra em foco, começa ou para a gravação</span>
          <div><kbd>Espaço</kbd></div><span>No editor de áudio, toca e pausa</span>
        </div></div>
      <div class="section" style="--i:4"><h3>${svg("info")}Sobre a qualidade</h3>
        <p class="note">Vídeos usam o codificador H.264 do próprio Windows, na placa de vídeo quando ela oferece; o som sai em AAC. GIFs usam <b>uma paleta só para a animação inteira</b>, montada a partir de todos os quadros, e gravam só os pixels que mudam. Imagens são recomprimidas sem perda quando cabem no limite; quando não cabem, a paleta é reduzida e, por último, as dimensões.</p></div>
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
      if (VIEWS[S.view].live) render(true); else renderSidebar();
      const top = ev.data[0];
      if (fresh && top && (top.kind === "capture" || top.kind === "video")) toast(`${top.name} salvo · ${bytes(top.bytes)}`);
    } else if (ev.type === "capture") onCapture(ev.data);
    else if (ev.type === "job") onJob(ev.data);
    else if (ev.type === "setup") Dl.onSetup(ev.data);
    else if (ev.type === "jobs") { S.jobs = {}; ev.data.forEach(j => S.jobs[j.id] = j); render(true); }
  };
}

VIEWS.record.live = VIEWS.shot.live = VIEWS.library.live = true;
window.addEventListener("DOMContentLoaded", connect);
