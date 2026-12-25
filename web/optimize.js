"use strict";

const Opt = {
  sources: [],
  lim: null,
  uploading: 0,
  tab: "gif",

  limits() {
    const s = S.st.settings;
    this.lim ||= { mb: s.optimizeMB, px: s.optimizePx, start: "", end: "", imb: s.imageMB, ipx: s.imagePx, fmt: s.imageFormat, dither: s.optimizeDither };
    return this.lim;
  },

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

const field = (label, hint, control) => `<div class="field"><b>${label}</b>${hint ? `<span>${hint}</span>` : ""}<div class="ctl">${control}</div></div>`;
const dropHTML = (id, title, kinds, busy) => `<div class="drop" id="${id}" role="button" tabindex="0">${busy ? working(busy) : `<b>${title}</b><span>${kinds}</span><span class="btn primary">Choose</span>`}</div>`;
const custom = (id, value, step, unit, label) => `<span class="custom"><input class="input num" id="${id}" aria-label="${label}" type="number" min="0" step="${step}" value="${value}"><i>${unit}</i></span>`;

view("optimize", {
  open() {
    const n = Opt.sources.length;
    return n || Opt.uploading ? { name: `${n} ${n === 1 ? "file" : "files"}`, facts: bytes(Opt.sources.reduce((a, x) => a + x.bytes, 0)), actions: `<button class="btn" id="clear-src">Clear the list</button>` } : null;
  },
  bindHead(head) { const c = $("#clear-src", head); if (c) c.onclick = () => { Opt.sources = []; render(); }; },
  html() {
    const o = Opt.limits(), src = Opt.sources;
    const gifs = src.filter(x => x.type === "gif").length, both = gifs && gifs < src.length;
    const tab = both ? Opt.tab : gifs ? "gif" : "image";
    const jobs = Object.values(S.jobs).filter(j => j.kind === "gif" || j.kind === "image").sort((a, b) => b.created - a.created);
    const results = jobs.length ? `<section class="results"><div class="bar"><h2>Results</h2><span class="grow"></span><button class="btn" id="open-folder">Open folder</button>${jobs.some(j => j.done) ? `<button class="btn" id="clear-jobs">Clear finished</button>` : ""}</div><div class="jobs">${jobs.map(jobRow).join("")}</div></section>` : "";
    const busy = Opt.uploading && `Loading ${Opt.uploading}…`;
    if (!src.length) return `${dropHTML("drop", jobs.length ? "Drop more files" : "Drop GIFs or pictures", "GIF, PNG or JPEG, as many as you want", busy)}${results}`;
    return `<div class="work"><section class="list">
        <div class="srcs">${src.map((x, i) => `<div class="src"><img src="${media(x.token)}" alt=""><div><b>${esc(x.name)}</b><span>${x.width}×${x.height}${x.frames > 1 ? `, ${x.frames} frames` : ""}, ${bytes(x.bytes)}</span></div><button class="btn icon" data-rm="${i}" title="Take out of the list">${svg("x")}</button></div>`).join("")}</div>
        <button class="more" id="drop">${busy || "Add more files"}</button>${results}
      </section>
      <aside class="limits">
        ${both ? seg("otab", [["gif", `GIFs ${gifs}`], ["image", `Pictures ${src.length - gifs}`]], tab) : `<h2>${tab === "gif" ? "GIF" : "Picture"} limits</h2>`}
        ${tab === "gif" ? `${field("Largest file", "", presets("mb", [2, 5, 8, 0], o.mb, v => v ? v + " MB" : "Any") + custom("mb", o.mb, 0.5, "MB", "Largest GIF in MB"))}
        ${field("Longest side", "", presets("px", [850, 640, 480, 0], o.px, v => v || "Same") + custom("px", o.px, 10, "px", "Longest GIF side in pixels"))}
        ${field("Only this stretch", "In seconds. Empty keeps all of it.", `<input class="input num" id="start" aria-label="From" placeholder="from" value="${esc(o.start)}"><input class="input num" id="end" aria-label="To" placeholder="to" value="${esc(o.end)}">`)}` : `
        ${field("Largest file", "Any only recompresses, without losing anything.", presets("imb", [0.5, 1, 2, 0], o.imb, v => v ? v + " MB" : "Any") + custom("imb", o.imb, 0.1, "MB", "Largest picture in MB"))}
        ${field("Longest side", "", presets("ipx", [1920, 1280, 800, 0], o.ipx, v => v || "Same") + custom("ipx", o.ipx, 10, "px", "Longest picture side in pixels"))}
        ${field("Format", "JPEG for photos, PNG for screens and transparency.", seg("ifmt", [["", "Same"], ["png", "PNG"], ["jpeg", "JPEG"]], o.fmt))}`}
        ${field("Colors", "Sharp for interfaces, gradients for photos and video.", seg("odither", DITHER, o.dither))}
        <button class="btn primary start" id="run">Optimize ${src.length === 1 ? "it" : `${src.length} files`}</button>
      </aside></div>`;
  },
  bind() {
    dropZone($("#drop"), ACCEPT.optimize, true, fs => Opt.upload(fs));
    $$("[data-rm]").forEach(b => b.onclick = () => { Opt.sources.splice(+b.dataset.rm, 1); render(true); });
    bindSeg(document, "otab", v => { Opt.read(); Opt.tab = v; render(true); });
    $$("[data-preset]").forEach(p => p.onclick = e => {
      const b = e.target.closest("button"); if (!b) return;
      $("#" + p.dataset.preset).value = b.dataset.v;
      $$("button", p).forEach(x => x.classList.toggle("on", x === b));
      Opt.read();
    });
    ["mb", "px", "start", "end", "imb", "ipx"].forEach(id => { const el = $("#" + id); if (el) el.oninput = () => Opt.read(); });
    bindSeg(document, "odither", v => { Opt.limits().dither = +v; });
    bindSeg(document, "ifmt", v => { Opt.limits().fmt = v; });
    const run = $("#run");
    if (run) run.onclick = async () => {
      const body = { sources: Opt.sources.map(x => x.token), ...Opt.read() }, o = Opt.limits();
      saveSettings({ optimizeMB: o.mb, optimizePx: o.px, imageMB: o.imb, imagePx: o.ipx, imageFormat: o.fmt, optimizeDither: +o.dither });
      const r = await act(() => api("POST", "/api/optimize", body));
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
