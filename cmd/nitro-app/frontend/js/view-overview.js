/* Overview: the core visual, four live charts, three usage sparklines. */
(function () {
  const N = window.N, h = N.h;

  const MODE_NAME = { auto: "Auto", max: "Max", custom: "Custom", curve: "Curve", smart: "Smart" };
  const MODE_NOTE = {
    auto: "The EC is in charge.",
    max: "Both fans at full speed.",
    custom: "Fixed speed you set.",
    curve: "Speed follows temperature.",
    smart: "Adapts to load and heat.",
  };

  N.views.overview = {
    title: "Overview",
    sub: "Live readings from the last 5 minutes.",
    mount(root) {
      const S = N.store;
      const charts = [];
      const updaters = [];

      /* --- core card --- */
      const stage = h("div.core-stage");
      const core = N.CoreVisual(stage);
      const rpm = h("span.val.num.big", "—");
      const modeName = h("span.core-mode", "—");
      const modeNote = h("span.sub", "");
      const gpuRpm = h("span.num", "—");
      const pct = h("span.num", "—");
      const coreCard = h(
        "section.card.core",
        { "aria-label": "Cooling" },
        h("div.card-head", h("h2", "Cooling"), h("span.pill", h("span.dot.live"), modeName)),
        stage,
        h("div.core-read", h("div", h("div", rpm, h("span.unit", "rpm")), h("div.sub", "CPU fan")), h("div.right", h("div.num.sm", gpuRpm, h("span.unit", "rpm")), h("div.sub", "GPU fan"))),
        h("div.sub.core-note", modeNote)
      );
      updaters.push((s) => {
        core.update(s);
        N.num(rpm, s.cpu_fan_rpm, N.int);
        N.num(gpuRpm, s.gpu_fan_rpm, N.int);
        modeName.textContent = MODE_NAME[s.fan_mode] || N.cap(s.fan_mode);
        const idle = s.fan_mode === "auto" && s.cpu_fan_rpm === 0 && s.gpu_fan_rpm === 0;
        modeNote.textContent = idle ? "Fans are off at idle. That's normal in Auto." : (MODE_NOTE[s.fan_mode] || "") + (s.fan_pct ? ` Commanded ${s.fan_pct}%.` : "");
      });

      /* --- metric cards --- */
      function metric(label, keys, opt) {
        const val = h("span.val.num", "—");
        const unit = h("span.unit", opt.unit || "");
        const foot = ["min", "avg", "max"].map((n) => h("span", h("span.sub", n + " "), h("span.num.fv", "—")));
        const host = h("div.plot");
        const legend = opt.legend ? h("div.legend", opt.legend.map((l) => h("span", h("i" + (l.tone === "b" ? ".b" : "")), l.label))) : null;
        const card = h(
          "section.card.metric",
          { "aria-label": label },
          h("div.card-head", h("h2", label), legend),
          h("div.m-val", val, unit),
          host,
          h("div.m-foot", foot)
        );
        charts.push(
          N.Chart(host, {
            series: keys.map((k, i) => ({ get: () => S.h[k], tone: i ? "b" : "a", label: opt.legend ? opt.legend[i].label : "" })),
            minSpan: opt.minSpan,
            fmt: opt.fmt,
            fixed: opt.fixed,
            floor0: opt.floor0,
          })
        );
        updaters.push((s) => {
          N.num(val, opt.read(s), opt.show);
          const st = S.stats(keys[0]);
          if (st) [st.min, st.avg, st.max].forEach((v, i) => (foot[i].lastChild.textContent = opt.show(v)));
        });
        return card;
      }
      const deg = (v) => N.f1(v);
      const charts4 = h(
        "div.grid.two",
        metric("CPU temperature", ["cpu"], { unit: "°C", minSpan: 12, fmt: (v) => N.f1(v) + " °C", show: deg, read: (s) => s.cpu_temp }),
        metric("GPU temperature", ["gpu"], { unit: "°C", minSpan: 12, fmt: (v) => N.f1(v) + " °C", show: deg, read: (s) => s.gpu_temp }),
        metric("System temperature", ["sys"], { unit: "°C", minSpan: 8, fmt: (v) => N.f1(v) + " °C", show: deg, read: (s) => s.sys_temp }),
        metric("Fan speed", ["cpuFan", "gpuFan"], {
          unit: "rpm", minSpan: 800, floor0: true, fmt: (v) => N.int(v) + " rpm", show: N.int, read: (s) => s.cpu_fan_rpm,
          legend: [{ label: "CPU" }, { label: "GPU", tone: "b" }],
        })
      );

      /* --- usage --- */
      function usage(label, key, read) {
        const val = h("span.val.num", "—");
        const host = h("div.plot.slim");
        charts.push(N.Chart(host, { series: [{ get: () => S.h[key], tone: "a" }], fixed: [0, 100], fmt: (v) => N.int(v) + "%", pad: 6 }));
        updaters.push((s) => N.num(val, read(s), N.int));
        return h("section.card.usage", { "aria-label": label }, h("div.card-head", h("h2", label)), h("div.m-val", val, h("span.unit", "%")), host);
      }
      const usageRow = h(
        "div.grid.three",
        usage("CPU usage", "cpuUse", (s) => s.cpu_usage),
        usage("GPU usage", "gpuUse", (s) => s.gpu_usage),
        usage("Memory", "ram", (s) => s.ram_usage)
      );

      const page = h("div.ov", h("div.ov-top", coreCard, charts4), usageRow);
      root.append(page);

      const apply = (s) => {
        if (!s) return;
        page.classList.remove("is-loading");
        updaters.forEach((u) => u(s));
      };
      if (!S.snap) page.classList.add("is-loading");
      else apply(S.snap);
      const off = S.on(apply);

      return {
        destroy() {
          off();
          core.destroy();
          charts.forEach((c) => c.destroy());
        },
      };
    },
  };
})();
