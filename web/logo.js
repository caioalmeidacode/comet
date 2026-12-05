const Glass = (() => {
  const items = new Set();
  let raf = 0;
  const C = [[100, 34], [216, 46], [216, 178], [100, 190]];
  const legs = [[[122, 186], [108, 236]], [[194, 180], [210, 236]], [[158, 182], [158, 226]]];
  const lerp = (a, b, t) => [a[0] + (b[0] - a[0]) * t, a[1] + (b[1] - a[1]) * t];
  const onCanvas = ([u, v]) => lerp(lerp(C[0], C[1], u), lerp(C[3], C[2], u), v);
  const bezier = (ps, n) => Array.from({ length: n + 1 }, (_, i) => {
    let q = ps.slice();
    while (q.length > 1) q = q.slice(1).map((p, k) => lerp(q[k], p, i / n));
    return q[0];
  });
  const paint = bezier([[0.1, 0.78], [0.32, 0.5], [0.55, 0.62], [0.8, 0.36]], 60).map(onCanvas);
  const arm = bezier([[56, 204], [16, 178], [28, 118], [52, 102], [28, 72]], 40);
  const arms = [arm, arm.map(([x, y]) => [140 - x, y])];
  const sun = onCanvas([0.72, 0.24]);
  const horizon = [[0.08, 0.88], [0.5, 0.86], [0.66, 0.9]].map(onCanvas);

  function poly(ctx, pts, close) {
    ctx.beginPath();
    pts.forEach(([x, y], i) => i ? ctx.lineTo(x, y) : ctx.moveTo(x, y));
    if (close) ctx.closePath();
  }

  function taper(ctx, pts, w, color) {
    ctx.fillStyle = ctx.strokeStyle = color;
    for (let i = 0; i < pts.length - 1; i++) {
      ctx.beginPath(); ctx.moveTo(...pts[i]); ctx.lineTo(...pts[i + 1]);
      ctx.lineWidth = w(i / (pts.length - 1)); ctx.stroke();
    }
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
    ctx.lineCap = ctx.lineJoin = "round";
    legs.forEach(l => { poly(ctx, l); ctx.lineWidth = 5; ctx.strokeStyle = "rgba(255,255,255,.7)"; ctx.stroke(); });
    poly(ctx, C, true); ctx.lineWidth = 10; ctx.strokeStyle = "#080808"; ctx.stroke(); ctx.fillStyle = "#080808"; ctx.fill();
    const g = ctx.createLinearGradient(...C[0], ...C[2]);
    g.addColorStop(0, "rgba(255,255,255,.3)"); g.addColorStop(1, "rgba(255,255,255,.1)");
    ctx.fillStyle = g; ctx.fill();
    ctx.beginPath(); ctx.arc(sun[0], sun[1], 12, 0, Math.PI * 2); ctx.fillStyle = "rgba(255,255,255,.85)"; ctx.fill();
    poly(ctx, horizon); ctx.lineWidth = 3; ctx.strokeStyle = "rgba(255,255,255,.45)"; ctx.stroke();
    const cycle = (t * 0.22) % 1;
    const progress = Math.min(1, cycle / 0.7);
    const fade = cycle > 0.85 ? 1 - (cycle - 0.85) / 0.15 : 1;
    const n = Math.max(2, Math.round(progress * (paint.length - 1)) + 1);
    taper(ctx, paint.slice(0, n), f => 3 + 9 * Math.sqrt(Math.sin(Math.PI * Math.min(1, f * (n - 1) / (paint.length - 1) * 1.08))), `rgba(255,255,255,${(0.95 * fade).toFixed(3)})`);
    poly(ctx, C, true); ctx.lineWidth = 4; ctx.strokeStyle = "#fff"; ctx.stroke();
    const tip = paint[n - 1], dir = [0.62, 0.78];
    const at = d => [tip[0] + dir[0] * d, tip[1] + dir[1] * d];
    poly(ctx, [at(8), at(70)]); ctx.lineWidth = 13; ctx.strokeStyle = "#080808"; ctx.stroke();
    poly(ctx, [tip, at(8)]); ctx.lineWidth = 5; ctx.strokeStyle = "rgba(255,255,255,.95)"; ctx.stroke();
    poly(ctx, [at(8), at(22)]); ctx.lineWidth = 7; ctx.strokeStyle = "#fff"; ctx.stroke();
    poly(ctx, [at(22), at(70)]); ctx.lineWidth = 4.5; ctx.strokeStyle = "rgba(255,255,255,.75)"; ctx.stroke();
    const lyre = (grow, color) => {
      arms.forEach(a => {
        taper(ctx, a, f => 7 + 4 * (1 - f) + 2 * grow, color);
        const e = a[a.length - 1]; ctx.beginPath(); ctx.arc(e[0], e[1], 6 + grow, 0, Math.PI * 2); ctx.fill();
      });
      poly(ctx, [[34, 100], [106, 100]]); ctx.lineWidth = 6 + 2 * grow; ctx.stroke();
      ctx.beginPath(); ctx.ellipse(70, 206, 26 + grow, 15 + grow, 0, 0, Math.PI * 2); ctx.fill();
    };
    lyre(3, "#080808");
    lyre(0, "#e6e6e6");
    ctx.beginPath(); ctx.ellipse(70, 206, 23.5, 12.5, 0, 0, Math.PI * 2); ctx.fillStyle = "#3a3a3a"; ctx.fill();
    [56, 63, 70, 77, 84].forEach((x, i) => {
      const vib = Math.sin(t * 9 + i * 1.3) * Math.max(0, Math.sin(t * 0.9 + i)) * 1.6;
      ctx.beginPath(); ctx.moveTo(x, 102); ctx.quadraticCurveTo(x + vib, 151, x, 200);
      ctx.lineWidth = 1.8; ctx.strokeStyle = "rgba(255,255,255,.85)"; ctx.stroke();
    });
    ctx.beginPath(); ctx.arc(70, 196, 4, 0, Math.PI * 2); ctx.fillStyle = "#fff"; ctx.fill();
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
