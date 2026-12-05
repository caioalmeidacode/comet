"use strict";

const VideoEd = {
  src: null,
  trim: null,
  cuts: [],
  sel: null,
  crop: null,
  cropMode: false,
  thumbs: [],
  job: null,
  out: null,
  loading: false,

  dur() { return this.src ? Math.max(1, this.src.duration) : 1; },

  defaults() {
    const s = S.st.settings;
    this.out ||= { format: "mp4", maxPx: 0, quality: 0.12, mute: false, volume: 1, fps: 15, mb: s.optimizeMB, dither: s.optimizeDither };
    return this.out;
  },

  reset(src) {
    this.pos = 0;
    this.src = src; this.trim = { from: 0, to: src ? src.duration : 0 }; this.cuts = []; this.sel = null;
    this.crop = null; this.cropMode = false; this.thumbs = []; this.job = null;
  },

  async open(id) {
    const r = await act(() => api("GET", `/api/files/${id}`));
    if (!r) return;
    if (r.type !== "video") { toast("Escolha um arquivo de vídeo.", "error"); return; }
    this.reset(r);
    go("video");
  },

  async upload(files) {
    if (!files.length) return;
    this.loading = true; render(true);
    const r = await act(() => upload(files[0]));
    this.loading = false;
    if (r && r.type !== "video") toast(`${r.name} não tem vídeo.`, "error");
    else if (r) this.reset(r);
    render(true);
  },

  keep() {
    const out = [];
    let at = this.trim.from;
    const cuts = this.cuts.filter(c => c.to > this.trim.from && c.from < this.trim.to).sort((a, b) => a.from - b.from);
    for (const c of cuts) {
      if (c.from > at) out.push({ from: Math.round(at), to: Math.round(Math.min(c.from, this.trim.to)) });
      at = Math.max(at, c.to);
    }
    if (at < this.trim.to) out.push({ from: Math.round(at), to: Math.round(this.trim.to) });
    return out.filter(s => s.to - s.from >= 20);
  },

  length() { return this.keep().reduce((a, s) => a + s.to - s.from, 0); },

  skip(ms) {
    if (ms < this.trim.from) return this.trim.from;
    for (const c of this.cuts) if (ms >= c.from && ms < c.to) return c.to;
    return ms;
  },
};

function vtPct(ms) { return (ms / VideoEd.dur() * 100).toFixed(3) + "%"; }

function videoTimeline() {
  const v = VideoEd;
  return `<div class="vt" id="vt">
    <div class="vt-thumbs">${v.thumbs.map(t => `<img src="${t}" alt="">`).join("")}</div>
    <div class="vt-shade" style="left:0;width:${vtPct(v.trim.from)}"></div>
    <div class="vt-shade" style="left:${vtPct(v.trim.to)};right:0"></div>
    ${v.cuts.map((c, i) => `<div class="vt-cut" style="left:${vtPct(c.from)};width:${vtPct(c.to - c.from)}"><button data-uncut="${i}" title="Desfazer corte">${svg("x")}</button></div>`).join("")}
    ${v.sel ? `<div class="vt-sel" style="left:${vtPct(Math.min(v.sel.a, v.sel.b))};width:${vtPct(Math.abs(v.sel.b - v.sel.a))}"></div>` : ""}
    <div class="vt-handle" data-h="from" style="left:${vtPct(v.trim.from)}"></div>
    <div class="vt-handle" data-h="to" style="left:${vtPct(v.trim.to)}"></div>
    <div class="vt-head" id="vt-head" style="left:0"></div>
  </div>`;
}

