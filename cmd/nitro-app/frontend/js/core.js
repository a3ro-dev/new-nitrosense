/* The centerpiece. A fan glyph inside concentric rings.
   - blade rotation follows the real CPU fan RPM (capped so it stays readable)
   - ring breathing follows temperature: faster and wider as it heats up
   - each fan mode adds one distinct, quiet motif */
(function () {
  const N = window.N;
  const TAU = Math.PI * 2;
  const clamp = (v, a, b) => Math.min(b, Math.max(a, v));
  const lerp = (a, b, t) => a + (b - a) * t;

  N.CoreVisual = function (host) {
    const canvas = N.h("canvas", { "aria-hidden": "true" });
    host.append(canvas);
    const ctx = canvas.getContext("2d");
    let S = 260, dpr = 1;
    const st = { rpm: 0, temp: 40, load: 0, mode: "auto", pct: 0, trend: 0, tRpm: 0, tTemp: 40, tLoad: 0, tPct: 0 };
    let angle = 0, omega = 0, breath = 0, t = 0, orbit = 0, sweep = 0, tempShown = 40, pctShown = 0, spin = 0;
    const ripples = [];
    let ripAcc = 0;

    const fit = () => {
      const r = host.getBoundingClientRect();
      S = Math.max(160, Math.min(r.width, r.height || r.width));
      dpr = window.devicePixelRatio || 1;
      canvas.width = canvas.height = Math.round(S * dpr);
      canvas.style.width = canvas.style.height = S + "px";
    };
    const ro = new ResizeObserver(fit);
    ro.observe(host);
    fit();

    function blade(c, r0, r1) {
      /* a swept scimitar: the centreline curls forward as it leaves the hub */
      const N2 = 14, sweep = 0.95, half = 0.2;
      const lead = [], trail = [];
      for (let i = 0; i <= N2; i++) {
        const s = i / N2;
        const r = r0 + (r1 - r0) * s;
        const th = sweep * Math.pow(s, 1.35);
        const w = half * Math.sin(Math.PI * Math.pow(s, 0.7)) * (1 - 0.3 * s) + 0.015;
        lead.push([Math.cos(th - w) * r, Math.sin(th - w) * r]);
        trail.push([Math.cos(th + w) * r, Math.sin(th + w) * r]);
      }
      c.beginPath();
      lead.forEach((p, i) => (i ? c.lineTo(p[0], p[1]) : c.moveTo(p[0], p[1])));
      for (let i = N2; i >= 0; i--) c.lineTo(trail[i][0], trail[i][1]);
      c.closePath();
    }

    function draw(dt) {
      const R = S / 2;
      const fg = N.colors.fg, mute = N.colors.mute;
      const k = 1 - Math.exp(-dt * 3);
      st.rpm += (st.tRpm - st.rpm) * k;
      st.temp += (st.tTemp - st.temp) * k;
      st.load += (st.tLoad - st.load) * k;
      st.pct += (st.tPct - st.pct) * k;

      const tn = clamp((st.temp - 35) / 60, 0, 1); // 35..95C
      const m = st.mode;
      const target = N.reduced ? 0 : (clamp(st.rpm, 0, 6500) / 6500) * TAU * 2.2;
      omega += (target - omega) * (1 - Math.exp(-dt * 2.2));
      angle = (angle + omega * dt) % TAU;
      const period = lerp(7.5, 2.6, tn) * (m === "max" ? 0.6 : 1);
      if (!N.reduced) breath = (breath + (dt * TAU) / period) % TAU;
      const amp = lerp(0.006, 0.03, tn);
      t += N.reduced ? 0 : dt;

      ctx.setTransform(dpr, 0, 0, dpr, 0, 0);
      ctx.clearRect(0, 0, S, S);
      ctx.translate(R, R);

      /* soft core glow that warms with temperature */
      const glow = ctx.createRadialGradient(0, 0, 0, 0, 0, R * 0.62);
      glow.addColorStop(0, `rgba(${fg},${0.05 + 0.1 * tn})`);
      glow.addColorStop(1, `rgba(${fg},0)`);
      ctx.fillStyle = glow;
      ctx.beginPath();
      ctx.arc(0, 0, R * 0.62, 0, TAU);
      ctx.fill();

      /* breathing rings */
      const radii = [0.4, 0.6, 0.8];
      radii.forEach((r, i) => {
        const rr = R * r * (1 + amp * Math.sin(breath - i * 0.8));
        ctx.beginPath();
        ctx.arc(0, 0, rr, 0, TAU);
        ctx.lineWidth = 1;
        ctx.strokeStyle = `rgba(${fg},${0.1 + 0.05 * (2 - i) + (m === "max" ? 0.06 : 0)})`;
        ctx.stroke();
      });

      /* mode motifs */
      const outer = R * 0.93;
      if (m === "auto") {
        /* a dotted ring that turns slowly, nothing else: calm */
        spin += N.reduced ? 0 : dt * 0.12;
        ctx.save();
        ctx.rotate(spin);
        ctx.setLineDash([1, 9]);
        ctx.lineCap = "round";
        ctx.lineWidth = 1.6;
        ctx.strokeStyle = `rgba(${mute},.5)`;
        ctx.beginPath();
        ctx.arc(0, 0, outer, 0, TAU);
        ctx.stroke();
        ctx.restore();
      } else if (m === "max") {
        /* ripples leave the core on a steady beat */
        ripAcc += N.reduced ? 0 : dt;
        if (ripAcc > 1.15) {
          ripAcc = 0;
          ripples.push(0);
        }
        for (let i = ripples.length - 1; i >= 0; i--) {
          ripples[i] += dt * 0.55;
          const p = ripples[i];
          if (p >= 1) { ripples.splice(i, 1); continue; }
          ctx.beginPath();
          ctx.arc(0, 0, R * (0.3 + 0.65 * p), 0, TAU);
          ctx.lineWidth = 1.2;
          ctx.strokeStyle = `rgba(${fg},${0.3 * (1 - p) * (1 - p)})`;
          ctx.stroke();
        }
        if (N.reduced) {
          ctx.beginPath();
          ctx.arc(0, 0, outer, 0, TAU);
          ctx.strokeStyle = `rgba(${fg},.35)`;
          ctx.lineWidth = 1.4;
          ctx.stroke();
        }
      } else if (m === "custom") {
        /* gauge: the commanded fan percent */
        ctx.beginPath();
        ctx.arc(0, 0, outer, 0, TAU);
        ctx.lineWidth = 2.5;
        ctx.strokeStyle = `rgba(${fg},.08)`;
        ctx.stroke();
        const a1 = -Math.PI / 2 + (clamp(st.pct, 0, 100) / 100) * TAU;
        ctx.beginPath();
        ctx.arc(0, 0, outer, -Math.PI / 2, a1);
        ctx.lineCap = "round";
        ctx.lineWidth = 2.5;
        ctx.strokeStyle = `rgba(${fg},.95)`;
        ctx.stroke();
        ctx.beginPath();
        ctx.arc(Math.cos(a1) * outer, Math.sin(a1) * outer, 4, 0, TAU);
        ctx.fillStyle = `rgb(${fg})`;
        ctx.fill();
      } else if (m === "curve") {
        /* dial: where the temperature sits on its curve, with a marker that follows it */
        const a0 = Math.PI * 0.75, span = Math.PI * 1.5;
        tempShown += (tn - tempShown) * (1 - Math.exp(-dt * 2));
        ctx.lineCap = "round";
        ctx.beginPath();
        ctx.arc(0, 0, outer, a0, a0 + span);
        ctx.lineWidth = 2.5;
        ctx.strokeStyle = `rgba(${fg},.08)`;
        ctx.stroke();
        for (let i = 0; i <= 12; i++) {
          const a = a0 + (span * i) / 12;
          ctx.beginPath();
          ctx.moveTo(Math.cos(a) * (outer - 8), Math.sin(a) * (outer - 8));
          ctx.lineTo(Math.cos(a) * (outer - 3), Math.sin(a) * (outer - 3));
          ctx.lineWidth = 1;
          ctx.strokeStyle = `rgba(${mute},.4)`;
          ctx.stroke();
        }
        const am = a0 + span * tempShown;
        ctx.beginPath();
        ctx.arc(0, 0, outer, a0, am);
        ctx.lineWidth = 2.5;
        ctx.strokeStyle = `rgba(${fg},.95)`;
        ctx.stroke();
        ctx.beginPath();
        ctx.arc(Math.cos(am) * outer, Math.sin(am) * outer, 4, 0, TAU);
        ctx.fillStyle = `rgb(${fg})`;
        ctx.fill();
      } else if (m === "smart") {
        /* three satellites; their speed follows load, their trail length follows the temperature trend */
        orbit += N.reduced ? 0 : dt * (0.35 + st.load / 100 * 1.6);
        const rs = [0.5, 0.7, 0.93];
        rs.forEach((r, i) => {
          const a = orbit * (1 - i * 0.22) * (i % 2 ? -1 : 1) + i * 2.1;
          const rr = R * r;
          const trail = 0.5 + clamp(st.trend, -1, 1) * 0.3 + 0.2;
          ctx.beginPath();
          ctx.arc(0, 0, rr, a - trail * (i % 2 ? -1 : 1), a);
          ctx.lineWidth = 1.6;
          ctx.lineCap = "round";
          ctx.strokeStyle = `rgba(${fg},.35)`;
          ctx.stroke();
          ctx.beginPath();
          ctx.arc(Math.cos(a) * rr, Math.sin(a) * rr, 3.2, 0, TAU);
          ctx.fillStyle = `rgb(${fg})`;
          ctx.fill();
        });
      }

      /* the fan */
      const n = 7, r0 = R * 0.07, r1 = R * 0.31;
      ctx.save();
      ctx.rotate(angle);
      ctx.fillStyle = `rgba(${fg},${m === "max" ? 0.95 : 0.82})`;
      for (let i = 0; i < n; i++) {
        ctx.save();
        ctx.rotate((i * TAU) / n);
        blade(ctx, r0, r1);
        ctx.fill();
        ctx.restore();
      }
      ctx.restore();
      ctx.beginPath();
      ctx.arc(0, 0, R * 0.055, 0, TAU);
      ctx.fillStyle = `rgb(${fg})`;
      ctx.fill();
      ctx.beginPath();
      ctx.arc(0, 0, R * 0.022, 0, TAU);
      ctx.fillStyle = `rgba(0,0,0,.45)`;
      ctx.fill();
    }

    let alive = true;
    const loop = (dt) => {
      if (!alive) return false;
      if (!host.isConnected) return;
      draw(dt);
    };
    N.raf.add(loop);
    if (N.reduced) draw(0.016);

    let prevTemp = null, prevT = 0;
    return {
      update(s) {
        if (!s) return;
        st.tRpm = s.cpu_fan_rpm;
        st.tTemp = Math.max(s.cpu_temp, s.gpu_temp || 0);
        st.tLoad = s.cpu_usage;
        st.tPct = s.fan_pct || 0;
        st.mode = s.fan_mode;
        const now = Date.now();
        if (prevTemp != null && now > prevT) st.trend = (s.cpu_temp - prevTemp) / ((now - prevT) / 1000) / 2;
        prevTemp = s.cpu_temp;
        prevT = now;
        if (N.reduced) draw(0.016);
      },
      destroy() {
        alive = false;
        ro.disconnect();
      },
    };
  };
})();
