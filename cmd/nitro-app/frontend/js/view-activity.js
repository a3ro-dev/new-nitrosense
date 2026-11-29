/* Activity: what changed, newest first. Readings live on the other screens. */
(function () {
  const N = window.N, h = N.h, S = N.store;
  const KINDS = [["all", "All"], ["thermal", "Thermal"], ["fan", "Fans"], ["mode", "Modes"], ["gpu", "GPU"], ["power", "Power"]];

  N.views.activity = {
    mount(root) {
      let kind = "all";
      const list = h("div.events");
      const seg = N.seg(KINDS.map(([value, label]) => ({ value, label })), "all", (v) => ((kind = v), seg.set(v), paint()), { small: true, label: "Filter" });
      root.append(N.page("Activity", seg.el), h("section.panel", list));
      function paint() {
        const ev = S.events.filter((e) => kind === "all" || e.kind === kind || (kind === "gpu" && e.kind === "throttle")).slice().reverse();
        let day = "";
        const out = [];
        ev.forEach((e) => {
          const d = new Date(e.t).toLocaleDateString([], { weekday: "long", month: "short", day: "numeric" });
          if (d !== day) out.push(h("div.vgrp", { style: "border:0;padding:" + (day ? "16px" : "0") + " 0 4px" }, (day = d)));
          out.push(N.eventRow(e));
        });
        list.replaceChildren(...(out.length ? out : [h("p.empty", "Nothing yet. Fan mode changes, temperature warnings, dGPU wake-ups and charger changes show up here.")]));
      }
      const off = S.on((w) => w === "event" && paint());
      paint();
      return { destroy: off };
    },
  };
})();
