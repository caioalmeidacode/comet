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
    const text = s ? `Preparing the downloader, only this once: ${esc(s.stage)}  ${Math.round(s.progress * 100)}%` : "Reading the link…";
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
    return `<div class="bench">
      <div class="table">
        <div class="linkbar"><input class="input" id="dl-url" aria-label="Link" placeholder="Paste a link to a video, song or playlist" value="${esc(d.link)}" spellcheck="false"><button class="btn primary" id="dl-probe" ${d.busy ? "disabled" : ""}>Look up</button></div>
        ${d.setupHTML()}
        ${d.error ? `<div class="jerr">${esc(d.error)}</div>` : ""}
        ${info ? `<div class="found"><b>${esc(info.title || info.entries[0].title)}</b><span class="mono">${esc(info.site || "")}  ${info.playlist ? `${n} of ${info.entries.length}` : dur(info.entries[0].duration)}</span></div>` : ""}
        ${info && info.playlist ? `<div class="bar"><button class="btn sm" id="dl-all">All</button><button class="btn sm" id="dl-none">None</button></div>
        <div class="dl-list">${info.entries.map(e => `<button class="${d.picked.has(e.index) ? "on" : ""}" data-ix="${e.index}"><i>${svg("check")}</i><span class="mono">${e.index}</span><b>${esc(e.title)}</b><span class="mono">${dur(e.duration)}</span></button>`).join("")}</div>` : ""}
        ${jobs.length ? `<div class="bar"><b>Downloads</b><span class="grow"></span><button class="btn sm" id="clear-jobs">Clear finished</button></div><div class="jobs">${jobs.map(jobRow).join("")}</div>` : ""}
        ${!info && !jobs.length && !d.busy ? `<p class="hint">YouTube and hundreds of other sites. The files land on the film below, ready to edit.</p>` : ""}
      </div>
      <div class="controls">
        <h2>Save as</h2>
        ${field("What", "", seg("dl-kind", [["video", "Video"], ["audio", "Sound only"]], p.audio ? "audio" : "video"))}
        ${p.audio ? field("MP3 quality", "192 already sounds like the original for almost everything", seg("dl-br", [[128, "128"], [192, "192"], [320, "320"]], p.bitrate) + "<span>kbps</span>")
        : field("Up to", "H.264 when the site has it; above 1080p it is usually VP9 or AV1", seg("dl-h", [[0, "Best"], [1080, "1080p"], [720, "720p"], [480, "480p"]], p.height))}
        <button class="btn primary" id="dl-go" ${n ? "" : "disabled"}>${n > 1 ? `Download ${n} items` : "Download"}</button>
      </div>
    </div>`;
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
