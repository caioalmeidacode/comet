"use strict";

const qs = new URLSearchParams(location.search);
const TOKEN = qs.get("t") || sessionStorage.getItem("pe_t") || "";
sessionStorage.setItem("pe_t", TOKEN);
if (qs.has("t")) history.replaceState(null, "", "/");

async function api(method, path, body, raw) {
  const opt = { method, headers: { "X-Persephone": TOKEN } };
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
  source: null,
  job: null,
  opt: null,
};

const DITHER = [[0, "Nítido"], [0.55, "Equilibrado"], [0.85, "Degradês"]];
const KIND = { capture: "Gravação", optimized: "Otimizado", png: "PNG" };

function toast(text, kind = "info", ms = 3800) {
  const el = document.createElement("div");
  el.className = "toast " + kind;
  el.innerHTML = `${svg(kind === "error" ? "alert" : "check")}<div>${esc(text)}</div>`;
  $("#toasts").appendChild(el);
  setTimeout(() => { el.classList.add("out"); setTimeout(() => el.remove(), 260); }, ms);
}

async function act(fn, ok) {
  try { const r = await fn(); if (ok) toast(ok); return r; } catch (e) { toast(e.message, "error"); return null; }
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

function seg(name, options, value) {
  return `<div class="seg" data-seg="${name}"><span class="pill"></span>${options.map(([v, l]) =>
    `<button data-v="${esc(v)}" class="${String(v) === String(value) ? "on" : ""}">${esc(l)}</button>`).join("")}</div>`;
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

async function saveSettings(patch) {
  const r = await act(() => api("POST", "/api/settings", { ...S.st.settings, ...patch }));
  if (r) S.st = r;
}

function renderSidebar() {
  const sb = $("#sidebar");
  if (!$(".brand", sb)) {
    sb.innerHTML = `
      <div class="brand"><canvas id="logo"></canvas><div><div class="word">Persephone</div><div class="ver mono" id="ver"></div></div></div>
      <nav class="nav" id="nav"></nav>
      <div class="side-status" id="side-status"></div>`;
    Loop.attach($("#logo"), { line: 1 });
  }
  $("#ver").textContent = "v" + S.st.version;
  const lib = S.st.library;
  const navs = [["record", "Gravar", "record"], ["optimize", "Otimizar", "wand"], ["library", "Biblioteca", "grid", lib.length], ["settings", "Ajustes", "settings"]];
  $("#nav").innerHTML = navs.map(([v, l, ic, n]) => `<button class="nav-item ${S.view === v ? "active" : ""}" data-nav="${v}">${svg(ic)}<span>${l}</span>${n ? `<span class="cnt">${n}</span>` : ""}</button>`).join("");
  $$("#nav [data-nav]").forEach(b => b.onclick = () => go(b.dataset.nav));
  renderStatus();
}

function renderStatus() {
  const el = $("#side-status"); if (!el) return;
  const total = S.st.library.reduce((a, i) => a + i.bytes, 0);
  el.innerHTML = `<div class="row"><span>Atalho</span><b>${esc(S.st.hotkey)}</b></div><div class="row"><span>Arquivos</span><b>${S.st.library.length} · ${bytes(total)}</b></div>`;
}

function go(view, keepScroll) {
  S.view = view;
  localStorage.setItem("pe_view", view);
  render(keepScroll);
}

function render(keepScroll) {
  if (!S.st) return;
  renderSidebar();
  const main = $("#main");
  const old = $(".view", main);
  const scroll = keepScroll && old ? old.scrollTop : 0;
  const html = { record: recordHTML, optimize: optimizeHTML, library: libraryHTML, settings: settingsHTML }[S.view] || recordHTML;
  main.innerHTML = `<div class="view ${keepScroll ? "" : "enter"}">${html()}</div>`;
  $(".view", main).scrollTop = scroll;
  ({ record: bindRecord, optimize: bindOptimize, library: bindLibrary, settings: bindSettings }[S.view] || bindRecord)();
  bindGifs(main);
  placePills(main);
  $$("canvas[data-loop]", main).forEach(c => Loop.attach(c, { speed: 0.7 }));
}

function captureBlock() {
  const c = S.st.capture;
  const busy = c.phase !== "idle";
  const text = {
    idle: "", picking: "Escolhendo a região…", ready: `Região de ${c.width} × ${c.height} pronta. Use a barra para gravar.`,
    recording: `Gravando  ${clock(c.elapsed)}  ·  ${c.frames} quadros`, paused: `Pausado  ${clock(c.elapsed)}`,
    encoding: `Gerando GIF  ${Math.round(c.progress * 100)}%`,
  }[c.phase] || "";
  return `<div id="cap-state">${busy ? `<div class="phase"><span class="dot ${c.phase === "recording" ? "live" : ""}"></span>${esc(text)}</div>
    ${c.phase === "encoding" ? `<div class="progress"><i style="--v:${c.progress}"></i></div>` : ""}` : ""}</div>`;
}

function recordHTML() {
  const s = S.st.settings, c = S.st.capture;
  const busy = c.phase !== "idle";
  const recent = S.st.library.slice(0, 8);
  return `
    <div class="record">
      <button class="rec-btn ${busy ? "busy" : ""}" id="rec" ${busy ? "disabled" : ""} title="Nova gravação">${`<span class="core"></span>`}</button>
      <div class="rec-info">
        <h2>Nova gravação</h2>
        <p>Escolha uma região, uma janela ou uma tela inteira e grave. A borda e a barra nunca aparecem no GIF.</p>
        <div class="row"><span class="muted">Atalho global</span>${S.st.hotkey.split("+").map(k => `<kbd>${esc(k)}</kbd>`).join("")}<span class="muted">· aperte de novo para parar</span></div>
        ${captureBlock()}
      </div>
    </div>
    <div class="quick">
      <div class="q" style="--i:0"><div class="ql">Quadros por segundo</div>${seg("fps", [[15, "15"], [20, "20"], [30, "30"], [50, "50"]], s.fps)}</div>
      <div class="q" style="--i:1"><div class="ql">Tamanho do GIF</div>${seg("scale", [[100, "100%"], [75, "75%"], [50, "50%"]], s.scale)}</div>
      <div class="q" style="--i:2"><div class="ql">Qualidade das cores</div>${seg("dither", DITHER, s.dither)}</div>
      <div class="q" style="--i:3"><div class="ql">Duração máxima</div>${seg("max", [[30, "30 s"], [60, "1 min"], [120, "2 min"], [300, "5 min"]], s.maxSeconds)}</div>
      <div class="q" style="--i:4"><div class="ql">Atraso antes de escolher</div>${seg("delay", [[0, "Nenhum"], [3, "3 s"], [5, "5 s"], [10, "10 s"]], s.delay)}</div>
      <div class="q" style="--i:5"><div class="ql">Mostrar o cursor <button class="switch ${s.cursor ? "on" : ""}" id="cursor"></button></div><div class="hint">O cursor real do Windows, com a forma certa (seta, texto, mão).</div></div>
    </div>
    <div class="head2"><h3>Recentes</h3>${S.st.library.length > recent.length ? `<button class="btn sm ghost" data-goto="library">Ver todos ${svg("arrow")}</button>` : ""}</div>
    ${recent.length ? `<div class="gifs">${recent.map(gifCard).join("")}</div>` : emptyHTML("Nenhum GIF ainda", `Clique no botão branco ou aperte ${esc(S.st.hotkey)}.`)}`;
}

function emptyHTML(title, text) {
  return `<div class="empty"><canvas data-loop></canvas><h3>${esc(title)}</h3><p>${text}</p></div>`;
}

function bindRecord() {
  $("#rec").onclick = () => act(() => api("POST", "/api/capture"));
  bindSeg(document, "fps", v => saveSettings({ fps: +v }));
  bindSeg(document, "scale", v => saveSettings({ scale: +v }));
  bindSeg(document, "dither", v => saveSettings({ dither: +v }));
  bindSeg(document, "max", v => saveSettings({ maxSeconds: +v }));
  bindSeg(document, "delay", v => saveSettings({ delay: +v }));
  $("#cursor").onclick = e => { e.currentTarget.classList.toggle("on"); saveSettings({ cursor: e.currentTarget.classList.contains("on") }); };
  $$("[data-goto]").forEach(b => b.onclick = () => go(b.dataset.goto));
}

function gifCard(it, i) {
  const optimized = it.kind === "optimized";
  return `<div class="gif" style="--i:${i}" data-id="${esc(it.id)}">
    <div class="thumb" data-zoom="${esc(it.id)}"><img loading="lazy" src="${media(it.id)}" alt=""></div>
    <span class="badge ${optimized ? "solid" : ""}">${KIND[it.kind] || it.kind}</span>
    <div class="acts">
      ${it.kind !== "png" ? `<button data-act="optimize" title="Otimizar">${svg("wand")}</button>` : ""}
      <button data-act="copy" title="Copiar arquivo">${svg("copy")}</button>
      <button data-act="reveal" title="Mostrar na pasta">${svg("folder")}</button>
      <button data-act="delete" title="Apagar">${svg("trash")}</button>
    </div>
    <div class="meta"><div class="nm ${optimized ? "mono" : ""}">${esc(it.name)}</div>
      <div class="info"><span>${it.width}×${it.height}</span>${it.frames > 1 ? `<span>${secs(it.duration)}</span>` : ""}<span>${bytes(it.bytes)}</span></div></div>
  </div>`;
}

function bindGifs(root) {
  $$(".gif", root).forEach(card => {
    const id = card.dataset.id;
    $$("[data-act]", card).forEach(b => b.onclick = async e => {
      e.stopPropagation();
      const a = b.dataset.act;
      if (a === "copy") act(() => api("POST", `/api/items/${id}/copy`), "Copiado. Cole onde quiser com Ctrl+V.");
      if (a === "reveal") act(() => api("POST", `/api/items/${id}/reveal`));
      if (a === "optimize") selectSource(id);
      if (a === "delete") {
        if (!b.classList.contains("armed")) {
          b.classList.add("armed"); b.title = "Clique de novo para apagar";
          setTimeout(() => b.classList.remove("armed"), 2500);
          return;
        }
        const r = await act(() => api("DELETE", `/api/items/${id}`));
        if (r) { S.st = r; render(true); }
      }
    });
  });
  $$("[data-zoom]", root).forEach(t => t.onclick = () => {
    const lb = document.createElement("div");
    lb.className = "lightbox";
    lb.innerHTML = `<img src="${media(t.dataset.zoom)}" alt="">`;
    lb.onclick = () => lb.remove();
    document.body.appendChild(lb);
  });
}

async function selectSource(id) {
  const r = await act(() => api("GET", `/api/items/${id}/inspect`));
  if (!r) return;
  S.source = r; S.job = null;
  go("optimize");
}

function optDefaults() {
  const s = S.st.settings;
  S.opt ||= { mb: s.optimizeMB, px: s.optimizePx, dither: s.optimizeDither, start: "", end: "" };
  return S.opt;
}

function optimizeHTML() {
  const src = S.source, o = optDefaults(), j = S.job;
  const picks = S.st.library.filter(i => i.kind !== "png").slice(0, 24);
  const left = src ? `
    <div class="panel">
      <h3><span>${esc(src.name)}</span><button class="btn sm ghost" id="change">${svg("refresh")}Trocar</button></h3>
      <div class="preview"><img src="${media(src.token)}" alt=""></div>
      <div class="facts">
        <div class="fact"><span>Dimensões</span><b>${src.width}×${src.height}</b></div>
        <div class="fact"><span>Quadros</span><b>${src.frames}</b></div>
        <div class="fact"><span>Duração</span><b>${secs(src.duration)}</b></div>
        <div class="fact"><span>Tamanho</span><b>${bytes(src.bytes)}</b></div>
      </div>
    </div>` : `
    <div class="panel">
      <h3>Escolha um GIF</h3>
      <div class="drop" id="drop">${svg("upload")}<b>Solte um GIF aqui</b>ou clique para procurar no computador</div>
      <input type="file" id="file" accept="image/gif" hidden>
      ${picks.length ? `<div class="head2" style="margin:18px 0 0"><span class="muted">Ou um da biblioteca</span></div><div class="picklist">${picks.map(i => `<button data-pick="${esc(i.id)}" title="${esc(i.name)}"><img loading="lazy" src="${media(i.id)}" alt=""></button>`).join("")}</div>` : ""}
    </div>`;
  const running = j && !j.done;
  const stageText = !j ? "" : j.done ? "" : j.stage === "search" ? "Procurando o melhor equilíbrio entre tamanho e qualidade…" : j.stage === "encode" ? `Gerando  ${Math.round(j.progress * 100)}%` : "Lendo o GIF…";
  return `
    <div class="page-head"><div><h1>Otimizar</h1><div class="sub">Encolhe um GIF para caber num limite de tamanho e de dimensões, mantendo a melhor qualidade possível. O resultado ganha um nome aleatório.</div></div></div>
    <div class="opt">
      ${left}
      <div class="panel">
        <h3>Limites</h3>
        <div class="field-row"><div><div class="fl">Tamanho máximo</div><div class="fd">0 deixa sem limite</div></div>
          <div class="row"><div class="presets" data-preset="mb">${[2, 5, 8, 0].map(v => `<button data-v="${v}" class="${+o.mb === v ? "on" : ""}">${v ? v + " MB" : "∞"}</button>`).join("")}</div><input class="input num" id="mb" type="number" min="0" step="0.5" value="${o.mb}"></div></div>
        <div class="field-row"><div><div class="fl">Lado máximo</div><div class="fd">largura ou altura, em pixels</div></div>
          <div class="row"><div class="presets" data-preset="px">${[850, 640, 480, 0].map(v => `<button data-v="${v}" class="${+o.px === v ? "on" : ""}">${v || "orig."}</button>`).join("")}</div><input class="input num" id="px" type="number" min="0" step="10" value="${o.px}"></div></div>
        <div class="field-row"><div><div class="fl">Trecho</div><div class="fd">em segundos; vazio usa o GIF todo</div></div>
          <div class="row"><input class="input num" id="start" placeholder="início" value="${esc(o.start)}"><input class="input num" id="end" placeholder="fim" value="${esc(o.end)}"></div></div>
        <div class="field-row"><div><div class="fl">Cores</div><div class="fd">nítido para interfaces, degradês para vídeo</div></div>${seg("odither", DITHER, o.dither)}</div>
        <div class="go-row">
          <button class="btn primary" id="run" ${!src || running ? "disabled" : ""}>${svg("wand")}Otimizar</button>
          ${running ? `<button class="btn" id="cancel">Cancelar</button>` : ""}
        </div>
        ${running ? `<div class="phase"><span class="dot live"></span>${esc(stageText)}</div><div class="progress ${j.stage === "search" ? "indet" : ""}"><i style="--v:${j.progress}"></i></div>` : ""}
        ${j && j.done && j.error ? `<div class="result"><div class="rt">${svg("alert")}${esc(j.error === "cancelado" ? "Otimização cancelada." : j.error)}</div></div>` : ""}
        ${j && j.done && j.item ? resultHTML(src, j) : ""}
      </div>
    </div>`;
}

function resultHTML(src, j) {
  const it = j.item, r = j.result;
  const saved = src && src.bytes ? Math.max(0, 100 - it.bytes / src.bytes * 100) : 0;
  return `<div class="result">
    <div class="rt">${svg("check")}<span class="mono">${esc(it.name)}</span><span class="grow"></span><span class="chip ${r.fits ? "solid" : ""}">${r.fits ? "Dentro do limite" : "Acima do limite"}</span></div>
    <div class="compare">
      <div><span>Original</span>${src.width}×${src.height} · ${bytes(src.bytes)}</div>${svg("arrow")}
      <div><span>Otimizado · ${nf(saved)}% menor</span>${it.width}×${it.height} · ${bytes(it.bytes)}</div>
    </div>
    <div class="note">${it.frames} quadros · ${it.colors} cores${r.step > 1 ? ` · 1 a cada ${r.step} quadros, com o tempo preservado` : ""}</div>
    <div class="go-row"><button class="btn" data-res="copy">${svg("copy")}Copiar</button><button class="btn" data-res="reveal">${svg("folder")}Mostrar na pasta</button><button class="btn" data-res="view">${svg("external")}Ver</button></div>
  </div>`;
}

async function upload(file) {
  if (!file) return;
  if (!/gif$/i.test(file.type) && !/\.gif$/i.test(file.name)) { toast("Escolha um arquivo .gif.", "error"); return; }
  toast("Carregando " + file.name + "…", "info", 2000);
  const r = await act(() => api("POST", "/api/upload", file, { "X-Name": file.name, "Content-Type": "image/gif" }));
  if (r) { S.source = r; S.job = null; render(true); }
}

function readOpt() {
  const num = v => +String(v).replace(",", ".") || 0;
  const o = optDefaults();
  o.mb = num($("#mb").value); o.px = Math.round(num($("#px").value));
  o.start = $("#start").value.trim(); o.end = $("#end").value.trim();
  return { maxBytes: Math.round(o.mb * 1000 * 1000), maxPx: o.px, startMs: Math.round(num(o.start) * 1000), endMs: Math.round(num(o.end) * 1000), dither: +o.dither };
}

function bindOptimize() {
  const drop = $("#drop");
  if (drop) {
    const file = $("#file");
    drop.onclick = () => file.click();
    file.onchange = () => upload(file.files[0]);
    drop.ondragover = e => { e.preventDefault(); drop.classList.add("over"); };
    drop.ondragleave = () => drop.classList.remove("over");
    drop.ondrop = e => { e.preventDefault(); drop.classList.remove("over"); upload(e.dataTransfer.files[0]); };
  }
  $$("[data-pick]").forEach(b => b.onclick = () => selectSource(b.dataset.pick));
  const change = $("#change");
  if (change) change.onclick = () => { S.source = null; S.job = null; render(true); };
  $$("[data-preset]").forEach(p => p.onclick = e => {
    const b = e.target.closest("button"); if (!b) return;
    const input = $("#" + p.dataset.preset);
    input.value = b.dataset.v;
    $$("button", p).forEach(x => x.classList.toggle("on", x === b));
    readOpt();
  });
  ["mb", "px", "start", "end"].forEach(id => $("#" + id).oninput = () => readOpt());
  bindSeg(document, "odither", v => { optDefaults().dither = +v; });
  $("#run").onclick = async () => {
    const r = await act(() => api("POST", "/api/optimize", { source: S.source.token, options: readOpt() }));
    if (r) { S.job = r; render(true); }
  };
  const cancel = $("#cancel");
  if (cancel) cancel.onclick = () => api("POST", `/api/jobs/${S.job.id}/cancel`).catch(() => { });
  $$("[data-res]").forEach(b => b.onclick = () => {
    const id = S.job.item.id;
    if (b.dataset.res === "copy") act(() => api("POST", `/api/items/${id}/copy`), "Copiado. Cole onde quiser com Ctrl+V.");
    if (b.dataset.res === "reveal") act(() => api("POST", `/api/items/${id}/reveal`));
    if (b.dataset.res === "view") {
      const lb = document.createElement("div");
      lb.className = "lightbox";
      lb.innerHTML = `<img src="${media(id)}" alt="">`;
      lb.onclick = () => lb.remove();
      document.body.appendChild(lb);
    }
  });
}

function libraryHTML() {
  const lib = S.st.library;
  const list = S.filter === "all" ? lib : lib.filter(i => i.kind === S.filter);
  return `
    <div class="page-head"><div><h1>Biblioteca</h1><div class="sub">Tudo que foi gravado e otimizado. Passe o mouse num GIF para copiar, abrir a pasta, otimizar ou apagar.</div></div>
      <button class="btn" id="open-folder">${svg("folder")}Abrir pasta</button></div>
    <div class="filters">${seg("filter", [["all", "Todos"], ["capture", "Gravações"], ["optimized", "Otimizados"], ["png", "PNG"]], S.filter)}</div>
    ${list.length ? `<div class="gifs">${list.map(gifCard).join("")}</div>` : emptyHTML("Nada por aqui", "Os arquivos aparecem aqui assim que você grava ou otimiza.")}`;
}

function bindLibrary() {
  bindSeg(document, "filter", v => { S.filter = v; render(true); });
  $("#open-folder").onclick = () => act(() => api("POST", "/api/folder/open"));
}

function settingsHTML() {
  const s = S.st.settings;
  return `
    <div class="page-head"><div><h1>Ajustes</h1></div></div>
    <div class="sections">
      <div class="section" style="--i:0"><h3>${svg("folder")}Pasta dos arquivos</h3><div class="desc">Gravações, PNGs e GIFs otimizados são salvos aqui.</div>
        <div class="path">${esc(s.outputDir)}</div>
        <div class="row"><button class="btn" id="choose">Alterar</button><button class="btn ghost" id="open-folder">${svg("external")}Abrir</button></div></div>
      <div class="section" style="--i:1"><h3>${svg("wand")}Padrões do Otimizar</h3><div class="desc">Valores que já vêm preenchidos no módulo Otimizar.</div>
        <div class="setting-row"><div><div class="sl">Tamanho máximo (MB)</div><div class="sd">0 deixa sem limite</div></div><input class="input num" id="d-mb" type="number" min="0" step="0.5" value="${s.optimizeMB}"></div>
        <div class="setting-row"><div><div class="sl">Lado máximo (px)</div><div class="sd">0 mantém as dimensões originais</div></div><input class="input num" id="d-px" type="number" min="0" step="10" value="${s.optimizePx}"></div>
        <div class="setting-row"><div><div class="sl">Cores</div></div>${seg("d-dither", DITHER, s.optimizeDither)}</div></div>
      <div class="section" style="--i:2"><h3>${svg("record")}Atalhos</h3><div class="desc">Funcionam com o Persephone fechado na bandeja.</div>
        <div class="keys">
          <div>${S.st.hotkey.split("+").map(k => `<kbd>${esc(k)}</kbd>`).join(" ")}</div><span>Nova gravação; durante a gravação, para e salva</span>
          <div><kbd>Esc</kbd></div><span>Cancela a seleção ou fecha a barra de gravação</span>
          <div><kbd>Enter</kbd></div><span>Com a barra em foco, começa ou para a gravação</span>
          <div><kbd>Clique direito</kbd></div><span>Cancela a seleção da região</span>
        </div></div>
      <div class="section" style="--i:3"><h3>${svg("info")}Sobre a qualidade</h3>
        <p class="note">O GIF usa <b>uma paleta só para a animação inteira</b>, montada a partir de todos os quadros: as cores não piscam entre quadros e interfaces com poucas cores saem sem perda. Só os pixels que mudam são gravados em cada quadro; o resto fica intacto, sem o chuvisco de pontilhado que aparece em GIFs comuns. Os quadros vão para o disco durante a gravação, então gravações longas não esgotam a memória.</p></div>
    </div>`;
}

function bindSettings() {
  $("#choose").onclick = async () => { const r = await act(() => api("POST", "/api/folder/choose")); if (r) { S.st = r; render(true); } };
  $("#open-folder").onclick = () => act(() => api("POST", "/api/folder/open"));
  $("#d-mb").onchange = e => saveSettings({ optimizeMB: +e.target.value || 0 }).then(() => { S.opt = null; });
  $("#d-px").onchange = e => saveSettings({ optimizePx: Math.round(+e.target.value || 0) }).then(() => { S.opt = null; });
  bindSeg(document, "d-dither", v => saveSettings({ optimizeDither: +v }).then(() => { S.opt = null; }));
}

function onCapture(c) {
  const was = S.st.capture.phase;
  S.st.capture = c;
  if (S.view !== "record") return;
  if ((was === "idle") !== (c.phase === "idle")) { render(true); return; }
  const el = $("#cap-state");
  if (el) el.outerHTML = captureBlock();
}

function onJob(j) {
  if (!S.job || S.job.id !== j.id) return;
  const stageChanged = S.job.stage !== j.stage || S.job.done !== j.done;
  S.job = j;
  if (S.view !== "optimize") return;
  if (stageChanged) { render(true); return; }
  const bar = $(".panel .progress i");
  if (bar) bar.style.setProperty("--v", j.progress);
  const ph = $(".panel .phase");
  if (ph && j.stage === "encode") ph.lastChild.textContent = `Gerando  ${Math.round(j.progress * 100)}%`;
}

function connect() {
  const es = new EventSource("/api/events?t=" + encodeURIComponent(TOKEN));
  es.onmessage = e => {
    const ev = JSON.parse(e.data);
    if (ev.type === "state") { S.st = ev.data; render(); }
    else if (ev.type === "library") {
      const fresh = ev.data.length > (S.st.library || []).length;
      S.st.library = ev.data;
      if (S.view === "record" || S.view === "library") render(true); else renderSidebar();
      if (fresh && ev.data[0] && ev.data[0].kind !== "optimized") toast(`${ev.data[0].name} salvo · ${bytes(ev.data[0].bytes)}`);
    }
    else if (ev.type === "capture") onCapture(ev.data);
    else if (ev.type === "job") onJob(ev.data);
  };
}

connect();
