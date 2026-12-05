const Glass = (() => {
  const items = new Set();
  let raf = 0;
  const k = 80 * Math.cos(Math.PI / 6);
  const P = { top: [128, 54], ul: [128 - k, 94], ur: [128 + k, 94], mid: [128, 134], ll: [128 - k, 174], lr: [128 + k, 174], bot: [128, 214] };
  const faces = [
    [["top", "ur", "mid", "ul"], 0.55, 0.22, "ul", "ur"],
    [["ul", "mid", "bot", "ll"], 0.24, 0.1, "ul", "bot"],
    [["mid", "ur", "lr", "bot"], 0.1, 0.03, "mid", "lr"],
  ];
  const hull = ["top", "ur", "lr", "bot", "ll", "ul"];

  function path(ctx, names, shrink = 0) {
    const pts = names.map(n => P[n]);
    const c = pts.reduce((a, p) => [a[0] + p[0] / pts.length, a[1] + p[1] / pts.length], [0, 0]);
    ctx.beginPath();
    pts.forEach(([x, y], i) => {
      const px = c[0] + (x - c[0]) * (1 - shrink), py = c[1] + (y - c[1]) * (1 - shrink);
      i ? ctx.lineTo(px, py) : ctx.moveTo(px, py);
    });
    ctx.closePath();
  }

  function band(ctx, off, width, alpha) {
    ctx.beginPath();
    ctx.moveTo(40 + off, 150); ctx.lineTo(150 + off, 40); ctx.lineTo(150 + off + width, 40); ctx.lineTo(40 + off + width, 150);
    ctx.closePath();
    ctx.fillStyle = `rgba(255,255,255,${alpha})`;
    ctx.fill();
  }

  function draw(it, time) {
    const { cv, ctx, opts } = it;
    const dpr = window.devicePixelRatio || 1;
    const w = cv.clientWidth, h = cv.clientHeight;
    if (!w || !h) return;
    if (cv.width !== Math.round(w * dpr)) { cv.width = Math.round(w * dpr); cv.height = Math.round(h * dpr); }
    const s = Math.min(w, h) / 256;
    ctx.setTransform(dpr * s, 0, 0, dpr * s, dpr * (w / 2 - 128 * s), dpr * (h / 2 - 128 * s));
    ctx.clearRect(0, 0, 256, 256);
    const t = time * 0.001 * (opts.speed || 1) + it.phase;
    ctx.save();
    ctx.translate(0, Math.sin(t * 1.3) * 3);
    for (const [names, a0, a1, from, to] of faces) {
      const g = ctx.createLinearGradient(...P[from], ...P[to]);
      g.addColorStop(0, `rgba(255,255,255,${a0})`); g.addColorStop(1, `rgba(255,255,255,${a1})`);
      path(ctx, names); ctx.fillStyle = g; ctx.fill();
      path(ctx, names, 0.2); ctx.lineWidth = 2; ctx.strokeStyle = `rgba(255,255,255,${a0 * 0.6})`; ctx.stroke();
    }
    ctx.save();
    path(ctx, hull); ctx.clip();
    const cycle = (t * 0.35) % 1;
    const sweep = -170 + cycle * 420;
    band(ctx, 0, 26, 0.4); band(ctx, 38, 8, 0.26);
    band(ctx, sweep, 34, 0.5 * Math.sin(Math.PI * Math.min(1, cycle * 1.4)));
    ctx.restore();
    ctx.lineCap = "round";
    [["ul", 0.75], ["ur", 0.55], ["bot", 0.55]].forEach(([n, a]) => {
      ctx.beginPath(); ctx.moveTo(...P.mid); ctx.lineTo(...P[n]);
      ctx.lineWidth = 4; ctx.strokeStyle = `rgba(255,255,255,${a})`; ctx.stroke();
    });
    path(ctx, hull); ctx.lineJoin = "round"; ctx.lineWidth = 7 * (opts.line || 1); ctx.strokeStyle = "#fff"; ctx.stroke();
    ctx.restore();
  }

  function loop(time) {
    raf = 0;
    for (const it of items) {
      if (!it.cv.isConnected) { items.delete(it); continue; }
      draw(it, time);
    }
    if (items.size && !document.hidden) raf = requestAnimationFrame(loop);
  }

  document.addEventListener("visibilitychange", () => { if (!document.hidden && !raf && items.size) raf = requestAnimationFrame(loop); });

  return {
    attach(cv, opts = {}) {
      const it = { cv, ctx: cv.getContext("2d"), opts, phase: Math.random() * 6 };
      items.add(it);
      if (!raf) raf = requestAnimationFrame(loop);
      return () => items.delete(it);
    },
  };
})();
