/* Ports: controllers, connectors, what is plugged in, links, and every device Windows reports a problem with.
   Rescans every few seconds so plugging something into a port shows whether that port works. */
(function () {
  const N = window.N, h = N.h;
  const EVERY = 6000;
  const GROUPS = [
    ["usb", "USB controllers"], ["usb-device", "Plugged in over USB"], ["type-c", "USB-C"], ["display", "Display outputs"],
    ["network", "Network"], ["bluetooth", "Bluetooth"], ["storage", "Drives"], ["problem", "Devices with a problem"],
  ];
  const ST = { ok: "Working", warn: "Degraded", fail: "Error", idle: "Not connected" };

  N.views.ports = {
    mount(root) {
      let dead = false, timer = 0, prev = null;
      const sum = h("div", { style: "display:flex;gap:8px;align-items:center;flex-wrap:wrap" });
      const out = h("div", h("span.sk", { style: "width:100%;height:220px" }));
      const log = h("div.events");
      const scan = h("button.btn.sm", { type: "button", onclick: () => run(true) }, N.icon("reset", 12), "Rescan");
      const main = h("section.panel.c8", { "aria-label": "Ports" }, h("div.hd", h("h2", N.isLinux ? "What the kernel sees" : "What Windows sees"), sum, h("div.grow"), scan), out);
      const side = h("section.panel.c4", { "aria-label": "Port test" }, h("div.hd", h("h2", "Port test")),
        h("p.lead", "Plug a mouse, a drive or a phone into each port in turn. It shows up here within a few seconds; a port that never shows anything is dead or disabled."),
        h("div.rule"), h("div.hd", h("h2", "Changes"), h("span.sub", "while this page is open")), log);
      root.append(N.page("Ports"), h("div.grid", main, side));

      const key = (p) => p.group + "|" + (p.id || p.name + "|" + p.detail);
      function changes(list) {
        if (!prev) return;
        const was = new Set(prev.map(key)), now = new Set(list.map(key));
        const add = list.filter((p) => !was.has(key(p)) && p.group !== "problem"), gone = prev.filter((p) => !now.has(key(p)) && p.group !== "problem");
        const ev = (title, detail, level) => (log.querySelector(".empty") && log.replaceChildren(), log.prepend(h("div.ev", h("time", N.clock(Date.now())), h("span.dot." + level), h("div", h("div.tt", title), detail && h("div.dd", detail)))));
        add.forEach((p) => (ev("Connected: " + p.name, p.detail, "ok"), N.toast("Connected: " + p.name, "ok")));
        gone.forEach((p) => ev("Removed: " + p.name, p.detail, "idle"));
        list.filter((p) => p.group === "network").forEach((p) => {
          const o = prev.find((x) => x.group === "network" && x.name === p.name);
          if (o && o.status !== p.status) ev(`${p.name}: ${ST[p.status].toLowerCase()}`, p.detail, p.status === "ok" ? "ok" : "idle");
        });
      }
      function render(list) {
        const n = {};
        list.forEach((p) => (n[p.status] = (n[p.status] || 0) + 1));
        const probs = list.filter((p) => p.group === "problem").length;
        sum.replaceChildren(h("span.chip", `${list.filter((p) => p.group === "usb-device").length} USB devices`), probs ? h("span.chip", h("span.dot.fail", { style: "margin-right:6px" }), `${probs} with a problem`) : h("span.chip", h("span.dot.ok", { style: "margin-right:6px" }), "no device errors"));
        out.replaceChildren(h("div", { style: "display:grid;grid-template-columns:repeat(auto-fill,minmax(320px,1fr));gap:4px 32px" },
          GROUPS.filter(([g]) => list.some((p) => p.group === g)).map(([g, label]) => h("div", { style: "margin-top:8px" }, h("div.vgrp", { style: "border:0" }, label),
            ...list.filter((p) => p.group === g).map((p) => h("div.check", h("span.dot." + p.status), h("div", h("div", p.name), p.detail && h("div.d", g === "problem" ? p.detail.split("|")[0] + " · " + p.detail.split("|")[1] : p.detail)), h("span.s", ST[p.status] || p.status)))))));
      }
      async function run(manual) {
        if (dead || (document.hidden && !manual)) return;
        scan.disabled = true;
        try {
          const list = (await N.api.ports()) || [];
          if (dead) return;
          changes(list);
          prev = list;
          render(list);
        } catch (e) {
          if (!prev) out.replaceChildren(h("p.empty", "Couldn't read the ports. " + (e.message || "")));
        }
        if (!dead) scan.disabled = false;
      }
      if (!log.children.length) log.append(h("p.empty", "Nothing yet."));
      run(true);
      timer = setInterval(run, EVERY);
      return { destroy: () => ((dead = true), clearInterval(timer)) };
    },
  };
})();
