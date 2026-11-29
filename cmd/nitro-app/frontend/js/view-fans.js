/* Fans (mode + custom speeds) and Performance (operating mode). */
(function () {
  const N = window.N, h = N.h;

  const MODES = [
    { value: "auto", label: "Auto", note: "The EC decides. Fans may stop completely when the laptop is idle." },
    { value: "max", label: "Max", note: "Both fans at full speed. Loudest, coolest." },
    { value: "custom", label: "Custom", note: "Hold each fan at a speed you pick." },
    { value: "curve", label: "Curve", note: "Fan speed follows temperature along a set curve." },
    { value: "smart", label: "Smart", note: "Reacts to load and to how fast temperatures are rising." },
  ];

  N.views.fans = {
    title: "Fans",
    sub: "Pick how the fans are driven.",
    mount(root) {
      const S = N.store;
      let mode = null;
      let busy = false;
      let linked = true;
      const pctv = { cpu: 50, gpu: 50 };

      const note = h("p.mode-note", " ");
      const seg = N.seg(MODES.map((m) => ({ value: m.value, label: m.label })), null, pick, { label: "Fan mode" });

      async function pick(v) {
        if (busy || v === mode) return;
        busy = true;
        seg.busy(true);
        const prev = mode;
        mode = v;
        seg.set(v);
        showNote();
        try {
          await N.api.setFanMode(v, pctv.cpu, pctv.gpu);
          N.toast("Fan mode: " + MODES.find((m) => m.value === v).label, "ok");
        } catch (e) {
          mode = prev;
          seg.set(prev);
          showNote();
          N.err("Couldn't change the fan mode.", e);
        }
        busy = false;
        seg.busy(false);
        syncSliders();
      }
      function showNote() {
        const m = MODES.find((x) => x.value === mode);
        note.textContent = m ? m.note : " ";
      }

      const refs = {};
      function build(key, label) {
        const rpm = h("span.val.num", "—");
        const cmd = h("span.sub.num", "");
        const fill = h("i");
        const bar = h("div.bar", fill);
        const out = h("span.num", "50%");
        const sl = N.slider(0, 100, 1, 50, (v) => {
          out.textContent = v + "%";
          pctv[key] = v;
          if (linked) {
            const ok = key === "cpu" ? "gpu" : "cpu";
            pctv[ok] = v;
            refs[ok].sl.set(v);
            refs[ok].out.textContent = v + "%";
          }
        }, commit);
        sl.setAttribute("aria-label", label + " speed");
        refs[key] = { sl, out, rpm, cmd, fill };
        return h(
          "section.card.fan",
          { "aria-label": label },
          h("div.card-head", h("h2", label), cmd),
          h("div.m-val", rpm, h("span.unit", "rpm")),
          bar,
          h("div.slider-row", h("span.sub", "Speed"), out),
          sl
        );
      }
      async function commit() {
        if (mode !== "custom") return;
        try {
          await N.api.setFanMode("custom", pctv.cpu, pctv.gpu);
          N.toast(`Custom speed: CPU ${pctv.cpu}%, GPU ${pctv.gpu}%`, "ok");
        } catch (e) {
          N.err("Couldn't set the fan speed.", e);
        }
      }
      const cpu = build("cpu", "CPU fan");
      const gpu = build("gpu", "GPU fan");
      const link = h("button.switch", { type: "button", role: "switch", "aria-checked": "true", "aria-label": "Link both fans", onclick: () => {
        linked = !linked;
        link.setAttribute("aria-checked", linked);
      } });
      const hint = h("p.sub.hint", "Switch to Custom to set a speed.");

      function syncSliders() {
        const on = mode === "custom";
        ["cpu", "gpu"].forEach((k) => (refs[k].sl.disabled = !on));
        hint.style.opacity = on ? 0 : 1;
        link.disabled = !on;
      }

      const plot = h("div.plot");
      const chart = N.Chart(plot, {
        series: [{ get: () => S.h.cpuFan, tone: "a", label: "CPU" }, { get: () => S.h.gpuFan, tone: "b", label: "GPU" }],
        minSpan: 800, floor0: true, fmt: (v) => N.int(v) + " rpm",
      });
      const hist = h("section.card.metric.wide", { "aria-label": "Fan speed history" },
        h("div.card-head", h("h2", "Fan speed, last 5 minutes"), h("div.legend", h("span", h("i"), "CPU"), h("span", h("i.b"), "GPU"))), plot);
      const page = h("div.fans", h("div.fans-head", seg.el, h("label.link", h("span", "Link both fans"), link)), note, h("div.grid.two", cpu, gpu), hint, hist);
      root.append(page);

      let seeded = false;
      const apply = (s) => {
        if (!s) return;
        if (!busy) {
          mode = s.fan_mode;
          seg.set(mode);
          showNote();
        }
        N.num(refs.cpu.rpm, s.cpu_fan_rpm, N.int);
        N.num(refs.gpu.rpm, s.gpu_fan_rpm, N.int);
        const max = 6500;
        refs.cpu.fill.style.transform = `scaleX(${Math.min(1, s.cpu_fan_rpm / max)})`;
        refs.gpu.fill.style.transform = `scaleX(${Math.min(1, s.gpu_fan_rpm / max)})`;
        const c = s.fan_pct ? `Commanded ${s.fan_pct}%` : mode === "auto" ? "EC controlled" : "";
        refs.cpu.cmd.textContent = c;
        refs.gpu.cmd.textContent = c;
        if (!seeded && s.fan_pct) {
          seeded = true;
          pctv.cpu = pctv.gpu = s.fan_pct;
          ["cpu", "gpu"].forEach((k) => { refs[k].sl.set(s.fan_pct); refs[k].out.textContent = s.fan_pct + "%"; });
        }
        syncSliders();
      };
      if (S.snap) apply(S.snap);
      else syncSliders();
      const off = S.on(apply);
      return { destroy() { off(); chart.destroy(); } };
    },
  };

  /* ---------------- Performance ---------------- */
  const OP_NOTE = {
    quiet: "Lower power and noise. Slower under heavy load.",
    balanced: "The everyday setting.",
    performance: "Higher sustained clocks. Fans run louder.",
    turbo: "Most power and heat. Best used plugged in.",
  };

  N.views.performance = {
    title: "Performance",
    sub: "How hard the machine is allowed to work.",
    mount(root) {
      const S = N.store;
      let cur = S.snap && S.snap.operating_mode;
      let busy = false;
      const list = h("div.ops", { role: "radiogroup", "aria-label": "Operating mode" }, [1, 2, 3, 4].map(() => h("div.op.skel", h("span.sk", { style: "width:60%;height:16px" }), h("span.sk", { style: "width:90%;height:12px;margin-top:10px" }))));
      const charts = [];
      const vals = [];
      const live = (label, key, unit, fmt, opt) => {
        const val = h("span.val.num", "—");
        const host = h("div.plot");
        charts.push(N.Chart(host, Object.assign({ series: [{ get: () => S.h[key], tone: "a" }], fmt: (v) => fmt(v) + " " + unit }, opt)));
        vals.push((s) => N.num(val, key === "cpu" ? s.cpu_temp : s.cpu_usage, fmt));
        return h("section.card.metric", { "aria-label": label }, h("div.card-head", h("h2", label)), h("div.m-val", val, h("span.unit", unit)), host);
      };
      root.append(h("div.perf", list,
        h("h2.sect", "What it's doing to the machine"),
        h("div.grid.two", live("CPU temperature", "cpu", "°C", N.f1, { minSpan: 12 }), live("CPU usage", "cpuUse", "%", N.int, { fixed: [0, 100] }))));
      let items = [];

      function paint() {
        items.forEach((b) => b.setAttribute("aria-checked", b.dataset.v === cur));
        items.forEach((b) => (b.tabIndex = b.dataset.v === cur ? 0 : -1));
        if (items.length && !items.some((b) => b.tabIndex === 0)) items[0].tabIndex = 0;
      }
      async function pick(v) {
        if (busy || v === cur) return;
        busy = true;
        const prev = cur;
        cur = v;
        paint();
        try {
          await N.api.setOperatingMode(v);
          N.toast("Performance mode: " + N.cap(v), "ok");
        } catch (e) {
          cur = prev;
          paint();
          N.err("Couldn't change the performance mode.", e);
        }
        busy = false;
      }
      let dead = false;
      N.api.operatingModes().then(
        (modes) => {
          if (dead) return;
          list.replaceChildren();
          items = (modes || []).map((m, i) =>
            h("button.op", { type: "button", role: "radio", "data-v": m, onclick: () => pick(m) },
              h("span.op-top", h("span.op-name", N.cap(m)), h("span.op-check", N.icon("check", 14))),
              h("span.op-note", OP_NOTE[m] || ""),
              h("span.op-bars", [0, 1, 2, 3].map((j) => h("i" + (j <= i * (3 / Math.max(1, modes.length - 1)) ? ".on" : ""))))
            )
          );
          if (!items.length) list.append(h("p.empty", "No modes reported by this machine."));
          list.append(...items);
          paint();
        },
        (e) => {
          if (dead) return;
          list.replaceChildren(h("p.empty", "Couldn't read the performance modes."));
          N.err("Couldn't read the performance modes.", e);
        }
      );
      list.addEventListener("keydown", (e) => {
        const d = e.key === "ArrowRight" || e.key === "ArrowDown" ? 1 : e.key === "ArrowLeft" || e.key === "ArrowUp" ? -1 : 0;
        if (!d || !items.length) return;
        e.preventDefault();
        const i = items.findIndex((b) => b.dataset.v === cur);
        const nb = items[(i + d + items.length) % items.length];
        nb.focus();
        pick(nb.dataset.v);
      });
      const off = S.on((s) => {
        if (s) vals.forEach((f) => f(s));
        if (s && !busy && s.operating_mode !== cur) {
          cur = s.operating_mode;
          paint();
        }
      });
      if (S.snap) vals.forEach((f) => f(S.snap));
      return { destroy() { dead = true; off(); charts.forEach((c) => c.destroy()); } };
    },
  };
})();
