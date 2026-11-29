/* Time-series charts on canvas. Fixed domains, labelled axes, straight segments (no smoothing, so no
   overshoot), a break wherever data is missing, and a hover crosshair with the value and the time. */
(function () {
  const N = window.N, h = N.h;
  const live = new Set();
  let timer = 0;
  function tick() {
    if (document.hidden) return; // minimised or hidden to the tray: nothing to paint
    live.forEach((c) => (c.el.isConnected ? c.draw() : c.destroy()));
    if (!live.size) timer = clearInterval(timer);
  }
  const register = (c) => {
    live.add(c);
    if (!timer) timer = setInterval(tick, 250);
  };

  /* "Nice" tick values inside [lo, hi]. */
  function niceTicks(lo, hi, max) {
    const span = hi - lo, raw = span / Math.max(1, max - 1);
    const mag = Math.pow(10, Math.floor(Math.log10(raw)));
    const step = [1, 2, 2.5, 5, 10].map((m) => m * mag).find((s) => s >= raw) || raw;
    const out = [];
    for (let v = Math.ceil(lo / step) * step; v <= hi + 1e-9; v += step) out.push(+v.toFixed(6));
    return out;
  }
  const X_TICKS = [
    [90e3, 15e3],
    [7 * 60e3, 60e3],
    [Infinity, 5 * 60e3],
  ];
  const xLabel = (ago) => (ago === 0 ? "now" : ago < 60e3 ? "−" + ago / 1e3 + "s" : "−" + ago / 60e3 + "m");
  const PAD = { l: 38, r: 12, t: 8, b: 22 };

  /* opts: data() -> samples, series [{key,label,get,fmt,tone}], domain [lo,hi] | () => [lo,hi], unit, fmt,
     refs [{v,label}], bands(samples) -> [{t0,t1,label}], height, fill */
  N.Chart = function (host, opts) {
    const canvas = h("canvas", { "aria-hidden": "true" });
    const tip = h("div.tip", { hidden: true });
    const plot = h("div.plot", { style: `min-height:${opts.height || 200}px` }, canvas, tip);
    const legend = h("div.legend");
    const el = h("div.chart", opts.legend === false ? null : legend, plot);
    host.append(el);
    const ctx = canvas.getContext("2d");
    let W = 0, H = 0, hover = null;
    const tones = ["fg", "fg2", "fg3"];
    const series = opts.series.map((s, i) => ({ ...s, tone: s.tone || tones[i] || "fg3", dash: s.dash != null ? s.dash : i >= 2 }));
    const fmt = opts.fmt || ((v) => N.int(v));

    const legItems = series.map((s) => {
      const val = h("span.v", "—");
      const sw = h("i.sw" + (s.dash ? ".dash" : ""), { style: `--c:var(--c-${s.tone})` });
      legend.append(h("span.li", sw, h("span.n", s.label), val));
      return val;
    });

    const fit = () => {
      const r = plot.getBoundingClientRect();
      if (!r.width) return;
      const dpr = window.devicePixelRatio || 1;
      W = r.width;
      H = r.height;
      canvas.width = Math.round(W * dpr);
      canvas.height = Math.round(H * dpr);
      canvas.style.width = W + "px";
      canvas.style.height = H + "px";
      ctx.setTransform(dpr, 0, 0, dpr, 0, 0);
      draw();
    };
    const ro = new ResizeObserver(fit);
    ro.observe(plot);

    const range = () => N.store.range;
    const dom = () => (typeof opts.domain === "function" ? opts.domain() : opts.domain);

    function draw() {
      if (!W) return;
      const C = N.colors, now = Date.now(), R = range(), t0 = now - R;
      const [lo, hi] = dom();
      const x = (t) => PAD.l + ((t - t0) / R) * (W - PAD.l - PAD.r);
      const y = (v) => PAD.t + (1 - (v - lo) / (hi - lo)) * (H - PAD.t - PAD.b);
      const all = opts.data();
      const data = N.store.window(all, R + 5000);
      ctx.clearRect(0, 0, W, H);
      ctx.font = "11px " + getComputedStyle(document.body).fontFamily;
      ctx.textBaseline = "middle";

      /* y grid + labels */
      ctx.lineWidth = 1;
      ctx.textAlign = "right";
      const yt = opts.ticks || niceTicks(lo, hi, 5);
      yt.forEach((v) => {
        const py = Math.round(y(v)) + 0.5;
        ctx.strokeStyle = C.line;
        ctx.beginPath();
        ctx.moveTo(PAD.l, py);
        ctx.lineTo(W - PAD.r, py);
        ctx.stroke();
        ctx.fillStyle = C.fg3;
        ctx.fillText(fmt(v), PAD.l - 8, py);
      });
      /* x grid + labels */
      const step = X_TICKS.find((r) => R <= r[0])[1];
      ctx.textBaseline = "alphabetic";
      for (let ago = 0; ago <= R; ago += step) {
        const px = Math.round(x(now - ago)) + 0.5;
        if (ago) {
          ctx.strokeStyle = C.line;
          ctx.globalAlpha = 0.5;
          ctx.beginPath();
          ctx.moveTo(px, PAD.t);
          ctx.lineTo(px, H - PAD.b);
          ctx.stroke();
          ctx.globalAlpha = 1;
        }
        ctx.fillStyle = C.fg3;
        ctx.textAlign = ago === 0 ? "right" : ago >= R ? "left" : "center";
        ctx.fillText(xLabel(ago), ago === 0 ? px + 2 : ago >= R ? px - 2 : px, H - 6);
      }

      /* clip to the plot for everything time-based */
      ctx.save();
      ctx.beginPath();
      ctx.rect(PAD.l, PAD.t - 2, W - PAD.l - PAD.r + 1, H - PAD.t - PAD.b + 4);
      ctx.clip();

      /* bands (asleep, etc.) */
      (opts.bands ? opts.bands(data) : []).forEach((b) => {
        const a = Math.max(PAD.l, x(b.t0)), z = Math.min(W - PAD.r, x(b.t1));
        if (z <= a) return;
        ctx.fillStyle = C.fg;
        ctx.globalAlpha = 0.05;
        ctx.fillRect(a, PAD.t, z - a, H - PAD.t - PAD.b);
        ctx.globalAlpha = 1;
        if (b.label && z - a > 70) {
          ctx.fillStyle = C.fg3;
          ctx.textAlign = "center";
          ctx.textBaseline = "middle";
          ctx.fillText(b.label, (a + z) / 2, PAD.t + 12);
        }
      });

      /* reference lines */
      (opts.refs || []).forEach((r) => {
        const py = Math.round(y(r.v)) + 0.5;
        ctx.setLineDash([3, 4]);
        ctx.strokeStyle = C.fg3;
        ctx.globalAlpha = 0.55;
        ctx.beginPath();
        ctx.moveTo(PAD.l, py);
        ctx.lineTo(W - PAD.r, py);
        ctx.stroke();
        ctx.setLineDash([]);
        ctx.globalAlpha = 1;
        if (r.label) {
          ctx.fillStyle = C.fg3;
          ctx.textAlign = "right";
          ctx.textBaseline = "bottom";
          ctx.fillText(r.label, W - PAD.r - 4, py - 3);
        }
      });

      /* series */
      const gap = Math.max(6000, medianDt(data) * 3.5);
      series.forEach((s, si) => {
        const color = C[s.tone];
        ctx.strokeStyle = color;
        ctx.lineWidth = si === 0 ? 1.75 : 1.5;
        ctx.lineJoin = "round";
        ctx.setLineDash(s.dash ? [4, 3] : []);
        const segs = [];
        let seg = null, prev = null;
        data.forEach((d) => {
          const v = s.get(d);
          if (v == null || Number.isNaN(v)) return void (seg = null);
          const p = [x(d.t), y(Math.min(hi, Math.max(lo, v)))];
          if (seg && d.t - prev.t <= gap) seg.push(p);
          else segs.push((seg = [p]));
          prev = d;
        });
        segs.forEach((p) => {
          if (p.length === 1) {
            /* a lone sample has no segment, so mark it */
            ctx.fillStyle = color;
            ctx.beginPath();
            ctx.arc(p[0][0], p[0][1], 2, 0, 6.3);
            ctx.fill();
            return;
          }
          ctx.beginPath();
          p.forEach((q, i) => (i ? ctx.lineTo(q[0], q[1]) : ctx.moveTo(q[0], q[1])));
          ctx.stroke();
          if (si === 0 && opts.fill) {
            ctx.save();
            ctx.setLineDash([]);
            ctx.globalAlpha = 0.07;
            ctx.fillStyle = color;
            ctx.beginPath();
            p.forEach((q, i) => (i ? ctx.lineTo(q[0], q[1]) : ctx.moveTo(q[0], q[1])));
            ctx.lineTo(p[p.length - 1][0], y(lo));
            ctx.lineTo(p[0][0], y(lo));
            ctx.fill();
            ctx.restore();
          }
        });
        ctx.setLineDash([]);
      });
      ctx.restore();

      /* hover */
      const last = data[data.length - 1];
      legItems.forEach((v, i) => {
        const d = hover ? nearest(data, hover.t) : last;
        const val = d ? series[i].get(d) : null;
        v.textContent = val == null || Number.isNaN(val) ? series[i].na || "—" : (series[i].fmt || fmt)(val) + (opts.unit ? " " + opts.unit : "");
      });
      if (hover) {
        const d = nearest(data, hover.t);
        if (!d || Math.abs(d.t - hover.t) > Math.max(gap, R / 40)) return tipHide();
        const px = Math.round(x(d.t)) + 0.5;
        ctx.strokeStyle = C.fg2;
        ctx.globalAlpha = 0.5;
        ctx.beginPath();
        ctx.moveTo(px, PAD.t);
        ctx.lineTo(px, H - PAD.b);
        ctx.stroke();
        ctx.globalAlpha = 1;
        const rows = [];
        series.forEach((s) => {
          const v = s.get(d);
          if (v == null || Number.isNaN(v)) return;
          ctx.fillStyle = C.panel;
          ctx.strokeStyle = C[s.tone];
          ctx.lineWidth = 1.75;
          ctx.beginPath();
          ctx.arc(px, y(Math.min(hi, Math.max(lo, v))), 3.5, 0, 6.3);
          ctx.fill();
          ctx.stroke();
          rows.push(h("div.tr", h("i.sw" + (s.dash ? ".dash" : ""), { style: `--c:var(--c-${s.tone})` }), h("span", s.label), h("b", (s.fmt || fmt)(v) + (opts.unit ? " " + opts.unit : ""))));
        });
        const ago = Math.round((now - d.t) / 1000);
        tip.replaceChildren(h("div.th", (ago < 2 ? "now" : ago < 90 ? ago + " s ago" : Math.floor(ago / 60) + " min " + (ago % 60) + " s ago") + "  ·  " + N.clock(d.t)), ...(rows.length ? rows : [h("div.tr", h("span", opts.empty || "No reading"))]));
        tip.hidden = false;
        const tw = tip.offsetWidth;
        tip.style.left = Math.min(W - tw - 4, Math.max(4, px + (px > W / 2 ? -tw - 12 : 12))) + "px";
        tip.style.top = PAD.t + 6 + "px";
      } else tipHide();
    }
    function tipHide() {
      tip.hidden = true;
    }
    function medianDt(d) {
      if (d.length < 3) return 1500;
      const a = [];
      for (let i = Math.max(1, d.length - 40); i < d.length; i++) a.push(d[i].t - d[i - 1].t);
      return a.sort((p, q) => p - q)[a.length >> 1];
    }
    function nearest(d, t) {
      let best = null, bd = Infinity;
      for (let i = d.length - 1; i >= 0; i--) {
        const dd = Math.abs(d[i].t - t);
        if (dd < bd) (bd = dd), (best = d[i]);
        else if (d[i].t < t) break;
      }
      return best;
    }
    plot.addEventListener("pointermove", (e) => {
      const r = plot.getBoundingClientRect();
      const px = e.clientX - r.left;
      if (px < PAD.l || px > W - PAD.r) hover = null;
      else hover = { t: Date.now() - range() + ((px - PAD.l) / (W - PAD.l - PAD.r)) * range() };
      draw();
    });
    plot.addEventListener("pointerleave", () => {
      hover = null;
      draw();
    });
    const api = { el, draw, destroy: () => (live.delete(api), ro.disconnect()) };
    N.bus.on("theme", draw);
    register(api);
    requestAnimationFrame(fit);
    return api;
  };

  /* A tiny trend line for the vitals list: same fixed domain idea, no axes. */
  N.Spark = function (host, opts) {
    const canvas = h("canvas.spark", { "aria-hidden": "true" });
    host.append(canvas);
    const ctx = canvas.getContext("2d");
    function draw() {
      const r = canvas.getBoundingClientRect();
      if (!r.width) return;
      const dpr = window.devicePixelRatio || 1;
      if (canvas.width !== Math.round(r.width * dpr)) {
        canvas.width = Math.round(r.width * dpr);
        canvas.height = Math.round(r.height * dpr);
      }
      ctx.setTransform(dpr, 0, 0, dpr, 0, 0);
      const W = r.width, H = r.height, R = N.store.range, now = Date.now(), [lo, hi] = opts.domain;
      ctx.clearRect(0, 0, W, H);
      ctx.strokeStyle = N.colors.fg2;
      ctx.lineWidth = 1.25;
      ctx.lineJoin = "round";
      let open = false, prev = 0;
      ctx.beginPath();
      N.store.window(opts.data(), R).forEach((d) => {
        const v = opts.get(d);
        if (v == null || Number.isNaN(v)) return void (open = false);
        const px = ((d.t - (now - R)) / R) * W, py = 2 + (1 - (Math.min(hi, Math.max(lo, v)) - lo) / (hi - lo)) * (H - 4);
        if (open && d.t - prev < 6000) ctx.lineTo(px, py);
        else ctx.moveTo(px, py);
        open = true;
        prev = d.t;
      });
      ctx.stroke();
    }
    const api = { el: canvas, draw, destroy: () => live.delete(api) };
    register(api);
    requestAnimationFrame(draw);
    return api;
  };
})();
