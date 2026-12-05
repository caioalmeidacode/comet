const Planet = (() => {
  const items = new Set();
  let raf = 0, last = 0;
  const craters = [
    [28, -28, 17, 1], [-18, 12, 17, 0.9], [42, 34, 9, 1], [-44, -36, 12, 0.8], [6, -54, 10, 0.9],
    [-6, 46, 13, 0.8], [62, -4, 8, 0.7], [12, 18, 6, 1], [-30, 58, 8, 0.7], [20, 64, 7, 0.8],
    [-58, 20, 9, 0.7], [34, 2, 5, 1], [-2, -18, 5, 0.9], [-24, -62, 7, 0.7], [52, -50, 7, 0.7],
    [-40, -8, 5, 0.9], [0, 82, 10, 0.6], [16, -80, 9, 0.6], [8, 140, 14, 0.8], [-36, 120, 9, 0.8],
    [40, 160, 11, 0.7], [-10, -130, 15, 0.8], [30, -150, 8, 0.9], [-50, 175, 10, 0.7],
  ].map(([lat, lon, size, depth]) => ({ lat: lat * Math.PI / 180, lon: lon * Math.PI / 180, cos: Math.cos(size * 1.45 * Math.PI / 180), size: size * Math.PI / 180, depth }));
  const L = (() => { const v = [-0.72, 0.5, 0.42], l = Math.hypot(...v); return v.map(x => x / l); })();

  function draw(it, time) {
    const { cv, opts } = it;
    const dpr = window.devicePixelRatio || 1;
    const css = Math.min(cv.clientWidth, cv.clientHeight);
    if (!css) return;
    const N = Math.min(144, Math.round(css * dpr * (opts.scale || 1)));
    if (cv.width !== N) { cv.width = cv.height = N; it.img = it.ctx.createImageData(N, N); it.h = new Float32Array(N * N); }
    const spin = time * 0.00025 * (opts.speed || 1) + it.phase;
    const dirs = craters.map(c => {
      const lo = c.lon + spin;
      return [Math.cos(c.lat) * Math.sin(lo), Math.sin(c.lat), Math.cos(c.lat) * Math.cos(lo), c];
    });
    const R = N / 2 - 0.5, h = it.h, px = it.img.data;
    for (let y = 0; y < N; y++) for (let x = 0; x < N; x++) {
      const u = (x + 0.5 - N / 2) / R, v = (N / 2 - y - 0.5) / R, r = u * u + v * v;
      let hv = 0;
      if (r <= 1) {
        const z = Math.sqrt(1 - r);
        for (const [dx, dy, dz, c] of dirs) {
          const d = u * dx + v * dy + z * dz;
          if (d < c.cos) continue;
          const t = Math.acos(Math.min(1, d)) / c.size;
          hv += t < 1 ? c.depth * c.size * 0.26 * (t * t - 1) : c.depth * c.size * 0.26 * 0.4 * Math.cos((t - 1) / 0.45 * Math.PI / 2);
        }
      }
      h[y * N + x] = hv;
    }
    for (let y = 0; y < N; y++) for (let x = 0; x < N; x++) {
      const i = (y * N + x) * 4;
      const u = (x + 0.5 - N / 2) / R, v = (N / 2 - y - 0.5) / R, r = u * u + v * v;
      if (r > 1.02) { px[i + 3] = 0; continue; }
      const z = Math.sqrt(Math.max(0, 1 - r));
      const at = (a, b) => h[Math.min(N - 1, Math.max(0, b)) * N + Math.min(N - 1, Math.max(0, a))];
      const gx = (at(x + 1, y) - at(x - 1, y)) / 2 * R, gy = (at(x, y - 1) - at(x, y + 1)) / 2 * R;
      let nx = u - gx * 0.9, ny = v - gy * 0.9, nz = z;
      const l = Math.hypot(nx, ny, nz) || 1;
      const lam = Math.max(0, (nx * L[0] + ny * L[1] + nz * L[2]) / l);
      let g = 0.035 + Math.pow(lam, 0.85) * 0.86;
      const edge = Math.min(1, (1.02 - r) / 0.04 * 1.0);
      if (r > 0.96) g = Math.max(g, 0.24 * (1 - (1 - Math.sqrt(r)) * R / 2.2));
      const c = Math.round(Math.min(1, g) * 255);
      px[i] = px[i + 1] = px[i + 2] = c; px[i + 3] = Math.round(255 * Math.max(0, Math.min(1, edge)));
    }
    it.ctx.putImageData(it.img, 0, 0);
  }

  function loop(time) {
    raf = 0;
    if (time - last > 32) {
      last = time;
      for (const it of items) {
        if (!it.cv.isConnected) { items.delete(it); continue; }
        draw(it, time);
      }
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
