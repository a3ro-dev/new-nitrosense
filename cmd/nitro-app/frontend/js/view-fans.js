/* Fans: mode, manual speed, the editable curve, and live RPM. Also the two mode switches Overview reuses. */
(function () {
  const N = window.N, h = N.h, S = N.store;
  N.customPct = 50;

  const FAN = [["auto", "Auto"], ["max", "Max"], ["custom", "Custom"], ["curve", "Curve"], ["smart", "Smart"]];
  const FAN_TXT = {
    auto: "The firmware decides. The fans can stop completely when the laptop is cool.",
    max: "Both fans at full speed.",
    custom: "A fixed speed for each fan.",
    curve: "Speed follows your curve, based on the hottest sensor.",
    smart: "Follows the curve, and speeds up early when load or temperature starts climbing.",
  };

  N.fanModeSeg = function () {
    let cur = null;
    const seg = N.seg(FAN.map(([value, label]) => ({ value, label })), null, pick, { label: "Fan mode" });
    async function pick(m) {
      if (m === cur) return;
      const prev = cur;
      cur = m;
      seg.set(m);
      try {
        await N.api.setFanMode(m, N.customPct, N.customPct);
        N.toast("Fans set to " + FAN.find((f) => f[0] === m)[1], "ok");
      } catch (e) {
        cur = prev;
        seg.set(prev);
        N.err("Couldn't change the fan mode.", e);
      }
    }
    return {
      el: seg.el, pick,
      update(s) {
        cur = s.fan_mode;
        seg.set(cur);
        if (cur === "custom" && s.fan_pct > 0) N.customPct = s.fan_pct;
      },
    };
  };

  /* What each performance mode really sets (internal/core/profile.go). */
  const MODE_INFO_LINUX = {
    whisper: "Acer quiet mode, power-saver CPU EPP, dGPU clocks capped at 1.2 GHz (needs sudo). Quietest.",
    eco: "Acer eco mode with power-saver CPU EPP.",
    quiet: "Acer quiet mode: lower CPU and GPU limits with power-saver EPP.",
    balanced: "Acer balanced mode with balanced CPU EPP.",
    performance: "Acer performance mode: unlocks 75 W GPU Dynamic Boost and performance CPU EPP.",
    turbo: "Acer turbo mode with performance CPU EPP.",
  };
  const MODE_INFO_WIN = {
    whisper: "Acer quiet, Windows best efficiency, dGPU clocks held to 1.2 GHz (that part needs admin). Quietest.",
    eco: "Acer's battery mode and Windows best efficiency.",
    quiet: "Acer quiet: lower CPU and GPU limits. Windows best efficiency.",
    balanced: "Acer balanced and Windows balanced.",
    performance: "Acer performance: the dGPU may draw 75 W. Windows best performance.",
    turbo: "Acer turbo and Windows best performance.",
    ultimate: "Acer performance on Windows' Ultimate Performance plan: the CPU never clocks down at idle.",
  };
  N.modeInfo = () => (N.isLinux ? MODE_INFO_LINUX : MODE_INFO_WIN);
  Object.defineProperty(N, "MODE_INFO", { get: N.modeInfo, configurable: true });

  /* The mode picker, with the mode's loop (rendered with raea, assets/raea/modes.tsx) behind its name. */
  N.opModeSeg = function () {
    const vids = [0, 1].map(() => h("video.modevid", { muted: true, loop: true, playsinline: true, "aria-hidden": "true", preload: "auto" }));
    vids.forEach((v) => (v.muted = true));
    let front = 0, shown = null;
    const show = (m) => {
      if (!m || m === shown || N.reduced) return;
      shown = m;
      const next = vids[1 - front];
      next.src = N.asset("media/modes/" + m + ".mp4");
      next.play().catch(() => {});
      next.classList.add("on");
      vids[front].classList.remove("on");
      front = 1 - front;
    };
    const stage = h("div.modestage", vids);
    const desc = h("p.dim.small.modedesc");
    const box = h("div.modeseg", h("span.sk", { style: "width:260px;height:30px;border-radius:10px" }));
    const wrap = h("div.modepick", stage, desc, box);
    let seg = null, cur = null;
    const paintDesc = () => (desc.textContent = N.modeInfo()[cur] || "");
    N.api.operatingModes().then(
      (list) => {
        if (!list || !list.length) return box.replaceChildren(h("span.dim", "This model has no performance modes."));
        seg = N.seg(list.map((m) => ({ value: m, label: N.cap(m) })), cur, async (m) => {
          const prev = cur;
          cur = m;
          seg.set(m);
          show(m);
          paintDesc();
          try {
            await N.api.setOperatingMode(m);
            N.toast(N.cap(m) + " mode on", "ok");
          } catch (e) {
            if (/ is on, but /.test(e.message)) return N.toast(N.cap(e.message), "warn", 7000); // the Acer part stuck
            cur = prev;
            seg.set(prev);
            show(prev);
            paintDesc();
            N.err("Couldn't change the mode.", e);
          }
        }, { label: "Performance mode" });
        box.replaceChildren(seg.el);
      },
      () => box.replaceChildren(h("span.dim", "Couldn't read the performance modes."))
    );
    return {
      el: wrap,
      update(s) {
        cur = s.operating_mode;
        if (seg) seg.set(cur);
        show(cur);
        paintDesc();
      },
    };
  };

  /* ---- curve maths, mirroring internal/curve ---- */
  const LIM = { minPts: 2, maxPts: 10, tMin: 20, tMax: 100, topMinPct: 70, topMaxTemp: 90 };
  const pctAt = (pts, t) => {
    if (t <= pts[0].temp) return pts[0].pct;
    for (let i = 1; i < pts.length; i++)
      if (t <= pts[i].temp) return pts[i - 1].pct + ((t - pts[i - 1].temp) * (pts[i].pct - pts[i - 1].pct)) / (pts[i].temp - pts[i - 1].temp);
    return pts[pts.length - 1].pct;
  };
  const problem = (pts) => {
    if (pts.length < LIM.minPts || pts.length > LIM.maxPts) return `A curve needs ${LIM.minPts} to ${LIM.maxPts} points.`;
    const last = pts[pts.length - 1];
    if (last.pct < LIM.topMinPct || last.temp > LIM.topMaxTemp) return `The curve has to reach ${LIM.topMinPct}% by ${LIM.topMaxTemp} °C.`;
    return "";
  };

  const NS = "http://www.w3.org/2000/svg";
  const sv = (tag, a, ...kids) => {
    const e = document.createElementNS(NS, tag);
    for (const k in a || {}) e.setAttribute(k, a[k]);
    kids.forEach((x) => x && e.append(x.nodeType ? x : document.createTextNode(x)));
    return e;
  };

  function CurveEditor(host, onCommit) {
    const m = { l: 40, r: 14, t: 12, b: 28 };
    const box = h("div.curve");
    const readout = h("div.readout", { hidden: true });
    host.append(box);
    let pts = [], W = 600, H = 300, drag = -1, sel = -1, hot = null, off = false, timer = 0, refocus = false, rendering = false;
    const x = (t) => m.l + ((t - LIM.tMin) / (LIM.tMax - LIM.tMin)) * (W - m.l - m.r);
    const y = (p) => m.t + (1 - p / 100) * (H - m.t - m.b);
    const tAt = (px) => LIM.tMin + ((px - m.l) / (W - m.l - m.r)) * (LIM.tMax - LIM.tMin);
    const pAt = (py) => 100 * (1 - (py - m.t) / (H - m.t - m.b));

    function render() {
      const s = sv("svg", { viewBox: `0 0 ${W} ${H}`, width: W, height: H, role: "group", "aria-label": "Fan curve editor" });
      for (let p = 0; p <= 100; p += 25) {
        s.append(sv("line", { class: "gl", x1: m.l, x2: W - m.r, y1: y(p), y2: y(p) }));
        s.append(sv("text", { class: "lbl", x: m.l - 8, y: y(p) + 4, "text-anchor": "end" }, p + "%"));
      }
      for (let t = LIM.tMin; t <= LIM.tMax; t += 10) {
        s.append(sv("line", { class: "gl", x1: x(t), x2: x(t), y1: m.t, y2: H - m.b }));
        s.append(sv("text", { class: "lbl", x: x(t), y: H - 8, "text-anchor": "middle" }, t + (t === LIM.tMax ? " °C" : "")));
      }
      if (pts.length) {
        /* flat to the left of the first point and to the right of the last, as the controller does */
        const mid = pts.map((p) => `L${x(p.temp)},${y(p.pct)}`).join("");
        const full = `M${x(LIM.tMin)},${y(pts[0].pct)}${mid}L${x(LIM.tMax)},${y(pts[pts.length - 1].pct)}`;
        s.append(sv("path", { class: "ar", d: full + `L${x(LIM.tMax)},${y(0)}L${x(LIM.tMin)},${y(0)}Z` }));
        s.append(sv("path", { class: "ln", d: full }));
        if (hot != null) {
          s.append(sv("line", { class: "now", x1: x(hot), x2: x(hot), y1: m.t, y2: H - m.b }));
          s.append(sv("circle", { class: "nowdot", cx: x(hot), cy: y(pctAt(pts, hot)), r: 4.5 }));
        }
        pts.forEach((p, i) => {
          const g = sv("g", { "data-i": i });
          g.append(sv("circle", { class: "hit", cx: x(p.temp), cy: y(p.pct), r: 15 }));
          g.append(sv("circle", {
            class: "pt" + (drag === i ? " drag" : ""), cx: x(p.temp), cy: y(p.pct), r: 5, tabindex: 0, role: "slider",
            "aria-label": `Point ${i + 1}`, "aria-valuetext": `${p.temp} °C, ${p.pct} percent`, "aria-valuenow": p.pct, "aria-valuemin": 0, "aria-valuemax": 100,
          }));
          s.append(g);
        });
      }
      rendering = true; // swapping the svg drops focus; that isn't the user leaving
      box.replaceChildren(s, readout);
      rendering = false;
      if (sel >= 0 && pts[sel]) {
        if (refocus) {
          const el = s.querySelector(`g[data-i="${sel}"] .pt`);
          if (el) el.focus({ preventScroll: true });
        }
        showReadout(sel);
      } else readout.hidden = true;
    }
    function showReadout(i) {
      const p = pts[i];
      readout.textContent = `${p.temp} °C → ${p.pct}%`;
      readout.style.left = x(p.temp) + "px";
      readout.style.top = y(p.pct) + "px";
      readout.hidden = false;
    }
    function clamp(i, t, p) {
      const n = pts.length;
      const lo = i === 0 ? LIM.tMin : pts[i - 1].temp + 1, hi = i === n - 1 ? LIM.topMaxTemp : pts[i + 1].temp - 1;
      let pl = i === 0 ? 0 : pts[i - 1].pct;
      const ph = i === n - 1 ? 100 : pts[i + 1].pct;
      if (i === n - 1) pl = Math.max(pl, LIM.topMinPct);
      return { temp: Math.round(Math.min(hi, Math.max(lo, t))), pct: Math.round(Math.min(ph, Math.max(pl, p))) };
    }
    const local = (e) => {
      const r = box.getBoundingClientRect();
      return [(e.clientX - r.left) * (W / r.width), (e.clientY - r.top) * (H / r.height)];
    };
    const commit = (delay) => {
      clearTimeout(timer);
      timer = setTimeout(() => onCommit(pts.map((p) => ({ ...p }))), delay);
    };
    box.addEventListener("pointerdown", (e) => {
      const g = e.target.closest("g[data-i]");
      if (!g || e.button) return;
      /* No re-render here: replacing the node would swallow the double-click that removes a point. */
      drag = sel = +g.dataset.i;
      refocus = false;
      let moved = false;
      e.preventDefault();
      const dot = g.querySelector(".pt");
      dot.classList.add("drag");
      dot.focus({ preventScroll: true });
      showReadout(sel);
      const move = (ev) => {
        const [px, py] = local(ev);
        const next = clamp(drag, tAt(px), pAt(py));
        if (!moved && next.temp === pts[drag].temp && next.pct === pts[drag].pct) return;
        moved = true;
        pts[drag] = next;
        render();
      };
      const up = () => {
        window.removeEventListener("pointermove", move);
        window.removeEventListener("pointerup", up);
        const i = drag;
        drag = -1;
        if (!moved) return box.querySelectorAll(".pt")[i]?.classList.remove("drag");
        render();
        commit(0);
      };
      window.addEventListener("pointermove", move);
      window.addEventListener("pointerup", up);
    });
    box.addEventListener("dblclick", (e) => {
      const g = e.target.closest("g[data-i]");
      if (g) return remove(+g.dataset.i);
      const [px, py] = local(e);
      if (px < m.l || px > W - m.r || py < m.t || py > H - m.b) return;
      if (pts.length >= LIM.maxPts) return N.toast(`That's the most points a curve can have (${LIM.maxPts}).`, "err");
      const t = Math.round(tAt(px));
      if (pts.some((p) => p.temp === t) || t > LIM.topMaxTemp) return;
      const at = pts.findIndex((p) => p.temp > t);
      pts.splice(at < 0 ? pts.length : at, 0, { temp: t, pct: Math.round(pctAt(pts, t)) });
      sel = pts.findIndex((p) => p.temp === t);
      render();
      commit(0);
    });
    function remove(i) {
      if (pts.length <= LIM.minPts) return N.toast(`A curve needs at least ${LIM.minPts} points.`, "err");
      const next = pts.filter((_, j) => j !== i), why = problem(next);
      if (why) return N.toast(why, "err");
      pts = next;
      sel = -1;
      render();
      commit(0);
    }
    box.addEventListener("keydown", (e) => {
      const g = e.target.closest("g[data-i]");
      if (!g) return;
      const i = +g.dataset.i;
      if (e.key === "Delete" || e.key === "Backspace") return e.preventDefault(), remove(i);
      const k = { ArrowLeft: [-1, 0], ArrowRight: [1, 0], ArrowUp: [0, 1], ArrowDown: [0, -1] }[e.key];
      if (!k) return;
      e.preventDefault();
      const st = e.shiftKey ? 5 : 1;
      sel = i;
      pts[i] = clamp(i, pts[i].temp + k[0] * st, pts[i].pct + k[1] * st);
      refocus = true;
      render();
      commit(500);
    });
    box.addEventListener("focusin", (e) => {
      const g = e.target.closest("g[data-i]");
      if (g && drag < 0) (sel = +g.dataset.i), (refocus = true), showReadout(sel);
    });
    box.addEventListener("focusout", () => {
      if (drag < 0 && !rendering) (sel = -1), (refocus = false), (readout.hidden = true);
    });
    new ResizeObserver((en) => {
      W = Math.max(280, en[0].contentRect.width);
      H = Math.max(220, Math.min(340, W * 0.5));
      render();
    }).observe(box);
    return {
      set(p) { if (drag < 0 && !timer) (pts = p.map((q) => ({ ...q }))), render(); },
      done() { timer = 0; },
      mark(t) { if (drag < 0 && hot !== t) (hot = t), render(); },
      off(v) { if (v !== off) (off = v), box.classList.toggle("off", v); },
    };
  }

  N.views.fans = {
    mount(root) {
      const fm = N.fanModeSeg();
      const desc = h("p.lead", { style: "margin:10px 0 0;min-height:2.9em" });

      /* custom speeds */
      let linked = true;
      const sl = (label) => {
        const out = h("output", "—");
        const r = N.slider(0, 100, 1, N.customPct, (v) => (out.textContent = v + "%"), () => apply());
        r.setAttribute("aria-label", label + " fan speed");
        return { r, out, el: h("div.sl", h("span.mute", label), r, out) };
      };
      const sc = sl("CPU"), sg = sl("GPU");
      const link = N.switch("Move both fans together", true, (v) => ((linked = v), link.set(v)));
      const customBox = h("div", { hidden: true, style: "margin-top:12px" },
        sc.el, sg.el, h("div.row", { style: "padding-bottom:0" }, h("div.t", h("span", "Move both fans together")), link));
      [[sc, sg], [sg, sc]].forEach(([a, b]) => a.r.addEventListener("input", () => linked && (b.r.set(+a.r.value), (b.out.textContent = a.r.value + "%"))));
      async function apply() {
        N.customPct = +sc.r.value;
        try {
          await N.api.setFanMode("custom", +sc.r.value, +sg.r.value);
        } catch (e) {
          N.err("Couldn't set the fan speed.", e);
        }
      }

      /* live readout */
      const fan = (name) => {
        const big = h("div.big", "—"), bar = h("i"), pct = h("span.dim.small");
        return { big, bar, pct, el: h("div", h("div.row", { style: "padding:0" }, h("div.t", h("span", name + " fan"), big), pct), h("div.bar", { style: "margin-top:6px" }, bar)) };
      };
      const fc = fan("CPU"), fg = fan("GPU");
      const drv = h("dl.mini");
      const modeP = h("section.panel.c5", { "aria-label": "Fan mode" },
        h("div.hd", h("h2", "Mode")), fm.el, desc, customBox, h("div.rule"), h("div.hd", h("h2", "Right now")), h("div.split", fc.el, fg.el), h("div.rule"), h("div.hd", h("h2", "What drives the fans")), drv);

      /* curve */
      let sending = 0;
      const status = h("span.sub");
      const reset = h("button.btn.sm", { type: "button", onclick: doReset }, N.icon("reset", 14), "Reset");
      const curveP = h("section.panel.c7", { "aria-label": "Fan curve" }, h("div.hd", h("h2", "Curve"), status, h("div.grow"), reset));
      const ed = CurveEditor(curveP, async (pts) => {
        const n = ++sending;
        try {
          await N.api.setFanCurve(pts);
          say("Saved");
        } catch (e) {
          if (n === sending) {
            N.err("The curve wasn't accepted.", e);
            reload();
          }
        }
        ed.done();
        paint();
      });
      curveP.append(h("p.dim.small", { style: "margin-top:8px" }, "Drag a point. Double-click the line to add one, or a point to remove it. Arrow keys nudge the selected point."));
      let flash = "", flashAt = 0;
      const say = (t) => ((flash = t), (flashAt = Date.now()));
      async function reload() {
        try {
          ed.set(await N.api.fanCurve());
        } catch (e) {
          N.err("Couldn't read the curve.", e);
        }
      }
      async function doReset() {
        try {
          const d = await N.api.defaultCurve();
          await N.api.setFanCurve(d);
          ed.set(d);
          say("Back to the default");
          paint();
        } catch (e) {
          N.err("Couldn't reset the curve.", e);
        }
      }

      const rpmP = h("section.panel.c12", h("div.hd", h("h2", "Fan speed")));
      N.Chart(rpmP, {
        height: 220, unit: "rpm", domain: [0, 8000], ticks: [0, 2000, 4000, 6000, 8000], data: () => S.snaps,
        series: [{ label: "CPU fan", get: (s) => s.cpu_fan_rpm }, { label: "GPU fan", get: (s) => s.gpu_fan_rpm }],
      });

      root.classList.add("fixed");
      root.append(N.page("Fans", N.rangeSeg()), h("div.grid.fill.r-fa", modeP, curveP, rpmP));

      function paint() {
        const s = S.snap;
        if (!s) return;
        fm.update(s);
        desc.textContent = FAN_TXT[s.fan_mode] || "";
        customBox.hidden = s.fan_mode !== "custom";
        if (s.fan_mode === "custom" && !(document.activeElement && document.activeElement.matches("input[type=range]"))) {
          const v = s.fan_pct || N.customPct;
          [sc, sg].forEach((c) => (c.r.set(v), (c.out.textContent = v + "%")));
        }
        [[fc, s.cpu_fan_rpm], [fg, s.gpu_fan_rpm]].forEach(([f, rpm]) => {
          f.big.replaceChildren(N.int(rpm), h("small", " rpm"));
          f.bar.style.transform = `scaleX(${Math.min(1, rpm / 8000)})`;
          f.pct.textContent = rpm ? "" : "stopped";
        });
        const used = s.fan_mode === "curve" || s.fan_mode === "smart";
        ed.off(!used);
        status.textContent = flash || (used ? (s.fan_pct ? `Commanding ${s.fan_pct}%` : "") : `Not used in ${N.cap(s.fan_mode)} mode. Pick Curve or Smart to apply it.`);
        const hot = S.driving(s), cpuHot = s.cpu_temp_valid ? s.cpu_temp - 10 : -1;
        const who = hot === cpuHot ? "CPU (counts 10 °C cooler)" : hot === s.gpu_temp ? "GPU" : "System";
        drv.replaceChildren(h("dt", "Hottest sensor"), h("dd", `${who} ${N.int(hot)} °C`), h("dt", "Target speed"), h("dd", s.fan_pct ? s.fan_pct + "%" : used ? "—" : "Set by " + N.cap(s.fan_mode)));
        ed.mark(Math.round(hot * 10) / 10);
      }
      const off = S.on((w) => w === "snap" && ((Date.now() - flashAt > 4000 && (flash = "")), paint()));
      reload().then(paint);
      return { destroy: off };
    },
  };
})();