view("video", {
  label: "Vídeo", icon: "video", wide: true,
  html() {
    const v = VideoEd, o = v.defaults();
    if (!v.src) {
      const picks = S.st.library.filter(i => i.type === "video").slice(0, 12);
      return `
      <div class="page-head"><div><h1>Vídeo</h1><div class="sub">Corte o começo e o fim, tire trechos do meio, recorte o quadro e exporte em MP4 ou GIF.</div></div></div>
      <div class="panel">
        <div class="drop" id="vdrop">${svg("upload")}<b>Solte um vídeo aqui</b>ou clique para procurar (MP4, MOV, MKV, AVI, WMV)${v.loading ? `<div class="phase"><span class="dot live"></span>Carregando…</div>` : ""}</div>
        ${picks.length ? `<div class="head2" style="margin:18px 0 0"><span class="muted">Ou da biblioteca</span></div><div class="gifs small">${picks.map(card).join("")}</div>` : ""}
      </div>`;
    }
    const len = v.length();
    const job = v.job && S.jobs[v.job];
    const running = job && !job.done;
    return `
    <div class="page-head"><div><h1>Vídeo</h1><div class="sub mono">${esc(v.src.name)} · ${v.src.width}×${v.src.height} · ${secs(v.src.duration)}${v.src.audio ? " · com som" : " · sem som"}</div></div>
      <button class="btn" id="vchange">${svg("refresh")}Trocar</button></div>
    <div class="ved">
      <div class="panel">
        <div class="stage ${v.cropMode ? "cropping" : ""}" id="stage">
          <video id="vid" src="${media(v.src.token)}" preload="auto" playsinline></video>
          <div class="crop-layer" id="crop-layer">${v.crop ? `<div class="crop-box" id="crop-box"></div>` : ""}</div>
          <div class="no-preview" id="nopv" hidden>${svg("alert")}O navegador não consegue mostrar esse vídeo, mas dá para exportar mesmo assim.</div>
        </div>
        <div class="transport">
          <button class="btn icon" id="vplay" title="Tocar (espaço)">${svg("play")}</button>
          <span class="mono tc" id="vtime">0:00.00</span><span class="muted mono">/ ${stamp(v.src.duration)}</span>
          <span class="grow"></span>
          <button class="btn sm" id="mark-in" title="Começa aqui">${svg("chevronLeft")}Início aqui</button>
          <button class="btn sm" id="mark-out" title="Termina aqui">Fim aqui</button>
          <button class="btn sm" id="vcut" ${v.sel ? "" : "disabled"}>${svg("scissors")}Tirar seleção</button>
          <button class="btn sm ${v.cropMode ? "primary" : ""}" id="vcrop">${svg("crop")}${v.cropMode ? "Pronto" : "Recortar quadro"}</button>
          ${v.crop ? `<button class="btn sm ghost" id="vuncrop">Sem recorte</button>` : ""}
        </div>
        ${videoTimeline()}
        <div class="hint" style="margin-top:8px">Arraste as alças brancas para cortar o começo e o fim. Arraste sobre a faixa para selecionar um trecho do meio e clique em <b>Tirar seleção</b>. ${v.cropMode ? "Arraste sobre o vídeo para escolher a área." : ""}</div>
      </div>
      <div class="panel">
        <h3>Exportar</h3>
        <div class="facts two">
          <div class="fact"><span>Duração final</span><b>${secs(len)}</b></div>
          <div class="fact"><span>Quadro</span><b>${v.crop ? `${v.crop.w}×${v.crop.h}` : `${v.src.width}×${v.src.height}`}</b></div>
        </div>
        <div class="field-row"><div class="fl">Formato</div>${seg("vfmt", [["mp4", "MP4"], ["gif", "GIF"]], o.format)}</div>
        <div class="field-row"><div><div class="fl">Lado máximo</div><div class="fd">largura ou altura, em pixels</div></div>${presets("vpx", [0, 1920, 1280, 854], o.maxPx, x => x || "orig.")}</div>
        ${o.format === "mp4" ? `
        <div class="field-row"><div class="fl">Qualidade</div>${seg("vq2", [[0.06, "Leve"], [0.12, "Padrão"], [0.22, "Alta"]], o.quality)}</div>
        ${v.src.audio ? `<div class="field-row"><div class="row" style="width:100%"><div class="fl">Som</div><span class="grow"></span>${sw("vmute", !o.mute)}</div>
          ${o.mute ? "" : `<div class="row" style="width:100%"><span class="muted">Volume</span><input type="range" id="vvol" min="0" max="2" step="0.05" value="${o.volume}" class="range"><span class="mono" id="vvol-l">${Math.round(o.volume * 100)}%</span></div>`}</div>` : ""}` : `
        <div class="field-row"><div class="fl">Quadros por segundo</div>${seg("vfps", [[10, "10"], [15, "15"], [20, "20"], [30, "30"]], o.fps)}</div>
        <div class="field-row"><div><div class="fl">Tamanho máximo</div><div class="fd">0 deixa sem limite</div></div>${presets("vmb", [2, 5, 8, 0], o.mb, x => x ? x + " MB" : "∞")}</div>
        <div class="field-row"><div class="fl">Cores</div>${seg("vdither", DITHER, o.dither)}</div>`}
        <div class="go-row"><button class="btn primary" id="vexport" ${running || len < 100 ? "disabled" : ""}>${svg("arrow")}Exportar ${o.format.toUpperCase()}</button></div>
        ${job ? `<div class="jobs">${jobRow(job)}</div>` : ""}
      </div>
    </div>`;
  },
  bind() {
    const v = VideoEd, o = v.defaults();
    if (!v.src) {
      dropZone($("#vdrop"), ACCEPT.video, false, fs => v.upload(fs));
      return;
    }
    $("#vchange").onclick = () => { v.reset(null); render(true); };
    const vid = $("#vid"), head = $("#vt-head"), vt = $("#vt");
    const now = () => vid.currentTime * 1000;
    const tick = () => {
      if (!vid.isConnected) return;
      let t = now();
      if (!vid.paused) {
        const sk = v.skip(t);
        if (sk !== t) { vid.currentTime = sk / 1000; t = sk; }
        if (t >= v.trim.to) { vid.pause(); vid.currentTime = v.trim.from / 1000; t = v.trim.from; }
      }
      if (vid.readyState > 0) v.pos = t;
      head.style.left = vtPct(t);
      $("#vtime").textContent = stamp(t);
      $("#vplay").innerHTML = svg(vid.paused ? "play" : "pause");
      requestAnimationFrame(tick);
    };
    requestAnimationFrame(tick);
    vid.onerror = () => { if (vid.isConnected && !vid.videoWidth && vid.error && vid.error.code !== 1) $("#nopv").hidden = false; };
    vid.onloadeddata = () => { $("#nopv").hidden = true; };
    vid.onloadedmetadata = () => {
      if (v.pos) vid.currentTime = v.pos / 1000;
      if (!v.thumbs.length) makeThumbs();
      placeCrop();
    };
    const toggle = () => {
      if (vid.paused) { if (now() >= v.trim.to - 30 || now() < v.trim.from) vid.currentTime = v.trim.from / 1000; vid.play().catch(() => { }); }
      else vid.pause();
    };
    $("#vplay").onclick = toggle;
    vid.onclick = () => { if (!v.cropMode) toggle(); };
    $("#mark-in").onclick = () => { v.trim.from = Math.min(now(), v.trim.to - 100); render(true); };
    $("#mark-out").onclick = () => { v.trim.to = Math.max(now(), v.trim.from + 100); render(true); };
    $("#vcut").onclick = () => {
      if (!v.sel) return;
      const a = Math.min(v.sel.a, v.sel.b), b = Math.max(v.sel.a, v.sel.b);
      v.cuts.push({ from: a, to: b }); v.sel = null; render(true);
    };
    $$("[data-uncut]").forEach(b => b.onclick = e => { e.stopPropagation(); v.cuts.splice(+b.dataset.uncut, 1); render(true); });
    $("#vcrop").onclick = () => { v.cropMode = !v.cropMode; vid.pause(); render(true); };
    const unc = $("#vuncrop");
    if (unc) unc.onclick = () => { v.crop = null; render(true); };

    const msAt = e => { const r = vt.getBoundingClientRect(); return Math.min(v.dur(), Math.max(0, (e.clientX - r.left) / r.width * v.dur())); };
    vt.onpointerdown = e => {
      if (e.target.closest("[data-uncut]")) return;
      const h = e.target.closest(".vt-handle");
      vt.setPointerCapture(e.pointerId);
      const start = msAt(e);
      let moved = false;
      vt.onpointermove = ev => {
        const t = msAt(ev);
        if (h) {
          if (h.dataset.h === "from") v.trim.from = Math.min(t, v.trim.to - 100);
          else v.trim.to = Math.max(t, v.trim.from + 100);
          h.style.left = vtPct(v.trim[h.dataset.h]);
          vid.currentTime = v.trim[h.dataset.h] / 1000;
        } else if (Math.abs(t - start) > v.dur() * 0.004) {
          moved = true;
          v.sel = { a: start, b: t };
          let el = $(".vt-sel", vt);
          if (!el) { el = document.createElement("div"); el.className = "vt-sel"; vt.insertBefore(el, $(".vt-handle", vt)); }
          el.style.left = vtPct(Math.min(start, t)); el.style.width = vtPct(Math.abs(t - start));
        }
      };
      vt.onpointerup = () => {
        vt.onpointermove = vt.onpointerup = null;
        if (h || moved) { render(true); return; }
        v.sel = null;
        vid.currentTime = v.skip(start) / 1000;
        render(true);
      };
    };

    function box() {
      const r = vid.getBoundingClientRect(), sr = $("#stage").getBoundingClientRect();
      const vw = vid.videoWidth || v.src.width, vh = vid.videoHeight || v.src.height;
      const s = Math.min(r.width / vw, r.height / vh);
      const w = vw * s, h = vh * s;
      return { x: r.left - sr.left + (r.width - w) / 2, y: r.top - sr.top + (r.height - h) / 2, w, h, k: v.src.width / w };
    }
    function placeCrop() {
      const el = $("#crop-box");
      if (!el || !v.crop) return;
      const b = box(), k = b.k;
      Object.assign(el.style, { left: b.x + v.crop.x / k + "px", top: b.y + v.crop.y / k + "px", width: v.crop.w / k + "px", height: v.crop.h / k + "px" });
    }
    placeCrop();
    const layer = $("#crop-layer");
    if (v.cropMode) layer.onpointerdown = e => {
      const b = box(), sr = $("#stage").getBoundingClientRect();
      const pt = ev => [Math.min(b.w, Math.max(0, ev.clientX - sr.left - b.x)), Math.min(b.h, Math.max(0, ev.clientY - sr.top - b.y))];
      const [x0, y0] = pt(e);
      layer.setPointerCapture(e.pointerId);
      layer.onpointermove = ev => {
        const [x1, y1] = pt(ev);
        const k = b.k;
        v.crop = { x: Math.round(Math.min(x0, x1) * k), y: Math.round(Math.min(y0, y1) * k), w: Math.round(Math.abs(x1 - x0) * k), h: Math.round(Math.abs(y1 - y0) * k) };
        if (!$("#crop-box")) layer.innerHTML = `<div class="crop-box" id="crop-box"></div>`;
        placeCrop();
      };
      layer.onpointerup = () => {
        layer.onpointermove = layer.onpointerup = null;
        if (v.crop && (v.crop.w < 16 || v.crop.h < 16)) v.crop = null;
        render(true);
      };
    };

    async function makeThumbs() {
      const n = 14, out = [];
      const probe = document.createElement("video");
      probe.src = vid.src; probe.muted = true; probe.preload = "auto";
      await new Promise(r => { probe.onloadeddata = r; probe.onerror = r; });
      if (!probe.videoWidth) return;
      const c = document.createElement("canvas");
      c.height = 54; c.width = Math.round(54 * probe.videoWidth / probe.videoHeight);
      const ctx = c.getContext("2d");
      for (let i = 0; i < n; i++) {
        probe.currentTime = (i + 0.5) / n * probe.duration;
        await new Promise(r => { probe.onseeked = r; setTimeout(r, 1500); });
        ctx.drawImage(probe, 0, 0, c.width, c.height);
        out.push(c.toDataURL("image/jpeg", 0.7));
      }
      if (VideoEd.src && vid.src === probe.src) {
        VideoEd.thumbs = out;
        const strip = $(".vt-thumbs");
        if (strip) strip.innerHTML = out.map(t => `<img src="${t}" alt="">`).join("");
      }
    }

    bindSeg(document, "vfmt", x => { o.format = x; render(true); });
    bindSeg(document, "vq2", x => { o.quality = +x; });
    bindSeg(document, "vfps", x => { o.fps = +x; });
    bindSeg(document, "vdither", x => { o.dither = +x; });
    $$("[data-preset]").forEach(p => p.onclick = e => {
      const b = e.target.closest("button"); if (!b) return;
      $$("button", p).forEach(x => x.classList.toggle("on", x === b));
      if (p.dataset.preset === "vpx") o.maxPx = +b.dataset.v;
      if (p.dataset.preset === "vmb") o.mb = +b.dataset.v;
    });
    bindSwitch("vmute", on => { o.mute = !on; render(true); });
    const vol = $("#vvol");
    if (vol) vol.oninput = () => { o.volume = +vol.value; $("#vvol-l").textContent = Math.round(o.volume * 100) + "%"; };
    $("#vexport").onclick = async () => {
      const edit = { keep: v.keep(), crop: v.crop, maxPx: o.maxPx, mute: o.mute, volume: o.volume, quality: o.quality, fps: o.format === "gif" ? o.fps : 0 };
      const r = await act(() => api("POST", "/api/video/export", { source: v.src.token, edit, format: o.format, gif: { maxBytes: Math.round(o.mb * 1e6), maxPx: o.maxPx, dither: o.dither } }));
      if (r) { S.jobs[r.id] ||= r; v.job = r.id; render(true); }
    };
    bindJobs(document);
    this.key = e => {
      if (e.target.closest("input")) return;
      if (e.code === "Space") { e.preventDefault(); toggle(); }
      if (e.key === "i" || e.key === "[") $("#mark-in").click();
      if (e.key === "o" || e.key === "]") $("#mark-out").click();
      if ((e.key === "Delete" || e.key === "Backspace") && v.sel) $("#vcut").click();
    };
    document.onkeydown = this.key;
  },
  leave() { document.onkeydown = null; const vid = $("#vid"); if (vid) vid.pause(); },
  onJob(j, prev) { if (j.id === VideoEd.job && j.done && !(prev && prev.done)) render(true); },
});
