"use strict";

const Opt = {
  sources: [],
  lim: null,
  uploading: 0,

  limits() {
    const s = S.st.settings;
    this.lim ||= { mb: s.optimizeMB, px: s.optimizePx, start: "", end: "", imb: s.imageMB, ipx: s.imagePx, fmt: s.imageFormat, dither: s.optimizeDither };
    return this.lim;
  },
  resetLimits() { this.lim = null; },

  async add(ids) {
    for (const id of ids) {
      if (this.sources.some(x => x.token === id)) continue;
      const r = await act(() => api("GET", `/api/files/${id}`));
      if (r && (r.type === "gif" || r.type === "image")) this.sources.push(r);
      else if (r) toast(`${r.name}: só GIFs e imagens podem ser otimizados.`, "error");
    }
    if (S.view === "optimize") render(true);
  },

  async upload(files) {
    const ok = files.filter(f => /\.(gif|png|jpe?g)$/i.test(f.name) || /image\/(gif|png|jpeg)/.test(f.type));
    if (ok.length < files.length) toast("Alguns arquivos foram ignorados: use GIF, PNG ou JPEG.", "error");
    this.uploading += ok.length;
    render(true);
    for (const f of ok) {
      const r = await act(() => upload(f));
      this.uploading--;
      if (r) this.sources.push(r);
      if (S.view === "optimize") render(true);
    }
  },

  read() {
    const num = v => +String(v).replace(",", ".") || 0;
    const o = this.limits();
    const v = id => $("#" + id) ? $("#" + id).value.trim() : null;
    if (v("mb") !== null) { o.mb = num(v("mb")); o.px = Math.round(num(v("px"))); o.start = v("start"); o.end = v("end"); }
    if (v("imb") !== null) { o.imb = num(v("imb")); o.ipx = Math.round(num(v("ipx"))); }
    return {
      gif: { maxBytes: Math.round(o.mb * 1e6), maxPx: o.px, startMs: Math.round(num(o.start) * 1000), endMs: Math.round(num(o.end) * 1000), dither: +o.dither },
      image: { maxBytes: Math.round(o.imb * 1e6), maxPx: o.ipx, format: o.fmt, dither: +o.dither },
    };
  },
};

function presets(name, vals, cur, label) {
  return `<div class="presets" data-preset="${name}">${vals.map(v => `<button data-v="${v}" class="${+cur === v ? "on" : ""}">${label(v)}</button>`).join("")}</div>`;
}

