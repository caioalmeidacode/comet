"use strict";

const Dl = {
  link: "",
  info: null,
  picked: new Set(),
  busy: false,
  setup: null,
  error: "",
  prefs: (() => { try { return { audio: false, height: 1080, bitrate: 192, ...JSON.parse(localStorage.getItem("comet_dl") || "{}") }; } catch { return { audio: false, height: 1080, bitrate: 192 }; } })(),

  save() { localStorage.setItem("comet_dl", JSON.stringify(this.prefs)); },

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
    const text = s ? `Preparing the downloader, only this once: ${esc(s.stage)}, ${Math.round(s.progress * 100)}%` : "Reading the link…";
    return `<div id="dl-setup">${working(text)}${progress(s ? s.progress : 0, !s)}</div>`;
  },
};

function dur(sec) {
  if (!sec) return "";
  const s = Math.round(sec), h = Math.floor(s / 3600), m = Math.floor(s / 60) % 60;
  return h ? `${h}:${String(m).padStart(2, "0")}:${String(s % 60).padStart(2, "0")}` : `${m}:${String(s % 60).padStart(2, "0")}`;
}

view("download", {
  html() {
    const d = Dl, info = d.info, p = d.prefs;
    const jobs = Object.values(S.jobs).filter(j => j.kind === "download").sort((a, b) => b.created - a.created);
    const n = d.chosen().length;
    const downloads = jobs.length ? `<section class="results"><div class="bar"><h2>Downloads</h2><span class="grow"></span>${jobs.some(j => j.done) ? `<button class="btn" id="clear-jobs">Clear finished</button>` : ""}</div><div class="jobs">${jobs.map(jobRow).join("")}</div></section>` : "";
    return `<h1>Paste a link</h1><p>A video, a song or a whole playlist, from YouTube and hundreds of other sites.</p>
      <div class="linkbar"><input class="input" id="dl-url" aria-label="Link" placeholder="https://" value="${esc(d.link)}" spellcheck="false"><button class="btn primary" id="dl-probe" ${d.busy ? "disabled" : ""}>Find it</button></div>
      ${d.setupHTML()}${d.error ? `<div class="jerr">${esc(d.error)}</div>` : ""}
      ${info ? `<section class="found"><h2>${esc(info.title || info.entries[0].title)}</h2><p>${[info.site, info.playlist ? `${n} of ${info.entries.length} chosen` : dur(info.entries[0].duration)].filter(Boolean).map(esc).join(", ")}</p>
        ${info.playlist ? `<div class="btns"><button class="btn" id="dl-all">Choose all</button><button class="btn" id="dl-none">Choose none</button></div>
        <div class="dl-list">${info.entries.map(e => `<button class="${d.picked.has(e.index) ? "on" : ""}" role="checkbox" aria-checked="${d.picked.has(e.index)}" data-ix="${e.index}"><i>${svg("check")}</i><b>${esc(e.title)}</b><span>${dur(e.duration)}</span></button>`).join("")}</div>` : ""}
        <div class="pair">${field("Save", "", seg("dl-kind", [["video", "Video"], ["audio", "Only the sound"]], p.audio ? "audio" : "video"))}
        ${p.audio ? field("MP3 quality", "", seg("dl-br", [[128, "128"], [192, "192"], [320, "320"]], p.bitrate) + "<i>kbps</i>") : field("Up to", "", seg("dl-h", [[0, "Best"], [1080, "1080p"], [720, "720p"], [480, "480p"]], p.height))}</div>
        <button class="btn primary start" id="dl-go" ${n ? "" : "disabled"}>Download${n > 1 ? ` ${n} items` : ""}</button></section>` : ""}
      ${downloads}`;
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
    if ($("#dl-go")) $("#dl-go").onclick = () => d.start();
    const cj = $("#clear-jobs");
    if (cj) cj.onclick = () => act(() => api("POST", "/api/jobs/clear"));
    bindJobs(document);
    if (!d.link && !d.info) input.focus();
  },
  onJob(j, prev) { if (!prev && j.kind === "download") render(true); },
});
