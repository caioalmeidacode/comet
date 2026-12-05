"use strict";

const Dl = {
  link: "",
  info: null,
  picked: new Set(),
  busy: false,
  setup: null,
  error: "",
  prefs: (() => { try { return { audio: false, height: 1080, bitrate: 192, ...JSON.parse(localStorage.getItem("pe_dl") || "{}") }; } catch { return { audio: false, height: 1080, bitrate: 192 }; } })(),

  save() { localStorage.setItem("pe_dl", JSON.stringify(this.prefs)); },

  async probe(link) {
    link = (link || "").trim();
    if (!link || this.busy) return;
    this.link = link; this.busy = true; this.info = null; this.error = "";
    render(true);
    try {
      const info = await api("POST", "/api/download/probe", { url: link });
      this.info = info;
      const cur = info.entries.find(e => info.current && e.id === info.current);
      this.picked = new Set(cur ? [cur.index] : info.entries.map(e => e.index));
    } catch (e) { this.error = e.message; }
    this.busy = false; this.setup = null;
    if (S.view === "download") render(true);
  },

  chosen() { return this.info ? this.info.entries.filter(e => this.picked.has(e.index)) : []; },

  async start() {
    const items = this.chosen().map(e => e.url ? { url: e.url, index: 0, title: e.title } : { url: this.info.url, index: e.index, title: e.title });
    if (!items.length) return;
    const p = this.prefs;
    const r = await act(() => api("POST", "/api/download", { items, audio: p.audio, height: p.audio ? 0 : p.height, bitrate: p.bitrate }));
    if (r) { r.forEach(j => S.jobs[j.id] ||= j); this.info = null; this.link = ""; render(true); }
  },

  onSetup(s) {
    this.setup = s.done ? null : s;
    const el = $("#dl-setup");
    if (el) el.outerHTML = this.setupHTML();
  },

  setupHTML() {
    const s = this.setup;
    if (!this.busy) return `<div id="dl-setup"></div>`;
    const text = s ? `Preparando o downloader, só desta vez: ${esc(s.stage)}  ${Math.round(s.progress * 100)}%` : "Lendo o link…";
    return `<div id="dl-setup"><div class="phase"><span class="dot live"></span>${text}</div><div class="progress ${s ? "" : "indet"}"><i style="--v:${s ? s.progress : 0}"></i></div></div>`;
  },
};

function dur(sec) {
  if (!sec) return "";
  const s = Math.round(sec), h = Math.floor(s / 3600), m = Math.floor(s / 60) % 60;
  return h ? `${h}:${String(m).padStart(2, "0")}:${String(s % 60).padStart(2, "0")}` : `${m}:${String(s % 60).padStart(2, "0")}`;
}

