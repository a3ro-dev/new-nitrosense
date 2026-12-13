/* Power: battery state and health, charge and rate history, and who is drawing what. */
(function () {
  const N = window.N, h = N.h, S = N.store;

  N.views.power = {
    mount(root) {
      const big = h("div", { style: "font-size:34px;font-weight:600;letter-spacing:-0.03em;line-height:1.1" }, h("span.sk", { style: "width:90px" }));
      const state = h("p.lead", { style: "margin-top:4px" });
      const gbar = h("i");
      const cell = (l) => {
        const v = h("div.big", "—");
        return { v, el: h("div.s", h("div.l", l), v) };
      };
      const cRate = cell("Rate"), cVolt = cell("Voltage"), cLeft = cell("Time left"), cRem = cell("Stored");
      const healthV = h("div.big", "—"), healthBar = h("i"), healthTxt = h("p.dim.small", { style: "margin-top:6px" }), cyc = h("div.big", "—");
      const bat = h("section.panel", { "aria-label": "Battery" },
        h("div.hd", h("h2", "Battery")), big, state, h("div.bar", { style: "margin-top:12px" }, gbar),
        h("div.stat3", { style: "grid-template-columns:repeat(2,1fr);row-gap:14px;margin-top:16px" }, cRate.el, cLeft.el, cVolt.el, cRem.el),
        h("div.rule"), h("div.hd", h("h2", "Health")),
        h("div.stat3", { style: "grid-template-columns:repeat(2,1fr)" }, h("div.s", h("div.l", "Capacity vs new"), healthV), h("div.s", h("div.l", "Charge cycles"), cyc)),
        h("div.bar", { style: "margin-top:10px" }, healthBar), healthTxt);

      const dBody = h("div");
      const draw = h("section.panel", { "aria-label": "Draw" }, h("div.hd", h("h2", "Drawing power")), dBody);

      const charts = h("section.panel.c8", { "aria-label": "History" }, h("div.hd", h("h2", "Charge")));
      N.Chart(charts, {
        height: 190, unit: "%", domain: [0, 100], ticks: [0, 25, 50, 75, 100], data: () => S.batHist, fill: true,
        series: [{ label: "Battery", get: (s) => s.percent }],
      });
      charts.append(h("div.hd", { style: "margin:14px 0 6px" }, h("h2", "Rate"), h("span.sub", "above zero is charging")));
      N.Chart(charts, {
        height: 170, unit: "W", domain: [-100, 100], ticks: [-100, -50, 0, 50, 100], data: () => S.batHist, refs: [{ v: 0 }], legend: false,
        series: [{ label: "Charge or drain", get: (s) => s.rate_w, fmt: (v) => (v > 0 ? "+" : "") + N.f1(v) }],
      });

      root.classList.add("fixed");
      root.append(N.page("Power", N.rangeSeg()), h("div.grid.fill.r-pw", h("div.c4.stack", bat, draw), charts));

      function paint() {
        const b = S.bat, s = S.snap;
        if (!b) return;
        if (!b.present) {
          big.textContent = "—";
          state.textContent = "No battery found.";
        } else {
          big.replaceChildren(N.int(b.percent), h("small", { style: "font-size:18px;color:var(--fg3);font-weight:400" }, " %"));
          gbar.style.transform = `scaleX(${b.percent / 100})`;
          state.textContent = b.charging
            ? "Charging" + (b.minutes_left >= 0 ? `, full in ${N.dur(b.minutes_left)}.` : ".")
            : b.ac_online ? (b.percent >= 99 ? "Plugged in and full." : "Plugged in, not charging.")
            : "On battery" + (b.minutes_left >= 0 ? `, about ${N.dur(b.minutes_left)} left.` : ".");
          cRate.v.replaceChildren(b.rate_w ? [(b.rate_w > 0 ? "+" : "−") + N.f1(Math.abs(b.rate_w)), h("small", " W")] : "—");
          cVolt.v.replaceChildren(b.voltage_v ? [N.f1(b.voltage_v), h("small", " V")] : "—");
          cLeft.v.replaceChildren(b.minutes_left >= 0 ? N.dur(b.minutes_left) : "—");
          cRem.v.replaceChildren(b.remaining_wh ? [N.f1(b.remaining_wh), h("small", " Wh")] : "—");
          healthV.replaceChildren(b.health_pct ? [N.int(b.health_pct), h("small", " %")] : "—");
          healthBar.style.transform = `scaleX(${Math.min(1, (b.health_pct || 0) / 100)})`;
          healthTxt.textContent = b.design_wh ? `Holds ${N.f1(b.full_wh)} Wh now, ${N.f1(b.design_wh)} Wh when new.` : "";
          cyc.textContent = b.cycles ? N.int(b.cycles) : "—";
        }
        const g = S.gpu[S.gpu.length - 1];
        const cpuW = s && s.cpu_temp_valid && s.cpu_power_w > 0;
        const row = (n, v, dim) => h("div.row", h("div.t", h("b", n)), h("span" + (dim ? ".dim" : ""), v));
        dBody.replaceChildren(
          row("dGPU", g ? (g.awake ? N.f1(g.power_w) + " W" : "Asleep") : "—", !g || !g.awake),
          row("CPU package", cpuW ? N.f1(s.cpu_power_w) + " W" : (N.isLinux ? "Root only (RAPL)" : "Unavailable"), !cpuW),
          row("CPU load", s ? N.int(s.cpu_usage) + "%" : "—"),
          row("Source", b.ac_online ? "Plugged in" : "Battery"));
      }
      const off = S.on((w) => (w === "bat" || w === "gpu" || w === "snap") && paint());
      paint();
      return { destroy: off };
    },
  };
})();
