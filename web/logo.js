const Glass = (() => {
  const items = new Set();
  let raf = 0;
  const FT = [78, 30], FR = [200, 62], BR = [200, 204], FB = [78, 228], KT = [56, 42], KB = [56, 218];
  const impact = [0.6, 0.36];
  const cracks = [[0.18, 0.04], [0.78, -0.05], [1.3, 0.03], [1.78, -0.04], [2.3, 0.05], [2.72, -0.03], [3.22, 0.04], [3.72, -0.05]];
  const shades = [0.16, 0, 0.09, 0.03, 0.2, 0, 0.12, 0.05];
  const lerp = (a, b, t) => [a[0] + (b[0] - a[0]) * t, a[1] + (b[1] - a[1]) * t];
  const onFront = (u, v) => lerp(lerp(FT, FR, u), lerp(FB, BR, u), v);
  const onGlass = ([u, v]) => onFront(0.13 + u * 0.74, 0.1 + v * 0.8);
  const edge = t => t < 1 ? [t, 0] : t < 2 ? [1, t - 1] : t < 3 ? [3 - t, 1] : [0, 4 - t];
  const crack = i => {
    const [t, bend] = cracks[i], end = edge(t);
    const dx = end[0] - impact[0], dy = end[1] - impact[1];
    return [impact, ...[[0.3, bend], [0.62, -bend * 0.6]].map(([f, s]) => [impact[0] + dx * f - dy * s, impact[1] + dy * f + dx * s]), end];
  };
  const shard = i => {
    const j = (i + 1) % cracks.length, a = crack(i), b = crack(j);
    let t0 = cracks[i][0], t1 = cracks[j][0];
    if (t1 < t0) t1 += 4;
    const poly = [...a];
    for (let c = Math.floor(t0) + 1; c < t1; c++) poly.push(edge(c % 4));
    for (let k = b.length - 1; k >= 1; k--) poly.push(b[k]);
    return poly.map(onGlass);
  };
  const glass = [[0, 0], [1, 0], [1, 1], [0, 1]].map(onGlass);
  const bevel = [[0.065, 0.05], [0.935, 0.05], [0.935, 0.95], [0.065, 0.95]].map(([u, v]) => onFront(u, v));
  const shards = cracks.map((_, i) => shard(i));
  const lines = cracks.map((_, i) => crack(i).map(onGlass));
  const ring = cracks.map((_, i) => onGlass(crack(i)[1]));
  const center = onGlass(impact);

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
    poly(ctx, [KT, FT, FB, KB]); ctx.fillStyle = grad(ctx, KT, KB, 0.34, 0.14); ctx.fill();
    poly(ctx, [FT, FR, BR, FB]); ctx.fillStyle = "#050505"; ctx.fill(); ctx.fillStyle = grad(ctx, FT, BR, 0.3, 0.08); ctx.fill();
    poly(ctx, bevel); ctx.lineWidth = 2; ctx.strokeStyle = "rgba(255,255,255,.3)"; ctx.stroke();
    poly(ctx, glass); ctx.fillStyle = "#050505"; ctx.fill(); ctx.fillStyle = grad(ctx, glass[0], glass[2], 0.42, 0.06); ctx.fill();
    ctx.save();
    poly(ctx, glass); ctx.clip();
    shards.forEach((p, i) => {
      const flick = shades[i] + 0.05 * Math.sin(t * 1.7 + i * 1.9);
      poly(ctx, p); ctx.fillStyle = `rgba(255,255,255,${Math.max(0, flick).toFixed(3)})`; ctx.fill();
    });
    const cycle = (t * 0.3) % 1, sweep = -140 + cycle * 300;
    const band = (off, wd, a) => {
      ctx.beginPath();
      ctx.moveTo(230 + off * 1.22, 0); ctx.lineTo(230 + (off + wd) * 1.22, 0);
      ctx.lineTo(230 + (off + wd) * 1.22 - 0.7 * 256, 256); ctx.lineTo(230 + off * 1.22 - 0.7 * 256, 256);
      ctx.closePath(); ctx.fillStyle = `rgba(255,255,255,${a})`; ctx.fill();
    };
    band(-40, 14, 0.3); band(-20, 5, 0.22);
    band(sweep, 22, (0.35 * Math.sin(Math.PI * Math.min(1, cycle * 1.3))).toFixed(3));
    lines.forEach(l => { poly(ctx, l, false); ctx.lineWidth = 2; ctx.strokeStyle = "rgba(255,255,255,.9)"; ctx.stroke(); });
    ctx.restore();
    poly(ctx, ring); ctx.lineWidth = 1.5; ctx.strokeStyle = "rgba(255,255,255,.7)"; ctx.stroke();
    ctx.beginPath(); ctx.arc(center[0], center[1], 4, 0, Math.PI * 2); ctx.fillStyle = "#fff"; ctx.fill();
    poly(ctx, glass); ctx.lineWidth = 3.4; ctx.strokeStyle = "#fff"; ctx.stroke();
    ctx.beginPath(); ctx.moveTo(...FT); ctx.lineTo(...FB); ctx.lineWidth = 4.4; ctx.strokeStyle = "rgba(255,255,255,.85)"; ctx.stroke();
    poly(ctx, [KT, FT, FR, BR, FB, KB]); ctx.lineWidth = 6.5 * (opts.line || 1); ctx.strokeStyle = "#fff"; ctx.stroke();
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
