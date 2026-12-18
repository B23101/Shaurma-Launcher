/* Зимове вікно оновлювача: крига → тріщини → відтавання. Після відтавання вікно чисте.
   Вмикається, коли GetPrefs повертає winter = "1". Для перевірки поза сезоном:
   localStorage.setItem('shaurma.winter.preview', '1') */
(function () {
  'use strict';
  var W, H, dpr, canvas, ctx, ice, shards, rays, rings, center, maxR, raf = 0, clock = 0, last = 0, seed;

  var CRACK_FROM = 0.45, CRACK_TO = 1.05, MELT_FROM = 1.2, MELT_SPREAD = 0.9, MELT_TIME = 0.8, END = 3.1;

  function rnd() { seed = (seed * 1664525 + 1013904223) % 4294967296; return seed / 4294967296; }
  function clamp(v) { return v < 0 ? 0 : v > 1 ? 1 : v; }

  function layer() {
    var c = document.createElement('canvas');
    c.width = Math.round(W * dpr); c.height = Math.round(H * dpr);
    var g = c.getContext('2d');
    g.setTransform(dpr, 0, 0, dpr, 0, 0);
    return { c: c, g: g };
  }

  // Морозний візерунок: гілка росте й пускає бічні пагони під 60°.
  function fern(g, x, y, angle, len, width, depth) {
    var steps = 4, px = x, py = y;
    for (var i = 1; i <= steps; i++) {
      angle += (rnd() - 0.5) * 0.25;
      var nx = px + Math.cos(angle) * len / steps, ny = py + Math.sin(angle) * len / steps;
      g.lineWidth = width * (1 - (i - 1) / steps * 0.6);
      g.beginPath(); g.moveTo(px, py); g.lineTo(nx, ny); g.stroke();
      if (depth > 0) {
        var side = len * (0.48 - i * 0.07);
        fern(g, nx, ny, angle - 1.05, side, width * 0.6, depth - 1);
        fern(g, nx, ny, angle + 1.05, side, width * 0.6, depth - 1);
      }
      px = nx; py = ny;
    }
  }

  function frost(g, alpha, reach, count) {
    g.strokeStyle = 'rgba(255,255,255,' + alpha + ')';
    g.lineCap = 'round';
    for (var i = 0; i < count; i++) {
      var side = i % 4, t = rnd();
      var x = side === 0 ? t * W : side === 1 ? W : side === 2 ? t * W : 0;
      var y = side === 0 ? 0 : side === 1 ? t * H : side === 2 ? H : t * H;
      var inward = [Math.PI / 2, Math.PI, -Math.PI / 2, 0][side];
      fern(g, x, y, inward + (rnd() - 0.5) * 1.3, reach * (0.45 + rnd() * 0.55), 1.3, 2);
    }
  }

  function buildIce() {
    var l = layer(), g = l.g;
    var base = g.createLinearGradient(0, 0, W, H);
    base.addColorStop(0, 'rgba(214,235,252,.96)');
    base.addColorStop(0.5, 'rgba(160,196,232,.93)');
    base.addColorStop(1, 'rgba(198,224,249,.96)');
    g.fillStyle = base; g.fillRect(0, 0, W, H);
    for (var i = 0; i < 26; i++) { // каламутні плями в товщі
      var x = rnd() * W, y = rnd() * H, r = 18 + rnd() * 50;
      var blot = g.createRadialGradient(x, y, 0, x, y, r);
      blot.addColorStop(0, rnd() < 0.5 ? 'rgba(255,255,255,.35)' : 'rgba(96,142,196,.16)');
      blot.addColorStop(1, 'rgba(255,255,255,0)');
      g.fillStyle = blot; g.fillRect(x - r, y - r, r * 2, r * 2);
    }
    g.fillStyle = 'rgba(255,255,255,.7)'; // бульбашки
    for (var j = 0; j < 140; j++) { g.beginPath(); g.arc(rnd() * W, rnd() * H, 0.3 + rnd() * 0.9, 0, 7); g.fill(); }
    frost(g, 0.75, Math.min(W, H) * 0.36, 30);
    return l.c;
  }

  // Ламана між двома точками; спільні ребра — спільні масиви, тож уламки стикуються без щілин.
  function jagged(a, b, amp) {
    var dx = b[0] - a[0], dy = b[1] - a[1], n = Math.hypot(dx, dy) || 1, pts = [a];
    for (var i = 1; i < 3; i++) {
      var k = i / 3 + (rnd() - 0.5) * 0.15, off = (rnd() - 0.5) * amp;
      pts.push([a[0] + dx * k - dy / n * off, a[1] + dy * k + dx / n * off]);
    }
    pts.push(b);
    return pts;
  }

  function buildShards() {
    center = [W * (0.46 + rnd() * 0.08), H * (0.32 + rnd() * 0.08)];
    maxR = Math.hypot(W, H);
    var N = 11, radii = [0, 30, 72, 132, maxR], nodes = [], i, j;
    for (i = 0; i < N; i++) {
      var a = (i + (rnd() - 0.5) * 0.55) / N * Math.PI * 2;
      nodes.push(radii.map(function (r, level) {
        if (!level) return center;
        var aa = a + (rnd() - 0.5) * 0.22, rr = level === radii.length - 1 ? r : r * (0.82 + rnd() * 0.36);
        return [center[0] + Math.cos(aa) * rr, center[1] + Math.sin(aa) * rr];
      }));
    }
    rays = nodes.map(function (col) {
      var segs = [];
      for (var l = 0; l + 1 < col.length; l++) segs.push(jagged(col[l], col[l + 1], 9));
      return segs;
    });
    rings = [];
    for (i = 0; i < N; i++) {
      rings.push([]);
      for (j = 1; j < radii.length; j++) rings[i][j] = jagged(nodes[i][j], nodes[(i + 1) % N][j], 7);
    }
    shards = [];
    for (i = 0; i < N; i++) {
      for (j = 0; j + 1 < radii.length; j++) {
        var poly = rays[i][j].concat(rings[i][j + 1], rays[(i + 1) % N][j].slice().reverse());
        if (j) poly = poly.concat(rings[i][j].slice().reverse());
        var cx = 0, cy = 0;
        [nodes[i][j], nodes[i][j + 1], nodes[(i + 1) % N][j], nodes[(i + 1) % N][j + 1]].forEach(function (p) { cx += p[0] / 4; cy += p[1] / 4; });
        cx = Math.min(W, Math.max(0, cx)); cy = Math.min(H, Math.max(0, cy));
        shards.push({ poly: poly, cx: cx, cy: cy,
          start: MELT_FROM + MELT_SPREAD * Math.hypot(cx - center[0], cy - center[1]) / (maxR * 0.62) + rnd() * 0.2,
          spin: (rnd() - 0.5) * 0.16, drop: 14 + rnd() * 26 });
      }
    }
  }

  function trace(pts) {
    ctx.moveTo(pts[0][0], pts[0][1]);
    for (var i = 1; i < pts.length; i++) ctx.lineTo(pts[i][0], pts[i][1]);
  }

  function crackPath(reach) {
    ctx.beginPath();
    for (var i = 0; i < rays.length; i++) {
      for (var j = 0; j < rays[i].length; j++) {
        var seg = rays[i][j];
        ctx.moveTo(seg[0][0], seg[0][1]);
        for (var k = 1; k < seg.length; k++) {
          if (Math.hypot(seg[k][0] - center[0], seg[k][1] - center[1]) > reach) { j = rays[i].length; break; }
          ctx.lineTo(seg[k][0], seg[k][1]);
        }
      }
      for (var l = 1; l < rings[i].length - 1; l++) {
        var far = Math.hypot(rings[i][l][0][0] - center[0], rings[i][l][0][1] - center[1]);
        if (reach > far * 1.15) trace(rings[i][l]);
      }
    }
  }

  function draw(t) {
    ctx.setTransform(dpr, 0, 0, dpr, 0, 0);
    ctx.clearRect(0, 0, W, H);
    if (t >= END) return;
    var reach = maxR * Math.pow(clamp((t - CRACK_FROM) / (CRACK_TO - CRACK_FROM)), 1.6);
    if (t < MELT_FROM) {
      ctx.drawImage(ice, 0, 0, W, H);
      if (reach > 0) {
        crackPath(reach);
        ctx.lineJoin = 'round';
        ctx.strokeStyle = 'rgba(52,96,150,.55)'; ctx.lineWidth = 2.6; ctx.stroke();
        ctx.strokeStyle = 'rgba(255,255,255,.95)'; ctx.lineWidth = 1; ctx.stroke();
      }
      return;
    }
    for (var i = 0; i < shards.length; i++) {
      var s = shards[i], k = clamp((t - s.start) / MELT_TIME);
      if (k >= 1) continue;
      var e = k * k;
      ctx.save();
      ctx.globalAlpha = 1 - k;
      ctx.translate(s.cx, s.cy + s.drop * e);
      ctx.rotate(s.spin * e);
      ctx.scale(1 - 0.22 * k, 1 - 0.22 * k); // тане — меншає, між уламками видно вікно
      ctx.translate(-s.cx, -s.cy);
      ctx.beginPath(); trace(s.poly); ctx.closePath();
      ctx.strokeStyle = 'rgba(255,255,255,.9)'; ctx.lineWidth = 1.4; ctx.stroke();
      ctx.clip();
      ctx.drawImage(ice, 0, 0, W, H);
      ctx.restore();
    }
  }

  function frame(now) {
    // Крок обмежено: якщо вікно було схованим, анімація не «перестрибує» в кінець.
    if (last) clock += Math.min((now - last) / 1000, 0.05);
    last = now;
    draw(clock);
    raf = clock < END ? requestAnimationFrame(frame) : 0;
  }

  function play() {
    if (!canvas) return;
    cancelAnimationFrame(raf);
    seed = 1210;
    W = window.innerWidth || 280; H = window.innerHeight || 340;
    dpr = Math.min(window.devicePixelRatio || 1, 2);
    canvas.width = Math.round(W * dpr); canvas.height = Math.round(H * dpr);
    ice = buildIce(); buildShards();
    var still = window.matchMedia && window.matchMedia('(prefers-reduced-motion: reduce)').matches;
    clock = still ? END : 0; last = 0;
    draw(clock);
    if (!still) raf = requestAnimationFrame(frame);
  }

  window.shaurmaWinter = {
    enable: function () {
      if (canvas) return;
      var img = document.querySelector('.icon-img');
      if (img) img.src = 'icon-winter.png';
      canvas = document.createElement('canvas');
      canvas.setAttribute('aria-hidden', 'true');
      canvas.style.cssText = 'position:fixed;inset:0;width:100%;height:100%;pointer-events:none;z-index:6';
      document.body.appendChild(canvas);
      ctx = canvas.getContext('2d');
      play();
    },
    // Вікно щойно показали (швидкий старт створює його схованим) — почати спочатку.
    replay: play,
  };

  var preview = false;
  try { preview = localStorage.getItem('shaurma.winter.preview') === '1'; } catch (e) {}
  if (preview) window.shaurmaWinter.enable();
})();
