"use strict";

const AudioEd = {
  t: null,
  L: null,
  R: null,
  peaks: null,
  view: { s: 0, e: 1 },
  sel: null,
  cur: 0,
  mode: "fill",
  last: null,
  loading: false,
  busy: false,
  ctx: null,
  node: null,
  buf: null,
  bufVersion: 0,
  playing: null,
  job: null,

  frames() { return this.L ? this.L.length : 0; },
  rate() { return this.t ? this.t.rate : 48000; },
  ms(f) { return f / this.rate() * 1000; },

  async open(id) {
    this.stop();
    go("audio");
    this.loading = true; this.t = null; this.L = this.R = null; render(true);
    const t = await act(() => api("POST", "/api/audio/open", { source: id }));
    if (t) await this.load(t);
    this.loading = false;
    render(true);
  },

  async upload(files) {
    if (!files.length) return;
    this.loading = true; render(true);
    const r = await act(() => upload(files[0]));
    if (!r) { this.loading = false; render(true); return; }
    if (r.type !== "audio" && !(r.type === "video" && r.audio)) { toast(`${r.name} não tem áudio.`, "error"); this.loading = false; render(true); return; }
    await this.open(r.token);
  },

  async pcm(from, to) {
    const r = await fetch(`/api/audio/${this.t.id}/pcm?from=${from}&to=${to}`, { headers: { "X-Looking-Glass": TOKEN } });
    if (!r.ok) throw new Error("Não foi possível ler o áudio.");
    const n = +r.headers.get("X-Frames"), v = +r.headers.get("X-Version");
    const all = new Float32Array(await r.arrayBuffer());
    return { L: all.subarray(0, n), R: all.subarray(n, 2 * n), version: v };
  },

  async load(t) {
    this.t = t;
    const d = await act(() => this.pcm(0, t.frames));
    if (!d) { this.t = null; return; }
    this.L = new Float32Array(d.L); this.R = new Float32Array(d.R);
    this.t.version = d.version;
    this.view = { s: 0, e: this.frames() };
    this.sel = null; this.cur = 0; this.last = null; this.buf = null;
    this.mipmap();
  },

  mipmap() {
    const B = 256, n = Math.ceil(this.frames() / B);
    const mn = new Float32Array(n), mx = new Float32Array(n);
    const L = this.L, R = this.R;
    for (let i = 0; i < n; i++) {
      let lo = 1, hi = -1;
      const end = Math.min(L.length, (i + 1) * B);
      for (let k = i * B; k < end; k++) {
        const a = L[k], b = R[k];
        if (a < lo) lo = a; if (a > hi) hi = a;
        if (b < lo) lo = b; if (b > hi) hi = b;
      }
      mn[i] = lo; mx[i] = hi;
    }
    this.peaks = { B, mn, mx };
  },

  async apply(ch) {
    if (!ch) return;
    if (ch.version === this.t.version) { this.t.undo = ch.undo; this.t.redo = ch.redo; return; }
    const d = await this.pcm(ch.at, ch.at + ch.inserted);
    if (d.version !== ch.version || this.frames() - ch.removed + ch.inserted !== ch.frames) { await this.load({ ...this.t, frames: ch.frames }); }
    else {
      const n = ch.frames;
      const mk = (old, ins) => {
        const out = new Float32Array(n);
        out.set(old.subarray(0, ch.at), 0);
        out.set(ins, ch.at);
        out.set(old.subarray(ch.at + ch.removed), ch.at + ch.inserted);
        return out;
      };
      this.L = mk(this.L, d.L); this.R = mk(this.R, d.R);
      this.mipmap();
    }
    this.t.version = ch.version; this.t.frames = ch.frames; this.t.undo = ch.undo; this.t.redo = ch.redo;
    this.buf = null;
    const delta = ch.inserted - ch.removed;
    const shift = f => f >= ch.at + ch.removed ? f + delta : f > ch.at ? ch.at : f;
    if (this.view.e > this.frames()) { this.view.e = this.frames(); this.view.s = Math.max(0, this.view.e - (this.view.e - this.view.s)); }
    this.cur = Math.min(shift(this.cur), this.frames());
    if (ch.note && !ch.options) toast(ch.note);
    this.last = ch;
  },

  async run(path, body) {
    if (this.busy) return;
    this.stop();
    this.busy = true; this.sync();
    const ch = await act(() => api("POST", `/api/audio/${this.t.id}/${path}`, body));
    try { await this.apply(ch); } catch (e) { toast(e.message, "error"); }
    if (ch && path === "censor") {
      this.sel = { a: body.a, b: body.b };
      this.fillLen = body.b - body.a;
    } else if (ch && path === "edit" && body.op === "delete") {
      this.sel = null; this.cur = ch.at;
    } else if (ch && path === "edit" && body.op === "keep") {
      this.sel = null; this.cur = 0; this.view = { s: 0, e: this.frames() };
    } else if (ch && (path === "undo" || path === "redo")) {
      this.sel = ch.inserted > 0 ? { a: ch.at, b: ch.at + ch.inserted } : null;
    }
    if (path !== "censor" && path !== "next") this.last = null;
    this.busy = false;
    this.sync(); this.draw();
  },

  selRange() {
    if (!this.sel) return null;
    const a = Math.max(0, Math.round(Math.min(this.sel.a, this.sel.b))), b = Math.min(this.frames(), Math.round(Math.max(this.sel.a, this.sel.b)));
    return b - a > 0 ? { a, b } : null;
  },

  audioBuffer() {
    if (this.buf && this.bufVersion === this.t.version) return this.buf;
    if (!this.ctx) {
      try { this.ctx = new AudioContext({ sampleRate: this.rate() }); } catch { this.ctx = new AudioContext(); }
    }
    const b = this.ctx.createBuffer(2, this.frames(), this.rate());
    b.copyToChannel(this.L, 0); b.copyToChannel(this.R, 1);
    this.buf = b; this.bufVersion = this.t.version;
    return b;
  },

  play(from, to) {
    this.stop();
    if (!this.frames()) return;
    const b = this.audioBuffer();
    if (this.ctx.state === "suspended") this.ctx.resume();
    from = Math.max(0, Math.min(from, this.frames() - 1));
    to = Math.min(this.frames(), to ?? this.frames());
    const src = this.ctx.createBufferSource();
    src.buffer = b; src.connect(this.ctx.destination);
    src.start(0, from / this.rate(), (to - from) / this.rate());
    this.node = src;
    this.playing = { from, to, at: this.ctx.currentTime };
    src.onended = () => { if (this.node === src) { this.cur = this.pos(); this.node = null; this.playing = null; this.sync(); this.draw(); } };
    this.sync();
    const loop = () => { if (!this.playing) return; this.draw(); requestAnimationFrame(loop); };
    requestAnimationFrame(loop);
  },

  pos() {
    if (!this.playing) return this.cur;
    return Math.min(this.playing.to, this.playing.from + (this.ctx.currentTime - this.playing.at) * this.rate());
  },

  stop() {
    if (this.node) {
      const n = this.node; this.node = null;
      try { n.stop(); } catch { }
      this.cur = this.pos();
    }
    this.playing = null;
  },

  toggle() {
    if (this.playing) { this.stop(); this.sync(); this.draw(); return; }
    const r = this.selRange();
    if (r && (this.cur < r.a || this.cur >= r.b)) this.play(r.a, r.b);
    else this.play(this.cur, r ? r.b : this.frames());
  },

  around(r) {
    if (!r) return;
    const pad = Math.round(this.rate() * 2.5);
    this.play(Math.max(0, r.a - pad), Math.min(this.frames(), r.b + pad));
  },

  sync() {
    const r = this.selRange(), has = !!r;
    $$("[data-need-sel]").forEach(b => b.disabled = !has || this.busy);
    const set = (id, on) => { const el = $("#" + id); if (el) el.disabled = !on || this.busy; };
    set("a-undo", this.t && this.t.undo); set("a-redo", this.t && this.t.redo);
    set("a-next", this.last && this.last.options > 1);
    const pl = $("#a-play"); if (pl) pl.innerHTML = svg(this.playing ? "pause" : "play");
    const info = $("#a-sel");
    if (info) info.innerHTML = r ? `<b>${stamp(this.ms(r.a))}</b> → <b>${stamp(this.ms(r.b))}</b> <span class="muted">· ${nf(this.ms(r.b - r.a) / 1000, 2)} s</span>` : `<span class="muted">Arraste sobre a onda para selecionar o trecho</span>`;
    const res = $("#a-result");
    if (res) {
      const l = this.last;
      res.innerHTML = l && l.options ? `${svg("shine")}<span>${esc(l.note)}</span><span class="grow"></span><button class="btn sm" id="a-hear2">${svg("play")}Ouvir</button><button class="btn sm" id="a-next2" ${l.options > 1 ? "" : "disabled"}>${svg("refresh")}Outra opção</button>` : "";
      res.hidden = !(l && l.options);
      const h2 = $("#a-hear2"); if (h2) h2.onclick = () => this.around(this.selRange());
      const n2 = $("#a-next2"); if (n2) n2.onclick = () => this.run("next");
    }
    const st = $("#a-status"); if (st) st.innerHTML = this.busy ? `<span class="dot live"></span>Processando…` : "";
  },

  x2f(x, w) { return this.view.s + x / w * (this.view.e - this.view.s); },
  f2x(f, w) { return (f - this.view.s) / (this.view.e - this.view.s) * w; },

  draw() {
    const cv = $("#wave"); if (!cv || !this.L) return;
    const dpr = window.devicePixelRatio || 1;
    const W = Math.round(cv.clientWidth * dpr), H = Math.round(cv.clientHeight * dpr);
    if (cv.width !== W || cv.height !== H) { cv.width = W; cv.height = H; }
    const g = cv.getContext("2d");
    g.clearRect(0, 0, W, H);
    const top = 22 * dpr, mid = top + (H - top) / 2, amp = (H - top) / 2 - 4 * dpr;
    const r = this.selRange();
    if (r) {
      const x0 = this.f2x(r.a, W), x1 = this.f2x(r.b, W);
      g.fillStyle = "rgba(255,255,255,.09)"; g.fillRect(x0, top, x1 - x0, H - top);
      g.fillStyle = "#fff"; g.fillRect(x0, top, Math.max(1, dpr), H - top); g.fillRect(x1 - dpr, top, Math.max(1, dpr), H - top);
    }
    const l = this.last;
    if (l && l.options && l.donor >= 0) {
      const len = this.fillLen || l.inserted;
      const x0 = this.f2x(l.donor, W);
      const dx = this.f2x(l.donor + len, W) - x0;
      g.setLineDash([4 * dpr, 4 * dpr]); g.strokeStyle = "rgba(255,255,255,.55)"; g.lineWidth = dpr;
      g.strokeRect(x0, top + 2 * dpr, Math.max(dx, 2), H - top - 4 * dpr); g.setLineDash([]);
    }
    g.strokeStyle = "rgba(255,255,255,.08)"; g.beginPath(); g.moveTo(0, mid); g.lineTo(W, mid); g.stroke();
    const span = this.view.e - this.view.s, per = span / W;
    const P = this.peaks;
    for (let x = 0; x < W; x++) {
      const f0 = this.view.s + x * per, f1 = f0 + per;
      let lo = 1, hi = -1;
      if (per >= P.B * 2) {
        for (let i = Math.floor(f0 / P.B); i < Math.min(P.mn.length, Math.ceil(f1 / P.B)); i++) { if (P.mn[i] < lo) lo = P.mn[i]; if (P.mx[i] > hi) hi = P.mx[i]; }
      } else {
        for (let k = Math.floor(f0); k < Math.min(this.L.length, Math.max(Math.floor(f0) + 1, Math.ceil(f1))); k++) {
          const a = this.L[k], b = this.R[k];
          if (a < lo) lo = a; if (a > hi) hi = a; if (b < lo) lo = b; if (b > hi) hi = b;
        }
      }
      if (hi < lo) continue;
      const inSel = r && f0 >= r.a && f0 < r.b;
      g.fillStyle = inSel ? "#fff" : "rgba(255,255,255,.62)";
      const y0 = mid - hi * amp, y1 = mid - lo * amp;
      g.fillRect(x, y0, 1, Math.max(1, y1 - y0));
    }
    g.fillStyle = "rgba(255,255,255,.35)"; g.font = `${10 * dpr}px "Geist Mono", monospace`;
    const secsSpan = span / this.rate();
    const step = [0.01, 0.05, 0.1, 0.25, 0.5, 1, 2, 5, 10, 15, 30, 60, 120, 300].find(s => secsSpan / s <= W / (90 * dpr)) || 600;
    for (let t = Math.ceil(this.view.s / this.rate() / step) * step; t * this.rate() < this.view.e; t += step) {
      const x = this.f2x(t * this.rate(), W);
      g.fillRect(x, 0, Math.max(1, dpr), 6 * dpr);
      g.fillText(stamp(t * 1000).replace(/\.00$/, ""), x + 4 * dpr, 13 * dpr);
    }
    const px = this.f2x(this.pos(), W);
    g.fillStyle = "#fff"; g.fillRect(px, top - 4 * dpr, Math.max(1, 1.5 * dpr), H - top + 4 * dpr);
    const tc = $("#a-time"); if (tc) tc.textContent = stamp(this.ms(this.pos()));
    this.drawMini();
  },

  drawMini() {
    const cv = $("#mini"); if (!cv || !this.peaks) return;
    const dpr = window.devicePixelRatio || 1;
    const W = Math.round(cv.clientWidth * dpr), H = Math.round(cv.clientHeight * dpr);
    if (cv.width !== W || cv.height !== H) { cv.width = W; cv.height = H; this.miniCache = null; }
    const g = cv.getContext("2d");
    if (!this.miniCache || this.miniVersion !== this.t.version) {
      g.clearRect(0, 0, W, H);
      const P = this.peaks, per = P.mn.length / W;
      g.fillStyle = "rgba(255,255,255,.35)";
      for (let x = 0; x < W; x++) {
        let lo = 1, hi = -1;
        for (let i = Math.floor(x * per); i < Math.min(P.mn.length, Math.ceil((x + 1) * per)); i++) { if (P.mn[i] < lo) lo = P.mn[i]; if (P.mx[i] > hi) hi = P.mx[i]; }
        if (hi >= lo) g.fillRect(x, H / 2 - hi * H / 2, 1, Math.max(1, (hi - lo) * H / 2));
      }
      this.miniCache = g.getImageData(0, 0, W, H); this.miniVersion = this.t.version;
    } else g.putImageData(this.miniCache, 0, 0);
    const n = this.frames(), x0 = this.view.s / n * W, x1 = this.view.e / n * W;
    g.fillStyle = "rgba(255,255,255,.1)"; g.fillRect(x0, 0, x1 - x0, H);
    g.strokeStyle = "rgba(255,255,255,.7)"; g.lineWidth = dpr; g.strokeRect(x0 + 0.5, 0.5, Math.max(2, x1 - x0 - 1), H - 1);
    g.fillStyle = "#fff"; g.fillRect(this.pos() / n * W, 0, dpr, H);
  },

  zoom(factor, at) {
    const n = this.frames(), span = this.view.e - this.view.s;
    const ns = Math.min(n, Math.max(this.rate() * 0.02, span * factor));
    at ??= (this.view.s + this.view.e) / 2;
    const k = (at - this.view.s) / span;
    let s = at - ns * k;
    s = Math.max(0, Math.min(n - ns, s));
    this.view = { s, e: s + ns };
    this.draw();
  },

  pan(delta) {
    const n = this.frames(), span = this.view.e - this.view.s;
    const s = Math.max(0, Math.min(n - span, this.view.s + delta));
    this.view = { s, e: s + span };
    this.draw();
  },
};

