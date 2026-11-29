/* Overview: is anything hot, are the fans doing their job, what draws power. Plus the two mode switches. */
(function () {
  const N = window.N, h = N.h, S = N.store;

  const heat = (s) => {
    const [name, v] = S.hottest(s);
    const state = v >= 90 ? "crit" : v >= 80 ? "warn" : "ok";
    const a = v >= 90 ? "Too hot" : v >= 80 ? "Running hot" : v >= 65 ? "Warm" : "Cool";
    const cpu = s.cpu_temp_valid ? "" : " The CPU has no sensor reading.";
    return { state, a, d: `Hottest is ${name} at ${N.int(v)} °C, ${N.int(100 - v)} °C under the limit.${cpu}` };
  };
  const fans = (s) => {
    const rpm = (s.cpu_fan_rpm || 0) + (s.gpu_fan_rpm || 0);
    if (rpm > 0) return { state: "ok", a: "Spinning", d: `CPU ${N.int(s.cpu_fan_rpm)} rpm, GPU ${N.int(s.gpu_fan_rpm)} rpm.` };
    const [name, v] = S.hottest(s);
    if (v >= 70) return { state: "crit", a: "Stopped while warm", d: `Both fans are at 0 rpm and ${name} is at ${N.int(v)} °C.`, act: s.fan_mode !== "curve" && ["curve", "Use Curve"] };
    if (s.fan_mode === "auto") return { state: "ok", a: "Stopped at idle", d: "Auto mode lets the fans stop when it's cool. Curve keeps air moving.", act: ["curve", "Use Curve"] };
    return { state: "warn", a: "Stopped", d: `${N.cap(s.fan_mode)} mode but both fans read 0 rpm.` };
  };
  const power = (s) => {
    const g = S.gpu[S.gpu.length - 1], awake = g && g.awake, b = S.bat;
    const cpu = s.cpu_temp_valid && s.cpu_power_w > 0 ? `CPU ${N.f1(s.cpu_power_w)} W` : `CPU ${N.int(s.cpu_usage)}% busy`;
    const gpu = g ? (awake ? `dGPU ${N.f1(g.power_w)} W` : "dGPU asleep") : "dGPU unknown";
    if (b && b.present && !b.ac_online && b.rate_w < 0) return { state: "ok", a: `${N.f1(-b.rate_w)} W from the battery`, d: `${gpu}, ${cpu}.` };
    const src = b && b.present ? (b.ac_online ? `On AC, battery ${N.int(b.percent)}%.` : `On battery, ${N.int(b.percent)}%.`) : "";
    return { state: "ok", a: awake ? `dGPU, ${N.f1(g.power_w)} W` : s.cpu_usage >= 50 ? `CPU, ${N.int(s.cpu_usage)}% busy` : "Idle", d: `${gpu}, ${cpu}. ${src}`.trim() };
  };

  N.views.overview = {
    mount(root) {
      const cells = ["Anything hot?", "Fans doing their job?", "What's drawing power?"].map((q) => ({
        dot: h("span.dot.idle"), a: h("div.a", h("span.sk", { style: "width:90px" })), d: h("div.d"), act: h("div.go"), q,
      }));
      const answers = h("section.panel.answers.c12", { "aria-label": "Summary" }, cells.map((c) => h("div.ans", h("div.q", c.dot, c.q), c.a, c.d, c.act)));

      const temps = h("section.panel.c8", { "aria-label": "Temperature" }, h("div.hd", h("h2", "Temperature")));
      const tChart = N.Chart(temps, {
        height: 170, unit: "°C", domain: [20, 100], ticks: [20, 40, 60, 80, 100], fill: true,
        data: () => S.snaps, refs: [{ v: 80, label: "80 warm" }, { v: 90, label: "90 hot" }],
        series: [{ label: "GPU", get: (s) => s.gpu_temp }, { label: "System", na: "unavailable", get: (s) => (s.sys_temp_valid ? s.sys_temp : null) }, { label: "CPU", na: "unavailable", get: (s) => (s.cpu_temp_valid ? s.cpu_temp : null) }],
        fmt: (v) => N.int(v), empty: "No reading",
      });

      /* vitals */
      const rows = [];
      const sparks = [];
      const row = (name, get, fmt, unit, dom, src, na) => {
        const v = h("div.v", "—");
        const sp = h("div");
        sparks.push(N.Spark(sp, { data: () => S[src], get, domain: dom }));
        const r = h("div.vrow", h("div.n", name), v, sp);
        rows.push({ v, r, get, fmt, unit, na });
        return r;
      };
      const vit = h("div.vit",
        h("div.vgrp", "Temperature"),
        row("GPU", (s) => s.gpu_temp, N.int, "°C", [20, 100], "snaps"),
        row("System", (s) => (s.sys_temp_valid ? s.sys_temp : null), N.int, "°C", [20, 100], "snaps"),
        row("CPU", (s) => (s.cpu_temp_valid ? s.cpu_temp : null), N.int, "°C", [20, 100], "snaps", "Unavailable"),
        h("div.vgrp", "Fans"),
        row("CPU fan", (s) => s.cpu_fan_rpm, N.int, "rpm", [0, 8000], "snaps"),
        row("GPU fan", (s) => s.gpu_fan_rpm, N.int, "rpm", [0, 8000], "snaps"),
        h("div.vgrp", "Load"),
        row("CPU", (s) => s.cpu_usage, N.int, "%", [0, 100], "snaps"),
        row("GPU", (s) => s.gpu_usage, N.int, "%", [0, 100], "snaps"),
        row("Memory", (s) => s.ram_usage, N.int, "%", [0, 100], "snaps"));
      const vitals = h("section.panel.c4.full-md", { "aria-label": "Readings" }, h("div.hd", h("h2", "Readings"), h("div.grow"), h("span.sub", "last " + rangeLabel())), vit);

      const fanP = h("section.panel.c4", h("div.hd", h("h2", "Fan speed")));
      N.Chart(fanP, { height: 130, unit: "rpm", domain: [0, 8000], ticks: [0, 2000, 4000, 6000, 8000], data: () => S.snaps,
        series: [{ label: "CPU", get: (s) => s.cpu_fan_rpm }, { label: "GPU", get: (s) => s.gpu_fan_rpm }], fmt: (v) => N.int(v) });
      const loadP = h("section.panel.c4", h("div.hd", h("h2", "Load")));
      N.Chart(loadP, { height: 130, unit: "%", domain: [0, 100], ticks: [0, 25, 50, 75, 100], data: () => S.snaps,
        series: [{ label: "CPU", get: (s) => s.cpu_usage }, { label: "GPU", get: (s) => s.gpu_usage }, { label: "Memory", get: (s) => s.ram_usage }], fmt: (v) => N.int(v) });

      /* modes + recent */
      const fm = N.fanModeSeg(), om = N.opModeSeg();
      const evBox = h("div.events");
      const modes = h("section.panel.c4.full-md", { "aria-label": "Modes" },
        h("div.hd", h("h2", "Fan mode")), fm.el,
        h("div.hd", { style: "margin-top:14px" }, h("h2", "Performance mode")), om.el,
        h("div.rule"),
        h("div.hd", h("h2", "Recent"), h("div.grow"), h("button.btn.ghost.sm", { type: "button", onclick: () => (location.hash = "activity") }, "All activity")),
        evBox);

      root.classList.add("fixed"); // rows share the window height instead of growing with their content
      root.append(N.page("Overview", N.rangeSeg()), h("div.grid.fill.r-ov", answers, temps, vitals, fanP, loadP, modes));

      function paint(what) {
        const s = S.snap;
        if (!s) return;
        [heat(s), fans(s), power(s)].forEach((x, i) => {
          const c = cells[i];
          c.dot.className = "dot " + x.state;
          c.a.textContent = x.a;
          c.d.textContent = x.d;
          c.act.replaceChildren(x.act ? h("button.btn.sm", { type: "button", onclick: () => fm.pick(x.act[0]) }, x.act[1]) : "");
        });
        rows.forEach((r) => {
          const val = r.get(s);
          const bad = val == null;
          r.v.className = "v" + (bad ? " na" : r.unit === "°C" && val >= 90 ? " crit" : r.unit === "°C" && val >= 80 ? " hot" : "");
          r.v.replaceChildren(bad ? r.na || "—" : [r.fmt(val), h("small", " " + r.unit)]);
        });
        fm.update(s);
        om.update(s);
        const ev = S.events.slice(-4).reverse();
        evBox.replaceChildren(...(ev.length ? ev.map(N.eventRow) : [h("p.empty", "Nothing has happened yet.")]));
      }
      function rangeLabel() {
        return S.range === 60000 ? "minute" : S.range === 300000 ? "5 minutes" : "30 minutes";
      }
      const off = S.on((what) => {
        if (what === "range") vitals.querySelector(".hd .sub").textContent = "last " + rangeLabel();
        paint(what);
      });
      paint();
      return { destroy: off };
    },
  };

  /* One line of the event list, shared with the Activity screen. */
  N.eventRow = (e) =>
    h("div.ev", h("time", { datetime: new Date(e.t).toISOString() }, N.clock(e.t)), h("span.dot." + (e.level === "crit" ? "crit" : e.level === "warn" ? "warn" : "idle")), h("div", h("div.tt", e.title), e.detail && h("div.dd", e.detail)));
})();
