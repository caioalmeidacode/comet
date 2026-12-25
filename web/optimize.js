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
      else if (r) toast(`${r.name}: only GIFs and pictures can be optimized.`, "error");
    }
    if (S.view === "optimize") render(true);
  },

  async upload(files) {
    const ok = files.filter(f => /\.(gif|png|jpe?g)$/i.test(f.name) || /image\/(gif|png|jpeg)/.test(f.type));
    if (ok.length < files.length) toast("Some files were left out: use GIF, PNG or JPEG.", "error");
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

const field = (label, hint, control) => `<div class="field"><div><b>${label}</b>${hint ? `<span>${hint}</span>` : ""}</div><div class="row">${control}</div></div>`;
const dropHTML = (id, title, kinds, busy) => `<div class="drop" id="${id}"><b>${title}</b><span>or click to choose, or pick a frame from the film below</span><span class="mono">${kinds}</span>${busy ? working(busy) : ""}</div>`;

view("optimize", {
  takes: it => it.type === "gif" || it.type === "image",
  take: it => Opt.add([it.id]),
  html() {
    const o = Opt.limits(), src = Opt.sources;
    const gifs = src.filter(x => x.type === "gif").length, imgs = src.length - gifs;
    const jobs = Object.values(S.jobs).filter(j => j.kind === "gif" || j.kind === "image").sort((a, b) => b.created - a.created);
    const total = src.reduce((a, x) => a + x.bytes, 0);
    return `<div class="bench">
      <div class="table">
        ${dropHTML("drop", "Drop GIFs or pictures", "GIF PNG JPEG", Opt.uploading && `Loading ${Opt.uploading}…`)}
        ${src.length ? `<div class="bar"><b>${src.length} ${src.length === 1 ? "file" : "files"}, ${bytes(total)}</b><span class="grow"></span><button class="btn sm" id="clear-src">Clear</button></div>
        <div class="srcs">${src.map((x, i) => `<div class="src"><img src="${media(x.token)}" alt=""><b>${esc(x.name)}</b><span class="mono">${x.width}×${x.height}${x.frames > 1 ? `  ${x.frames} frames` : ""}  ${bytes(x.bytes)}</span><button class="btn sm icon" data-rm="${i}" title="Take out">${svg("x")}</button></div>`).join("")}</div>` : ""}
        ${jobs.length ? `<div class="bar"><b>Queue</b><span class="grow"></span><button class="btn sm" id="open-folder">Open folder</button>${jobs.some(j => j.done) ? `<button class="btn sm" id="clear-jobs">Clear finished</button>` : ""}</div><div class="jobs">${jobs.map(jobRow).join("")}</div>` : ""}
      </div>
      <div class="controls">
        ${!src.length || gifs ? `<h2>GIFs</h2>
        ${field("Largest file", "", `${presets("mb", [2, 5, 8, 0], o.mb, v => v || "none")}<input class="input num" id="mb" aria-label="Largest GIF in MB" type="number" min="0" step="0.5" value="${o.mb}"><span>MB</span>`)}
        ${field("Longest side", "", `${presets("px", [850, 640, 480, 0], o.px, v => v || "same")}<input class="input num" id="px" aria-label="Longest GIF side in pixels" type="number" min="0" step="10" value="${o.px}"><span>px</span>`)}
        ${field("Stretch", "in seconds; empty keeps all of it", `<input class="input num" id="start" placeholder="from" value="${esc(o.start)}"><input class="input num" id="end" placeholder="to" value="${esc(o.end)}">`)}` : ""}
        ${!src.length || imgs ? `<h2>Pictures</h2>
        ${field("Largest file", "none only recompresses, losing nothing", `${presets("imb", [0.5, 1, 2, 0], o.imb, v => v || "none")}<input class="input num" id="imb" aria-label="Largest picture in MB" type="number" min="0" step="0.1" value="${o.imb}"><span>MB</span>`)}
        ${field("Longest side", "", `${presets("ipx", [1920, 1280, 800, 0], o.ipx, v => v || "same")}<input class="input num" id="ipx" aria-label="Longest picture side in pixels" type="number" min="0" step="10" value="${o.ipx}"><span>px</span>`)}
        ${field("Format", "JPEG for photos, PNG for screens and transparency", seg("ifmt", [["", "Same"], ["png", "PNG"], ["jpeg", "JPEG"]], o.fmt))}` : ""}
        <h2>Both</h2>
        ${field("Colors", "sharp for interfaces, gradients for photos and video", seg("odither", DITHER, o.dither))}
        <button class="btn primary" id="run" ${src.length ? "" : "disabled"}>${src.length > 1 ? `Optimize ${src.length} files` : "Optimize"}</button>
      </div>
    </div>`;
  },
  bind() {
    dropZone($("#drop"), ACCEPT.optimize, true, fs => Opt.upload(fs));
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
