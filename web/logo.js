const Seeds = (() => {
  const items = new Set();
  let raf = 0;
  const crown = [[98, 82], [100, 40], [114, 58], [128, 30], [142, 58], [156, 40], [158, 82]];

  function seed(ctx, cx, cy, a, k) {
    ctx.save();
    ctx.translate(cx, cy);
    ctx.rotate(a);
    ctx.beginPath();
    ctx.ellipse(0, 0, 19 * k, 13 * k, 0, -Math.PI / 2, Math.PI / 2);
    ctx.ellipse(0, 0, 14 * k, 13 * k, 0, Math.PI / 2, Math.PI * 1.5);
    ctx.closePath();
    ctx.restore();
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
    const line = 9 * (opts.line || 1);
    const sway = Math.sin(time * 0.0011 * (opts.speed || 1) + it.phase) * 0.035;
    ctx.save();
    ctx.translate(128, 150);
    ctx.rotate(sway);
    ctx.translate(-128, -150);
    ctx.lineJoin = "round";
    ctx.lineWidth = line;
    ctx.strokeStyle = "#fff";
    ctx.beginPath();
    crown.forEach(([x, y], i) => i ? ctx.lineTo(x, y) : ctx.moveTo(x, y));
    ctx.closePath();
    ctx.fillStyle = "#0a0a0a";
    ctx.fill();
    ctx.stroke();
    ctx.beginPath();
    ctx.arc(128, 150, 86, 0, Math.PI * 2);
    ctx.fillStyle = "#0c0c0c";
    ctx.fill();
    ctx.stroke();
    const head = (time * 0.0016 * (opts.speed || 1) + it.phase * 3) % 6;
    ctx.lineWidth = 4.4;
    for (let i = 0; i < 6; i++) {
      const a = -Math.PI / 2 + i * Math.PI / 3;
      const d = (head - i + 6) % 6;
      const glow = Math.max(0, 1 - d / 4);
      seed(ctx, 128 + 44 * Math.cos(a), 154 + 44 * Math.sin(a), a, 1 + glow * 0.08);
      ctx.fillStyle = `rgba(255,255,255,${(0.18 + glow * glow * 0.8).toFixed(3)})`;
      ctx.fill();
      ctx.strokeStyle = `rgba(255,255,255,${(0.4 + glow * 0.6).toFixed(3)})`;
      ctx.stroke();
    }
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