view("download", {
  label: "Baixar", icon: "download",
  count: () => Object.values(S.jobs).filter(j => j.kind === "download" && !j.done).length,
  html() {
    const d = Dl, info = d.info, p = d.prefs;
    const jobs = Object.values(S.jobs).filter(j => j.kind === "download").sort((a, b) => b.created - a.created);
    const n = d.chosen().length;
    const list = info && info.playlist ? `
      <div class="head2" style="margin-top:18px"><span class="muted">${info.entries.length} itens · ${n} marcados</span>
        <span class="row"><button class="btn sm ghost" id="dl-all">Todos</button><button class="btn sm ghost" id="dl-none">Nenhum</button></span></div>
      <div class="dl-list">${info.entries.map(e => `<button class="dl-item ${d.picked.has(e.index) ? "on" : ""}" data-ix="${e.index}"><span class="box">${svg("check")}</span><span class="ix mono">${e.index}</span><span class="nm">${esc(e.title)}</span><span class="du mono">${dur(e.duration)}</span></button>`).join("")}</div>` : "";
    return `
    <div class="page-head"><div><h1>Baixar</h1><div class="sub">Cole o link de um vídeo, música ou playlist do YouTube ou de centenas de outros sites. Baixe o vídeo completo ou só o áudio, um item só ou a playlist inteira.</div></div></div>
    <div class="opt">
      <div class="panel">
        <h3>Link</h3>
        <div class="row dl-bar"><input class="input" id="dl-url" placeholder="https://www.youtube.com/watch?v=…" value="${esc(d.link)}" spellcheck="false"><button class="btn primary" id="dl-probe" ${d.busy ? "disabled" : ""}>${svg("arrow")}Buscar</button></div>
        ${d.setupHTML()}
        ${d.error ? `<div class="jerr">${svg("alert")}${esc(d.error)}</div>` : ""}
        ${info ? `<div class="dl-head"><div class="nm">${esc(info.title || info.entries[0].title)}</div><div class="info">${esc(info.site || "")}${info.playlist ? ` · playlist` : info.entries[0].duration ? ` · ${dur(info.entries[0].duration)}` : ""}</div></div>${list}` : ""}
      </div>
      <div class="panel">
        <h3>Formato</h3>
        <div class="field-row"><div><div class="fl">O que baixar</div><div class="fd">o vídeo com som, ou só a música</div></div>${seg("dl-kind", [["video", `${svg("video")}Vídeo`], ["audio", `${svg("music")}Só áudio`]], p.audio ? "audio" : "video")}</div>
        ${p.audio ? `<div class="field-row"><div><div class="fl">Qualidade do MP3</div><div class="fd">192 kbps já soa como o original para quase tudo</div></div>${seg("dl-br", [[128, "128 kbps"], [192, "192 kbps"], [320, "320 kbps"]], p.bitrate)}</div>`
        : `<div class="field-row"><div><div class="fl">Resolução máxima</div><div class="fd">MP4 em H.264 sempre que o site oferece; acima de 1080p costuma vir em VP9 ou AV1</div></div>${seg("dl-h", [[0, "Máxima"], [1080, "1080p"], [720, "720p"], [480, "480p"]], p.height)}</div>`}
        <div class="go-row"><button class="btn primary" id="dl-go" ${n ? "" : "disabled"}>${svg("download")}${n > 1 ? `Baixar ${n} itens` : "Baixar"}</button></div>
        <div class="note" style="margin-top:12px">Os arquivos vão para a pasta do Comet e aparecem na biblioteca, prontos para editar.</div>
      </div>
    </div>
    ${jobs.length ? `<div class="head2" style="margin-top:26px"><h3>Downloads</h3><button class="btn sm ghost" id="clear-jobs">Limpar concluídos</button></div><div class="jobs">${jobs.map(jobRow).join("")}</div>` : ""}`;
  },
  bind() {
    const d = Dl, input = $("#dl-url");
    input.oninput = () => { d.link = input.value; };
    input.onkeydown = e => { if (e.key === "Enter") d.probe(input.value); };
    input.onpaste = () => setTimeout(() => { if (/^https?:\/\//i.test(input.value.trim())) d.probe(input.value); }, 0);
    $("#dl-probe").onclick = () => d.probe(input.value);
    $$("[data-ix]").forEach(b => b.onclick = () => {
      const ix = +b.dataset.ix;
      d.picked.has(ix) ? d.picked.delete(ix) : d.picked.add(ix);
      render(true);
    });
    const all = $("#dl-all"), none = $("#dl-none");
    if (all) all.onclick = () => { d.picked = new Set(d.info.entries.map(e => e.index)); render(true); };
    if (none) none.onclick = () => { d.picked = new Set(); render(true); };
    bindSeg(document, "dl-kind", v => { d.prefs.audio = v === "audio"; d.save(); render(true); });
    bindSeg(document, "dl-br", v => { d.prefs.bitrate = +v; d.save(); });
    bindSeg(document, "dl-h", v => { d.prefs.height = +v; d.save(); });
    $("#dl-go").onclick = () => d.start();
    const cj = $("#clear-jobs");
    if (cj) cj.onclick = () => act(() => api("POST", "/api/jobs/clear"));
    bindJobs(document);
    if (!d.link && !d.info) input.focus();
  },
  onJob(j, prev) { if (!prev && j.kind === "download") render(true); },
});
