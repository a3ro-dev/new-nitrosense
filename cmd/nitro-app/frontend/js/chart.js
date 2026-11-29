/* Canvas line chart: thin line, soft area, no gridlines, crosshair tooltip.
   Points are drawn at their real timestamps and the right edge trails "now" by one
   sample interval, so the line scrolls and eases between samples instead of jumping. */
(function () {
  const N = window.N;
  const LAG = 1600;

  /* opts: series [{get(), tone:'a'|'b', label}], span (ms), fixed [lo,hi], minSpan, fmt(v), head (bool), area (bool) */
  N.Chart = function (host, opts) {
    const span = opts.span || N.store.WINDOW_MS;
    const canvas = N.h("canvas");
    const tip = N.h("div.tip");
    host.classList.add("chart");
    host.append(canvas, tip);
    const ctx = canvas.getContext("2d");
    let W = 0, H = 0, dpr = 1;
    let lo = null, hi = null;
    let hover = null;
    let alive = true;
    let dirty = true;

    const fit = () => {
      const r = host.getBoundingClientRect();
      W = Math.max(10, r.width);
      H = Math.max(10, r.height);
      dpr = window.devicePixelRatio || 1;
      canvas.width = Math.round(W * dpr);
      canvas.height = Math.round(H * dpr);
      dirty = true;
    };
    const ro = new ResizeObserver(fit);
    ro.observe(host);
    fit();

    host.addEventListener("pointermove", (e) => {
      const r = host.getBoundingClientRect();
      hover = e.clientX - r.left;
      dirty = true;
    });
    host.addEventListener("pointerleave", () => {
      hover = null;
      tip.classList.remove("on");
      dirty = true;
    });

    const padT = opts.pad != null ? opts.pad : 10;
    const padB = 4;

    function sample(a, rt) {
      /* value at time rt, interpolated; null when the series has no data yet */
      if (!a.length) return null;
      if (rt <= a[0].t) return a[0].v;
      for (let i = a.length - 1; i >= 0; i--) {
        if (a[i].t <= rt) {
          const n = a[i + 1];
          if (!n) return a[i].v;
          const k = (rt - a[i].t) / (n.t - a[i].t);
          return a[i].v + (n.v - a[i].v) * k;
        }
      }
      return a[0].v;
    }

    function draw(dt) {
      const now = Date.now();
      const rt = N.reduced ? N.store.lastT || now : now - LAG;
      const t0 = rt - span;
      const sers = opts.series.map((s) => ({ s, a: s.get() }));
      const has = sers.some((x) => x.a.length > 1);
      host.classList.toggle("loading", !sers.some((x) => x.a.length));

      /* y range: ease toward the visible min/max so the line never snaps */
      let mn = Infinity, mx = -Infinity;
      for (const { a } of sers)
        for (const p of a) if (p.t >= t0 - 4000 && p.t <= rt + 4000) { if (p.v < mn) mn = p.v; if (p.v > mx) mx = p.v; }
      let tlo, thi;
      if (opts.fixed) [tlo, thi] = opts.fixed;
      else if (mn === Infinity) [tlo, thi] = [0, opts.minSpan || 10];
      else {
        const minSpan = opts.minSpan || 10;
        let c = (mn + mx) / 2, sp = Math.max(mx - mn, minSpan) * 1.18;
        tlo = c - sp / 2;
        thi = c + sp / 2;
        if (opts.floor0 && tlo < 0) { thi -= tlo; tlo = 0; }
      }
      if (lo == null || N.reduced) { lo = tlo; hi = thi; }
      else {
        const k = 1 - Math.exp(-dt * 4.5);
        lo += (tlo - lo) * k;
        hi += (thi - hi) * k;
        if (Math.abs(tlo - lo) + Math.abs(thi - hi) > 0.01) dirty = true;
      }
      const X = (t) => ((t - t0) / span) * W;
      const Y = (v) => padT + (1 - (v - lo) / (hi - lo || 1)) * (H - padT - padB);

      ctx.setTransform(dpr, 0, 0, dpr, 0, 0);
      ctx.clearRect(0, 0, W, H);
      const fg = N.colors.fg, mute = N.colors.mute;

      /* baseline hairline, always */
      ctx.strokeStyle = `rgba(${mute},.16)`;
      ctx.lineWidth = 1;
      ctx.setLineDash([2, 4]);
      ctx.beginPath();
      ctx.moveTo(0, H - 0.5);
      ctx.lineTo(W, H - 0.5);
      ctx.stroke();
      ctx.setLineDash([]);
      if (!has) return;

      let head = null;
      sers.forEach(({ s, a }, idx) => {
        if (a.length < 2) return;
        const pts = [];
        for (let i = 0; i < a.length; i++) {
          const p = a[i];
          if (p.t > rt) break;
          if (p.t < t0 - 20000) continue;
          pts.push([X(p.t), Y(p.v)]);
        }
        const ev = sample(a, rt);
        pts.push([X(rt), Y(ev)]);
        if (pts.length < 2) return;
        const col = s.tone === "b" ? mute : fg;
        ctx.beginPath();
        ctx.moveTo(pts[0][0], pts[0][1]);
        for (let i = 1; i < pts.length - 1; i++) {
          const mx2 = (pts[i][0] + pts[i + 1][0]) / 2, my2 = (pts[i][1] + pts[i + 1][1]) / 2;
          ctx.quadraticCurveTo(pts[i][0], pts[i][1], mx2, my2);
        }
        const l = pts[pts.length - 1];
        ctx.lineTo(l[0], l[1]);
        if (idx === 0 && opts.area !== false) {
          ctx.save();
          ctx.lineTo(l[0], H);
          ctx.lineTo(pts[0][0], H);
          ctx.closePath();
          const g = ctx.createLinearGradient(0, padT, 0, H);
          g.addColorStop(0, `rgba(${fg},.16)`);
          g.addColorStop(1, `rgba(${fg},0)`);
          ctx.fillStyle = g;
          ctx.fill();
          ctx.restore();
          ctx.beginPath();
          ctx.moveTo(pts[0][0], pts[0][1]);
          for (let i = 1; i < pts.length - 1; i++) {
            const mx2 = (pts[i][0] + pts[i + 1][0]) / 2, my2 = (pts[i][1] + pts[i + 1][1]) / 2;
            ctx.quadraticCurveTo(pts[i][0], pts[i][1], mx2, my2);
          }
          ctx.lineTo(l[0], l[1]);
        }
        ctx.strokeStyle = `rgba(${col},${s.tone === "b" ? 0.85 : 1})`;
        ctx.lineWidth = 1.5;
        ctx.lineJoin = "round";
        ctx.lineCap = "round";
        ctx.stroke();
        if (opts.head !== false && !head) head = { x: l[0], y: l[1], col };
        s._ev = ev;
      });

      /* live head: a dot with a slow halo */
      if (head && hover == null) {
        const ph = N.reduced ? 0 : (now % 2400) / 2400;
        ctx.beginPath();
        ctx.arc(head.x, head.y, 3 + ph * 7, 0, 7);
        ctx.fillStyle = `rgba(${head.col},${0.16 * (1 - ph)})`;
        ctx.fill();
        ctx.beginPath();
        ctx.arc(head.x, head.y, 2.6, 0, 7);
        ctx.fillStyle = `rgb(${head.col})`;
        ctx.fill();
        if (!N.reduced) dirty = true;
      }

      /* crosshair */
      if (hover != null) {
        const x = Math.max(0, Math.min(W, hover));
        const t = t0 + (x / W) * span;
        ctx.strokeStyle = `rgba(${mute},.5)`;
        ctx.lineWidth = 1;
        ctx.beginPath();
        ctx.moveTo(Math.round(x) + 0.5, 0);
        ctx.lineTo(Math.round(x) + 0.5, H);
        ctx.stroke();
        const rows = [];
        sers.forEach(({ s, a }) => {
          const v = sample(a, t);
          if (v == null) return;
          ctx.beginPath();
          ctx.arc(x, Y(v), 3.2, 0, 7);
          ctx.fillStyle = `rgb(${s.tone === "b" ? mute : fg})`;
          ctx.fill();
          ctx.lineWidth = 2;
          ctx.strokeStyle = "rgba(0,0,0,.35)";
          ctx.stroke();
          rows.push(
            (opts.series.length > 1 ? `<i class="${s.tone === "b" ? "b" : ""}"></i>` : "") +
              `<b>${opts.fmt(v)}</b>` +
              (s.label ? ` <span class="sub">${s.label}</span>` : "")
          );
        });
        if (rows.length) {
          tip.innerHTML = rows.join("<br>") + `<small>${N.mmss((rt - t) / 1000)}</small>`;
          tip.classList.add("on");
          const tw = tip.offsetWidth;
          const left = x + 12 + tw > W ? x - 12 - tw : x + 12;
          tip.style.transform = `translate(${Math.max(0, left)}px, 2px)`;
        }
      }
    }

    let last = 0;
    const loop = (dt) => {
      if (!alive) return false;
      if (!host.isConnected || host.offsetParent === null) return;
      last += dt;
      /* continuous scroll needs every frame; reduced motion only repaints on a new sample/hover */
      if (N.reduced && !dirty && N.store.lastT === loop._t) return;
      loop._t = N.store.lastT;
      dirty = false;
      draw(last);
      last = 0;
    };
    N.raf.add(loop);
    const offTheme = N.bus.on("theme", () => (dirty = true));

    return {
      destroy() {
        alive = false;
        offTheme();
        ro.disconnect();
      },
    };
  };
})();