view("optimize", {
  label: "Otimizar", icon: "wand", gap: "Editar",
  count: () => Object.values(S.jobs).filter(j => (j.kind === "gif" || j.kind === "image") && !j.done).length,
  html() {
    const o = Opt.limits(), src = Opt.sources;
    const gifs = src.filter(x => x.type === "gif").length, imgs = src.length - gifs;
    const picks = S.st.library.filter(i => (i.type === "gif" || i.type === "image") && !src.some(x => x.token === i.id)).slice(0, 30);
    const jobs = Object.values(S.jobs).filter(j => j.kind === "gif" || j.kind === "image").sort((a, b) => b.created - a.created);
    const total = src.reduce((a, x) => a + x.bytes, 0);
    return `
    <div class="page-head"><div><h1>Otimizar</h1><div class="sub">Encolhe GIFs, PNGs e JPEGs para caber num limite de tamanho e de dimensões, com a melhor qualidade possível. Escolha quantos arquivos quiser: eles entram numa fila.</div></div></div>
    <div class="opt">
      <div class="panel">
        <h3><span>Arquivos ${src.length ? `<span class="muted">· ${src.length} · ${bytes(total)}</span>` : ""}</span>${src.length ? `<button class="btn sm ghost" id="clear-src">${svg("x")}Limpar</button>` : ""}</h3>
        <div class="drop ${src.length ? "slim" : ""}" id="drop">${svg("upload")}<b>Solte GIFs ou imagens aqui</b>ou clique para escolher vários${Opt.uploading ? `<div class="phase"><span class="dot live"></span>Carregando ${Opt.uploading}…</div>` : ""}</div>
        ${src.length ? `<div class="srcs">${src.map((x, i) => `<div class="src"><div class="st"><img src="${media(x.token)}" alt=""></div><div class="sm"><div class="nm">${esc(x.name)}</div><div class="info mono">${x.type === "gif" ? "GIF" : (x.format || "imagem").toUpperCase()} · ${x.width}×${x.height}${x.frames > 1 ? ` · ${x.frames} quadros` : ""} · ${bytes(x.bytes)}</div></div><button class="btn sm ghost icon" data-rm="${i}" title="Tirar">${svg("x")}</button></div>`).join("")}</div>` : ""}
        ${picks.length ? `<div class="head2" style="margin:18px 0 0"><span class="muted">Ou da biblioteca</span><button class="btn sm ghost" id="pick-all">Adicionar todos</button></div><div class="picklist">${picks.map(i => `<button data-pick="${esc(i.id)}" title="${esc(i.name)}"><img loading="lazy" src="${media(i.id)}" alt=""></button>`).join("")}</div>` : ""}
      </div>
      <div class="panel">
        <h3>Limites</h3>
        ${!src.length || gifs ? `<div class="sub-h">${svg("film")}GIFs</div>
        <div class="field-row"><div><div class="fl">Tamanho máximo</div><div class="fd">0 deixa sem limite</div></div>
          <div class="row">${presets("mb", [2, 5, 8, 0], o.mb, v => v ? v + " MB" : "∞")}<input class="input num" id="mb" type="number" min="0" step="0.5" value="${o.mb}"></div></div>
        <div class="field-row"><div><div class="fl">Lado máximo</div><div class="fd">largura ou altura, em pixels</div></div>
          <div class="row">${presets("px", [850, 640, 480, 0], o.px, v => v || "orig.")}<input class="input num" id="px" type="number" min="0" step="10" value="${o.px}"></div></div>
        <div class="field-row"><div><div class="fl">Trecho</div><div class="fd">em segundos; vazio usa o GIF todo</div></div>
          <div class="row"><input class="input num" id="start" placeholder="início" value="${esc(o.start)}"><input class="input num" id="end" placeholder="fim" value="${esc(o.end)}"></div></div>` : ""}
        ${!src.length || imgs ? `<div class="sub-h">${svg("image")}Imagens</div>
        <div class="field-row"><div><div class="fl">Tamanho máximo</div><div class="fd">0 só recomprime, sem perder nada</div></div>
          <div class="row">${presets("imb", [0.5, 1, 2, 0], o.imb, v => v ? (v < 1 ? v * 1000 + " KB" : v + " MB") : "∞")}<input class="input num" id="imb" type="number" min="0" step="0.1" value="${o.imb}"></div></div>
        <div class="field-row"><div><div class="fl">Lado máximo</div><div class="fd">largura ou altura, em pixels</div></div>
          <div class="row">${presets("ipx", [1920, 1280, 800, 0], o.ipx, v => v || "orig.")}<input class="input num" id="ipx" type="number" min="0" step="10" value="${o.ipx}"></div></div>
        <div class="field-row"><div><div class="fl">Formato</div><div class="fd">JPEG para fotos, PNG para telas e transparência</div></div>${seg("ifmt", [["", "Original"], ["png", "PNG"], ["jpeg", "JPEG"]], o.fmt)}</div>` : ""}
        <div class="field-row"><div><div class="fl">Cores</div><div class="fd">nítido para interfaces, degradês para fotos e vídeo</div></div>${seg("odither", DITHER, o.dither)}</div>
        <div class="go-row"><button class="btn primary" id="run" ${src.length ? "" : "disabled"}>${svg("wand")}${src.length > 1 ? `Otimizar ${src.length} arquivos` : "Otimizar"}</button></div>
      </div>
    </div>
    ${jobs.length ? `<div class="head2" style="margin-top:22px"><h3>Fila</h3><div class="row"><button class="btn sm ghost" id="open-folder">${svg("folder")}Abrir pasta</button>${jobs.some(j => j.done) ? `<button class="btn sm ghost" id="clear-jobs">Limpar concluídos</button>` : ""}</div></div><div class="jobs">${jobs.map(jobRow).join("")}</div>` : ""}`;
  },
  bind() {
    dropZone($("#drop"), ACCEPT.optimize, true, fs => Opt.upload(fs));
    $$("[data-pick]").forEach(b => b.onclick = () => Opt.add([b.dataset.pick]));
    const all = $("#pick-all");
    if (all) all.onclick = () => Opt.add($$("[data-pick]").map(b => b.dataset.pick));
    $$("[data-rm]").forEach(b => b.onclick = () => { Opt.sources.splice(+b.dataset.rm, 1); render(true); });
    const clr = $("#clear-src");
    if (clr) clr.onclick = () => { Opt.sources = []; render(true); };
    $$("[data-preset]").forEach(p => p.onclick = e => {
      const b = e.target.closest("button"); if (!b) return;
      $("#" + p.dataset.preset).value = b.dataset.v;
      $$("button", p).forEach(x => x.classList.toggle("on", x === b));
      Opt.read();
    });
    ["mb", "px", "start", "end", "imb", "ipx"].forEach(id => { const el = $("#" + id); if (el) el.oninput = () => Opt.read(); });
    bindSeg(document, "odither", v => { Opt.limits().dither = +v; });
    bindSeg(document, "ifmt", v => { Opt.limits().fmt = v; });
    $("#run").onclick = async () => {
      const r = await act(() => api("POST", "/api/optimize", { sources: Opt.sources.map(x => x.token), ...Opt.read() }));
      if (r) { r.forEach(j => S.jobs[j.id] ||= j); Opt.sources = []; render(true); }
    };
    const of = $("#open-folder");
    if (of) of.onclick = () => act(() => api("POST", "/api/folder/open"));
    const cj = $("#clear-jobs");
    if (cj) cj.onclick = () => act(() => api("POST", "/api/jobs/clear"));
    bindJobs(document);
  },
  onJob(j, prev) { if (!prev && (j.kind === "gif" || j.kind === "image")) render(true); },
});
