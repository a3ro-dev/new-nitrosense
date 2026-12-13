/* Thermals: temperatures against fixed limits, the CPU sensor (only when it is real), and load. */
(function () {
  const N = window.N, h = N.h, S = N.store;

  N.views.thermals = {
    mount(root) {
      const temps = h("section.panel.c8", { "aria-label": "Temperature" }, h("div.hd", h("h2", "Temperature")));
      N.Chart(temps, {
        height: 300, unit: "°C", domain: [20, 100], ticks: [20, 40, 60, 80, 100], fill: true, data: () => S.snaps,
        refs: [{ v: 80, label: "80 warm" }, { v: 90, label: "90 hot" }],
        series: [{ label: "GPU", get: (s) => s.gpu_temp }, { label: "System", na: "unavailable", get: (s) => (s.sys_temp_valid ? s.sys_temp : null) }, { label: "CPU", na: "unavailable", get: (s) => (s.cpu_temp_valid ? s.cpu_temp : null) }],
      });

      /* CPU */
      const cpuBody = h("div");
      const cpu = h("section.panel.c4", { "aria-label": "CPU sensor" }, h("div.hd", h("h2", "CPU")), cpuBody);

      const load = h("section.panel.c8", h("div.hd", h("h2", "Load")));
      N.Chart(load, {
        height: 220, unit: "%", domain: [0, 100], ticks: [0, 25, 50, 75, 100], data: () => S.snaps,
        series: [{ label: "CPU", get: (s) => s.cpu_usage }, { label: "GPU", get: (s) => s.gpu_usage }, { label: "Memory", get: (s) => s.ram_usage }],
      });

      const statBody = h("div");
      const stats = h("section.panel.c4", h("div.hd", h("h2", "Range"), h("div.grow"), h("span.sub", "")), statBody);

      root.classList.add("fixed");
      root.append(N.page("Thermals", N.rangeSeg()), h("div.grid.fill.r-th", temps, cpu, load, stats));

      function paintCPU(s) {
        if (!s) return;
        if (!s.cpu_temp_valid) {
          cpuBody.replaceChildren(
            h("div.big", { style: "color:var(--fg3)" }, "Unavailable"),
            h("p.lead", { style: "margin-top:8px" }, N.isLinux ? "Nitro reads the CPU from Linux coretemp hwmon. The EC's own value is stuck at 25 °C, so it isn't shown or used." : "Nitro reads the CPU through the PawnIO driver, which needs admin rights. The firmware's own value is stuck at 25 °C, so it isn't shown or used."),
            h("p.dim.small", { style: "margin-top:8px" }, N.isLinux ? "Check System, then Diagnostics." : "Run Nitro elevated, or check System, then Diagnostics."),
            h("div.rule"),
            h("div.l.dim.small", "Load meanwhile"),
            h("div.big", N.int(s.cpu_usage), h("small", " %"))
          );
          return;
        }
        const cores = s.cpu_core_temps || [];
        const lo = 35, hi = 100;
        cpuBody.replaceChildren(
          h("div.stat3", { style: "grid-template-columns:1fr 1fr" },
            h("div.s", h("div.l", "Package"), h("div.big", N.int(s.cpu_temp), h("small", " °C"))),
            h("div.s", h("div.l", "Package power"), h("div.big", s.cpu_power_w > 0 ? N.f1(s.cpu_power_w) : "—", s.cpu_power_w > 0 && h("small", " W")))),
          cores.length && h("div.l.dim.small", { style: "margin:14px 0 6px" }, "Per core"),
          cores.length && h("div.heat", { style: `--n:${cores.length}` }, cores.map((c) => h("i", { title: `Core ${cores.indexOf(c) + 1}: ${N.int(c)} °C`, style: `opacity:${(0.14 + 0.86 * Math.min(1, Math.max(0, (c - lo) / (hi - lo)))).toFixed(2)}` }))),
          cores.length && h("div.heat-l", { style: `--n:${cores.length}` }, cores.map((c, i) => h("span", N.int(c)))),
          h("p.dim.small", { style: "margin-top:10px" }, "Core colour runs from 35 °C (faint) to 100 °C (solid).")
        );
      }
      function paintStats() {
        const data = S.window(S.snaps);
        const row = (name, get) => {
          const v = data.map(get).filter((x) => x != null && !Number.isNaN(x));
          if (!v.length) return h("div.row", h("div.t", h("b", name)), h("span.dim", "No data"));
          const avg = v.reduce((a, b) => a + b, 0) / v.length;
          return h("div.row", h("div.t", h("b", name)), h("dl.mini", { style: "grid-template-columns:repeat(3,auto);gap:0 18px;text-align:right" },
            h("dt", "min"), h("dt", "avg"), h("dt", "max"), h("dd", N.int(Math.min(...v)) + " °C"), h("dd", N.int(avg) + " °C"), h("dd", N.int(Math.max(...v)) + " °C")));
        };
        statBody.replaceChildren(row("GPU", (s) => s.gpu_temp), row("System", (s) => (s.sys_temp_valid ? s.sys_temp : null)), row("CPU", (s) => (s.cpu_temp_valid ? s.cpu_temp : null)));
        stats.querySelector(".hd .sub").textContent = "last " + (S.range === 60000 ? "minute" : S.range === 300000 ? "5 minutes" : "30 minutes");
      }
      const off = S.on((w) => {
        if (w === "snap") paintCPU(S.snap);
        if (w === "snap" || w === "range") paintStats();
      });
      paintCPU(S.snap);
      paintStats();
      return { destroy: off };
    },
  };
})();