view("audio", {
  label: "Áudio", icon: "wave", wide: true,
  html() {
    const a = AudioEd;
    if (!a.t) {
      const picks = S.st.library.filter(i => i.type === "audio" || i.type === "video").slice(0, 12);
      return `
      <div class="page-head"><div><h1>Áudio</h1><div class="sub">Abra uma música, um podcast ou o som de um vídeo. Selecione um palavrão e censure: o <b>Preencher</b> procura na própria música um trecho que encaixa e costura os dois lados sem emenda.</div></div></div>
      <div class="panel">
        <div class="drop" id="adrop">${svg("upload")}<b>Solte um áudio aqui</b>ou clique para procurar (MP3, WAV, M4A, FLAC, WMA, ou o som de um vídeo)${a.loading ? `<div class="phase"><span class="dot live"></span>Abrindo e decodificando…</div>` : ""}</div>
        ${picks.length ? `<div class="head2" style="margin:18px 0 0"><span class="muted">Ou da biblioteca</span></div><div class="gifs small">${picks.map(card).join("")}</div>` : ""}
      </div>`;
    }
    const fmt = S.st.settings.audioFormat;
    const job = a.job && S.jobs[a.job];
    return `
    <div class="page-head"><div><h1>Áudio</h1><div class="sub mono">${esc(a.t.name)} · ${secs(a.ms(a.frames()))} · ${nf(a.rate() / 1000, 1)} kHz</div></div>
      <button class="btn" id="achange">${svg("refresh")}Trocar</button></div>
    <div class="panel aed">
      <div class="transport">
        <button class="btn icon" id="a-play" title="Tocar (espaço)">${svg("play")}</button>
        <span class="mono tc" id="a-time">0:00.00</span>
        <div id="a-sel" class="asel"></div>
        <span class="grow"></span>
        <button class="btn sm icon ghost" id="a-zout" title="Afastar">−</button>
        <button class="btn sm icon ghost" id="a-zin" title="Aproximar">+</button>
        <button class="btn sm ghost" id="a-zsel" data-need-sel>Zoom na seleção</button>
        <button class="btn sm ghost" id="a-fit">Ver tudo</button>
      </div>
      <canvas id="wave" class="wave"></canvas>
      <canvas id="mini" class="mini"></canvas>
      <div class="censor">
        <div class="cz">
          <div class="cl">${svg("shine")}Censurar</div>
          ${seg("cmode", [["fill", "Preencher"], ["remove", "Remover"], ["mute", "Silenciar"], ["bleep", "Bipe"]], a.mode)}
          <button class="btn primary" id="a-censor" data-need-sel>Censurar seleção</button>
          <button class="btn" id="a-hear" data-need-sel title="Toca 2,5 s antes e depois">${svg("play")}Ouvir em volta</button>
          <span class="phase" id="a-status"></span>
        </div>
        <div class="hint">${{ fill: "Preencher troca o trecho pela música que tocaria ali, achada em outra parte da faixa, e mantém a duração. Ideal para músicas.", remove: "Remover tira o trecho e emenda os dois lados no ponto em que as ondas combinam. Bom para fala.", mute: "Silenciar abaixa o som do trecho até zero, com entrada e saída suaves.", bleep: "Bipe troca o trecho pelo bipe clássico de TV." }[a.mode]}</div>
        <div class="fillres" id="a-result" hidden></div>
      </div>
      <div class="tools">
        <button class="btn sm" data-op="delete" data-need-sel>${svg("scissors")}Excluir trecho</button>
        <button class="btn sm" data-op="keep" data-need-sel>Manter só a seleção</button>
        <button class="btn sm" data-op="fadein" data-need-sel>${svg("fade")}Entrada suave</button>
        <button class="btn sm" data-op="fadeout" data-need-sel>Saída suave</button>
        <button class="btn sm" data-op="gain" data-v="-3" data-need-sel>${svg("volume")}−3 dB</button>
        <button class="btn sm" data-op="gain" data-v="3" data-need-sel>+3 dB</button>
        <button class="btn sm" data-op="normalize" data-need-sel>Normalizar</button>
        <span class="grow"></span>
        <button class="btn sm icon" id="a-undo" title="Desfazer (Ctrl+Z)">${svg("undo")}</button>
        <button class="btn sm icon" id="a-redo" title="Refazer (Ctrl+Y)">${svg("redo")}</button>
      </div>
    </div>
    <div class="panel aexp">
      <h3>Exportar</h3>
      <div class="row">${seg("afmt", [["mp3", "MP3"], ["m4a", "M4A"], ["wav", "WAV"]], fmt)}<span class="grow"></span><button class="btn primary" id="a-export" ${job && !job.done ? "disabled" : ""}>${svg("arrow")}Exportar ${fmt.toUpperCase()}</button></div>
      ${job ? `<div class="jobs">${jobRow(job)}</div>` : ""}
    </div>`;
  },
  bind() {
    const a = AudioEd;
    if (!a.t) {
      dropZone($("#adrop"), ACCEPT.audio, false, fs => a.upload(fs));
      return;
    }
    $("#achange").onclick = () => { a.stop(); api("DELETE", `/api/audio/${a.t.id}`).catch(() => { }); a.t = null; a.L = a.R = null; render(true); };
    const cv = $("#wave"), mini = $("#mini");
    const fAt = e => { const r = cv.getBoundingClientRect(); return Math.max(0, Math.min(a.frames(), a.x2f(e.clientX - r.left, r.width))); };
    cv.onpointerdown = e => {
      cv.setPointerCapture(e.pointerId);
      const r = cv.getBoundingClientRect(), sel = a.selRange();
      const edge = sel && [sel.a, sel.b].find(f => Math.abs(a.f2x(f, r.width) - (e.clientX - r.left)) < 6);
      const start = fAt(e);
      const anchor = edge !== undefined && edge !== null ? (edge === sel.a ? sel.b : sel.a) : start;
      let moved = edge !== undefined && edge !== null;
      cv.onpointermove = ev => {
        const f = fAt(ev);
        if (!moved && Math.abs(a.f2x(f, r.width) - a.f2x(start, r.width)) < 3) return;
        moved = true;
        a.sel = { a: anchor, b: f };
        a.last = null;
        a.sync(); a.draw();
      };
      cv.onpointerup = () => {
        cv.onpointermove = cv.onpointerup = null;
        if (!moved) { a.sel = null; a.cur = start; if (a.playing) a.play(start); }
        else if (a.selRange()) a.cur = a.selRange().a;
        a.sync(); a.draw();
      };
    };
    cv.onwheel = e => {
      e.preventDefault();
      const r = cv.getBoundingClientRect();
      if (e.shiftKey || Math.abs(e.deltaX) > Math.abs(e.deltaY)) a.pan((e.deltaX || e.deltaY) / r.width * (a.view.e - a.view.s));
      else a.zoom(e.deltaY > 0 ? 1.25 : 0.8, a.x2f(e.clientX - r.left, r.width));
    };
    mini.onpointerdown = e => {
      mini.setPointerCapture(e.pointerId);
      const move = ev => {
        const r = mini.getBoundingClientRect(), span = a.view.e - a.view.s;
        const c = (ev.clientX - r.left) / r.width * a.frames();
        a.pan(c - span / 2 - a.view.s);
      };
      move(e);
      mini.onpointermove = move;
      mini.onpointerup = () => { mini.onpointermove = mini.onpointerup = null; };
    };
    $("#a-play").onclick = () => a.toggle();
    $("#a-zin").onclick = () => a.zoom(0.5, a.pos());
    $("#a-zout").onclick = () => a.zoom(2, a.pos());
    $("#a-fit").onclick = () => { a.view = { s: 0, e: a.frames() }; a.draw(); };
    $("#a-zsel").onclick = () => { const r = a.selRange(); if (!r) return; const pad = (r.b - r.a) * 0.6 + a.rate() * 0.3; a.view = { s: Math.max(0, r.a - pad), e: Math.min(a.frames(), r.b + pad) }; a.draw(); };
    bindSeg(document, "cmode", v => { a.mode = v; render(true); });
    $("#a-censor").onclick = () => { const r = a.selRange(); if (r) a.run("censor", { a: r.a, b: r.b, mode: a.mode }); };
    $("#a-hear").onclick = () => a.around(a.selRange());
    $$("[data-op]").forEach(b => b.onclick = () => { const r = a.selRange(); if (r) a.run("edit", { op: b.dataset.op, a: r.a, b: r.b, value: +(b.dataset.v || 0) }); });
    $("#a-undo").onclick = () => a.run("undo");
    $("#a-redo").onclick = () => a.run("redo");
    bindSeg(document, "afmt", v => saveSettings({ audioFormat: v }).then(() => render(true)));
    $("#a-export").onclick = async () => {
      const r = await act(() => api("POST", `/api/audio/${a.t.id}/export`, { format: S.st.settings.audioFormat }));
      if (r) { S.jobs[r.id] ||= r; a.job = r.id; render(true); }
    };
    bindJobs(document);
    document.onkeydown = e => {
      if (e.target.closest("input")) return;
      const k = e.key.toLowerCase();
      if (e.code === "Space") { e.preventDefault(); a.toggle(); }
      else if ((e.ctrlKey || e.metaKey) && k === "z" && !e.shiftKey) { e.preventDefault(); a.run("undo"); }
      else if ((e.ctrlKey || e.metaKey) && (k === "y" || (k === "z" && e.shiftKey))) { e.preventDefault(); a.run("redo"); }
      else if (k === "delete" && a.selRange()) a.run("edit", { op: "delete", ...a.selRange() });
      else if (k === "enter" && a.selRange()) $("#a-censor").click();
      else if (k === "escape") { a.sel = null; a.sync(); a.draw(); }
    };
    this.ro?.disconnect();
    this.ro = new ResizeObserver(() => a.draw());
    this.ro.observe(cv);
    a.sync();
    requestAnimationFrame(() => a.draw());
  },
  leave() { AudioEd.stop(); document.onkeydown = null; this.ro?.disconnect(); },
  onJob(j, prev) { if (j.id === AudioEd.job && j.done && !(prev && prev.done)) render(true); },
});
