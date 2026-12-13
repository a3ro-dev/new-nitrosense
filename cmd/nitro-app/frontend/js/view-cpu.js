/* CPU: the die with every core lit by its live load and clock, the numbers behind it, and the spec sheet. */
(function () {
  const N = window.N, h = N.h, S = N.store;
  const EVERY = 1000;

  N.views.cpu = {
    mount(root) {
      let dead = false, topo = null, spec = null, arch = null, timer = 0;
      const hist = []; // {t, util, p, e}

      const archBox = h("div", h("span.sk", { style: "width:100%;height:300px" }));
      const cap = h("p.cap");
      const archP = h("section.panel.c12", { "aria-label": "Architecture" }, h("div.hd", h("h2", "Architecture"), h("span.sub", "live: each block fills with its load")), archBox, cap);

      const cell = (l) => {
        const v = h("div.big", "—");
        return { v, el: h("div.s", h("div.l", l), v) };
      };
      const cU = cell("Load"), cP = cell("P-core clock"), cE = cell("E-core clock"), cW = cell("Package power"), cT = cell("Temperature"), cTh = cell("Busiest thread");
      const heat = h("div.heat"), heatL = h("div.heat-l");
      const tempNote = h("p.dim.small", { style: "margin-top:10px" });
      const liveP = h("section.panel.c4", { "aria-label": "Live" }, h("div.hd", h("h2", "Right now")),
        h("div.stat3", { style: "grid-template-columns:repeat(2,1fr);row-gap:14px" }, cU.el, cTh.el, cP.el, cE.el, cW.el, cT.el),
        h("div.rule"), h("div.hd", h("h2", "Threads")), heat, heatL, tempNote);

      const chartP = h("section.panel.c4", { "aria-label": "Clock history" }, h("div.hd", h("h2", "Clocks"), h("span.sub", "average of each core type")));
      N.Chart(chartP, {
        height: 170, unit: "MHz", domain: [0, 5000], ticks: [0, 1000, 2000, 3000, 4000, 5000], data: () => hist,
        series: [{ label: "P-cores", get: (x) => x.p }, { label: "E-cores", get: (x) => x.e }], fmt: (v) => N.int(v),
      });
      const loadP = h("section.panel.c4", { "aria-label": "Load history" }, h("div.hd", h("h2", "Load")));
      N.Chart(loadP, {
        height: 170, unit: "%", domain: [0, 100], ticks: [0, 25, 50, 75, 100], data: () => hist, fill: true,
        series: [{ label: "All threads", get: (x) => x.util }, { label: "Busiest", get: (x) => x.max }], fmt: (v) => N.int(v),
      });

      const specBody = h("div", h("span.sk", { style: "width:100%;height:120px" }));
      const cacheBody = h("div");
      const specP = h("section.panel.c7", { "aria-label": "Specifications" }, h("div.hd", h("h2", "Specifications")), specBody);
      const cacheP = h("section.panel.c5", { "aria-label": "Caches" }, h("div.hd", h("h2", "Caches"), h("span.sub", "read from the CPU")), cacheBody);

      const title = h("span.dim", { style: "font-size:13px" });
      root.append(N.page(h("span", "CPU ", title), N.rangeSeg()), h("div.grid", archP, liveP, chartP, loadP, specP, cacheP));

      const avg = (a) => (a.length ? a.reduce((x, y) => x + y, 0) / a.length : 0);
      async function sample() {
        if (dead || document.hidden) return;
        try {
          const [live, gpus] = await Promise.all([N.api.cpuLive(), N.api.gpuLive().catch(() => null)]);
          if (dead || !topo) return;
          const ig = (gpus || []).find((g) => /Intel/i.test(g.name));
          arch && arch.update(live, ig);
          const P = topo.cores.filter((c) => c.kind === "P").flatMap((c) => c.logical), E = topo.cores.filter((c) => c.kind === "E").flatMap((c) => c.logical);
          const pm = avg(P.map((l) => live.mhz[l])), em = avg(E.map((l) => live.mhz[l])), u = avg(live.util), mx = Math.max(...live.util);
          hist.push({ t: Date.now(), util: u, max: mx, p: P.length ? pm : null, e: E.length ? em : null });
          while (hist.length && hist[0].t < Date.now() - 31 * 60e3) hist.shift();
          cU.v.replaceChildren(N.int(u), h("small", " %"));
          const bi = live.util.indexOf(mx);
          cTh.v.replaceChildren(N.int(mx), h("small", ` % · #${bi}`));
          cP.v.replaceChildren(P.length ? [N.f1(pm / 1000), h("small", " GHz")] : "—");
          cE.v.replaceChildren(E.length ? [N.f1(em / 1000), h("small", " GHz")] : "—");
          heat.style.setProperty("--n", live.util.length);
          heatL.style.setProperty("--n", live.util.length);
          heat.replaceChildren(...live.util.map((v, i) => h("i", { title: `Thread ${i}: ${N.int(v)}% at ${N.int(live.mhz[i])} MHz`, style: `opacity:${0.08 + (v / 100) * 0.92}` })));
          heatL.replaceChildren(...live.util.map((_, i) => h("span", (topo.cores.find((c) => c.logical.includes(i)) || {}).kind)));
        } catch (e) {
          if (!dead) cap.textContent = "Live load unavailable: " + (e.message || e);
        }
      }
      function paintSnap() {
        const s = S.snap;
        if (!s) return;
        cW.v.replaceChildren(s.cpu_temp_valid && s.cpu_power_w > 0 ? [N.f1(s.cpu_power_w), h("small", " W")] : "—");
        cT.v.replaceChildren(s.cpu_temp_valid ? [N.int(s.cpu_temp), h("small", " °C")] : "—");
        tempNote.textContent = s.cpu_temp_valid
          ? (s.cpu_core_temps || []).length ? "Per-core temperatures: " + s.cpu_core_temps.map((t) => N.int(t) + "°").join(" ") : ""
          : N.isLinux
          ? "Temperature comes from Linux coretemp hwmon; package power uses Intel RAPL (root-readable only)."
          : "Temperature and power come from the CPU's own sensors, which need the app running as administrator with PawnIO installed. The laptop's firmware reports a frozen 25 °C.";
      }

      N.api.cpuTopology().then((t) => {
        if (dead) return;
        topo = t;
        spec = N.specFor("cpu", t.name);
        title.textContent = t.name.replace(/\(R\)|\(TM\)/g, "").replace(/\s+/g, " ").trim();
        arch = N.archCPU(t, spec);
        archBox.replaceChildren(arch.el);
        const P = t.cores.filter((c) => c.kind === "P").length, E = t.cores.filter((c) => c.kind === "E").length;
        cap.textContent = spec ? spec.die + " Not to scale; which cores are fused off differs per chip." : "Schematic, not to scale.";
        const rows = [
          ["Cores", E ? `${P} performance + ${E} efficient (${t.threads} threads)` : `${P} cores, ${t.threads} threads`],
        ];
        if (spec) {
          rows.push(
            ["P-cores", `${spec.p.name}, ${spec.p.base / 1000}–${spec.p.turbo / 1000} GHz, Hyper-Threading`],
            ["E-cores", `${spec.e.name}, ${spec.e.base / 1000}–${spec.e.turbo / 1000} GHz`],
            ["Cache", spec.l3], ["Power", spec.power], ["Memory", spec.mem], ["Graphics", spec.igpu], ["I/O", spec.io], ["Instructions", spec.isa], ["Max temperature", spec.tj]);
        }
        specBody.replaceChildren(N.specList(rows), h("p.cap", spec ? "Clocks, power and I/O from Intel's spec sheet for this model." : "No spec sheet for this model; the numbers above are read from the CPU."));
        const seen = new Map();
        t.caches.forEach((c) => {
          const kinds = [...new Set(c.shared.map((l) => (t.cores.find((x) => x.logical.includes(l)) || {}).kind))].join("+");
          const k = `L${c.level} ${c.type} · ${kinds}`;
          const r = seen.get(k) || { ...c, kinds, count: 0 };
          r.count++;
          seen.set(k, r);
        });
        cacheBody.replaceChildren(h("div.kv", [...seen.values()].sort((a, b) => a.level - b.level || a.kinds.localeCompare(b.kinds)).map((c) =>
          h("div.r", h("span.k", `L${c.level} ${c.type === "unified" ? "" : c.type}`.trim()),
            h("span", `${c.size_kb >= 1024 ? +(c.size_kb / 1024).toFixed(2) + " MB" : c.size_kb + " KB"} × ${c.count} · ${c.kinds === "P+E" ? "shared by all" : c.kinds === "E" && c.shared.length > 1 ? "per E-cluster" : c.kinds + "-core"}`),
            h("span.dim.small", `${c.ways}-way`)))));
        sample();
        timer = setInterval(sample, EVERY);
      }, (e) => archBox.replaceChildren(h("p.empty", "Couldn't read the CPU layout. " + (e.message || ""))));

      const off = S.on((w) => w === "snap" && paintSnap());
      paintSnap();
      return { destroy: () => { dead = true; clearInterval(timer); off(); } };
    },
  };
})();
