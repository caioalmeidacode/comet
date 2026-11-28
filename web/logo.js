const Loop = (() => {
  const items = new Set();
  let raf = 0;

  function rr(ctx, x, y, w, h, r) {
    ctx.beginPath();
    ctx.moveTo(x + r, y);
    ctx.arcTo(x + w, y, x + w, y + h, r);
    ctx.arcTo(x + w, y + h, x, y + h, r);
    ctx.arcTo(x, y + h, x, y, r);
    ctx.arcTo(x, y, x + w, y, r);
    ctx.closePath();
  }

  function draw(it, time) {
    const { cv, ctx, opts } = it;
    const dpr = window.devicePixelRatio || 1;
    const w = cv.clientWidth, h = cv.clientHeight;
    if (!w || !h) return;
    if (cv.width !== Math.round(w * dpr)) { cv.width = Math.round(w * dpr); cv.height = Math.round(h * dpr); }
    ctx.setTransform(dpr, 0, 0, dpr, 0, 0);
    ctx.clearRect(0, 0, w, h);
    const s = Math.min(w, h);
    const n = opts.frames || 10;
    const R = s * 0.34;
    const t = time * 0.00012 * (opts.speed || 1) + it.phase;
    const head = (time * 0.0016 * (opts.speed || 1) + it.phase * 3) % n;
    const fw = s * 0.15, fh = s * 0.115;
    ctx.lineWidth = Math.max(1, s / 36) * (opts.line || 1);
    for (let i = 0; i < n; i++) {
      const a = t + (i / n) * Math.PI * 2;
      const cx = w / 2 + Math.cos(a) * R, cy = h / 2 + Math.sin(a) * R;
      let d = (head - i + n) % n;
      const glow = Math.max(0, 1 - d / (n * 0.55));
      ctx.save();
      ctx.translate(cx, cy);
      ctx.rotate(a + Math.PI / 2);
      rr(ctx, -fw / 2, -fh / 2, fw, fh, s * 0.025);
      ctx.fillStyle = `rgba(255,255,255,${(glow * glow * 0.9).toFixed(3)})`;
      ctx.fill();
      ctx.strokeStyle = `rgba(255,255,255,${(0.28 + glow * 0.72).toFixed(3)})`;
      ctx.stroke();
      ctx.restore();
    }
    ctx.fillStyle = "rgba(255,255,255,.9)";
    const tr = s * 0.075;
    ctx.beginPath();
    ctx.moveTo(w / 2 - tr * 0.6, h / 2 - tr);
    ctx.lineTo(w / 2 + tr, h / 2);
    ctx.lineTo(w / 2 - tr * 0.6, h / 2 + tr);
    ctx.closePath();
    ctx.fill();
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
