const Planet = (() => {
  const items = new Set();
  let raf = 0;
  const P = [150, 106], R = 30, back = [-0.8, 0.6], across = [0.6, 0.8], tilt = -37 * Math.PI / 180;
  const at = (base, a, b) => [base[0] + back[0] * a + across[0] * b, base[1] + back[1] * a + across[1] * b];
  const lines = [[44, 34, 116, 0.62, 5.2], [-44, 30, 98, 0.62, 5.2], [66, 52, 104, 0.38, 4.4], [-64, 50, 86, 0.38, 4.4]];

  function gradient(ctx, a, b, a0, a1) {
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
    const s = Math.min(w, h) / 256 * (opts.scale || 1.25);
    ctx.setTransform(dpr * s, 0, 0, dpr * s, dpr * (w / 2 - 128 * s), dpr * (h / 2 - 128 * s));
    ctx.clearRect(0, 0, 256, 256);
    const t = time * 0.001 * (opts.speed || 1) + it.phase;
    const jitter = Math.sin(t * 7) * 0.6;
    const c = [P[0] + jitter * across[0], P[1] + jitter * across[1]];
    const tail = at(c, 158, 0);
    ctx.beginPath();
    ctx.moveTo(...at(c, 0, 26)); ctx.lineTo(...at(c, 158, 5)); ctx.lineTo(...at(c, 158, -5)); ctx.lineTo(...at(c, 0, -26));
    ctx.closePath();
    ctx.fillStyle = gradient(ctx, c, tail, 0.95, 0.04); ctx.fill();
    ctx.lineCap = "round";
    lines.forEach(([off, from, to, alpha, width], i) => {
      const phase = (t * 1.6 + i * 0.37) % 1;
      const shift = phase * 60;
      const fade = Math.sin(Math.PI * phase);
      const a = at(c, from + shift, off), b = at(c, to + shift, off);
      ctx.beginPath(); ctx.moveTo(...a); ctx.lineTo(...b);
      ctx.strokeStyle = gradient(ctx, a, b, alpha * fade, alpha * 0.25 * fade);
      ctx.lineWidth = width * (opts.line || 1); ctx.stroke();
    });
    ctx.beginPath(); ctx.arc(c[0], c[1], R + 9, 0, Math.PI * 2); ctx.fillStyle = "rgba(255,255,255,.08)"; ctx.fill();
    ctx.beginPath(); ctx.arc(c[0], c[1], R, 0, Math.PI * 2); ctx.fillStyle = "#fff"; ctx.fill();
    const spin = t * 2.2;
    ctx.save();
    ctx.beginPath(); ctx.arc(c[0], c[1], R - 0.5, 0, Math.PI * 2); ctx.clip();
    ctx.strokeStyle = "rgba(0,0,0,.32)"; ctx.lineWidth = 2.6;
    ctx.beginPath(); ctx.ellipse(c[0], c[1], Math.max(0.5, Math.abs(Math.cos(spin)) * (R - 1)), R - 1, tilt, 0, Math.PI * 2); ctx.stroke();
    ctx.beginPath(); ctx.ellipse(c[0], c[1], R - 1, R * 0.34, tilt, 0, Math.PI * 2); ctx.stroke();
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
