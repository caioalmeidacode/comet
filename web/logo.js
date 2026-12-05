const Glass = (() => {
  const items = new Set();
  let raf = 0;
  const FT = [78, 30], FR = [200, 62], BR = [200, 204], FB = [78, 228], KT = [67, 36], KB = [67, 222];
  const lerp = (a, b, t) => [a[0] + (b[0] - a[0]) * t, a[1] + (b[1] - a[1]) * t];
  const onFront = (u, v) => lerp(lerp(FT, FR, u), lerp(FB, BR, u), v);
  const onGlass = ([u, v]) => onFront(0.085 + u * 0.83, 0.065 + v * 0.87);
  const glass = [[0, 0], [1, 0], [1, 1], [0, 1]].map(onGlass);
  const bevel = [[0.042, 0.03], [0.958, 0.03], [0.958, 0.97], [0.042, 0.97]].map(([u, v]) => onFront(u, v));
  const W = [[0.12, 0.13], [0.5, 0.08], [0.56, 0.52], [0.17, 0.58]];

  function poly(ctx, pts, close = true) {
    ctx.beginPath();
    pts.forEach(([x, y], i) => i ? ctx.lineTo(x, y) : ctx.moveTo(x, y));
    if (close) ctx.closePath();
  }

  function grad(ctx, a, b, a0, a1) {
    const g = ctx.createLinearGradient(a[0], a[1], b[0], b[1]);
    g.addColorStop(0, `rgba(255,255,255,${a0})`); g.addColorStop(1, `rgba(255,255,255,${a1})`);
    return g;
  }

  function band(ctx, off, wd, a) {
    ctx.beginPath();
    ctx.moveTo(230 + off * 1.22, 0); ctx.lineTo(230 + (off + wd) * 1.22, 0);
    ctx.lineTo(230 + (off + wd) * 1.22 - 179.2, 256); ctx.lineTo(230 + off * 1.22 - 179.2, 256);
    ctx.closePath(); ctx.fillStyle = `rgba(255,255,255,${a})`; ctx.fill();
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
    ctx.lineJoin = ctx.lineCap = "round";
    poly(ctx, [KT, FT, FB, KB]); ctx.fillStyle = grad(ctx, KT, KB, 0.36, 0.14); ctx.fill();
    poly(ctx, [FT, FR, BR, FB]); ctx.fillStyle = "#050505"; ctx.fill(); ctx.fillStyle = grad(ctx, FT, BR, 0.3, 0.08); ctx.fill();
    poly(ctx, bevel); ctx.lineWidth = 1.6; ctx.strokeStyle = "rgba(255,255,255,.28)"; ctx.stroke();
    poly(ctx, glass); ctx.fillStyle = "#050505"; ctx.fill(); ctx.fillStyle = grad(ctx, glass[0], glass[2], 0.34, 0.04); ctx.fill();
    ctx.save();
    poly(ctx, glass); ctx.clip();
    const drift = Math.sin(t * 0.6) * 0.025;
    const win = W.map(([u, v]) => onGlass([u + drift, v]));
    poly(ctx, win); ctx.fillStyle = grad(ctx, win[0], win[2], 0.62, 0.12); ctx.fill();
    ctx.lineWidth = 4; ctx.strokeStyle = "rgba(8,8,8,.85)";
    poly(ctx, [lerp(win[0], win[1], 0.5), lerp(win[3], win[2], 0.5)], false); ctx.stroke();
    poly(ctx, [lerp(win[0], win[3], 0.5), lerp(win[1], win[2], 0.5)], false); ctx.stroke();
    band(ctx, -14, 18, 0.26); band(ctx, 12, 5, 0.2);
    const cycle = (t * 0.3) % 1;
    band(ctx, -150 + cycle * 320, 22, (0.32 * Math.sin(Math.PI * Math.min(1, cycle * 1.3))).toFixed(3));
    ctx.restore();
    poly(ctx, glass); ctx.lineWidth = 3; ctx.strokeStyle = "#fff"; ctx.stroke();
    ctx.beginPath(); ctx.moveTo(...FT); ctx.lineTo(...FB); ctx.lineWidth = 3.6; ctx.strokeStyle = "rgba(255,255,255,.8)"; ctx.stroke();
    poly(ctx, [KT, FT, FR, BR, FB, KB]); ctx.lineWidth = 5.5 * (opts.line || 1); ctx.strokeStyle = "#fff"; ctx.stroke();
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
