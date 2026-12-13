/* System: the device, the NitroSense switches this model answers, and the health checks. */
(function () {
  const N = window.N, h = N.h;
  const AREA = { fans: "Fans", thermals: "Thermals", battery: "Battery", storage: "Storage", gpu: "GPU", memory: "Memory", drivers: "Drivers", "acer-services": "Acer services" };
  const ST = { ok: "OK", warn: "Warning", fail: "Failed", skip: "Skipped" };
  let lastRun = null, lastList = null; // survive leaving the screen

  N.views.system = {
    mount(root) {
      let dead = false, info = null;

      /* device */
      const rows = [["model", "Model", 1], ["serial", "Serial number", 1], ["snid", "SNID", 1], ["bios", "BIOS", 1], ["cpu", "Processor"], ["gpu", "Graphics"], ["ram_mb", "Memory"], ["os", N.isLinux ? "Linux" : "Windows"]];
      const cells = {};
      const val = (k) => (!info ? "" : k === "ram_mb" ? N.mb(info.ram_mb) : info[k] || "—");
      const kv = h("div.kv", rows.map(([k, label, copy]) => {
        const v = h("span.v", h("span.sk", { style: `width:${110 + ((k.length * 13) % 80)}px` }));
        cells[k] = v;
        const btn = copy && h("button.ibtn", { type: "button", "aria-label": "Copy " + label.toLowerCase(), onclick: async () => {
          if (await N.copy(String(info[k]))) N.toast(label + " copied", "ok", 1600);
          else N.err("Couldn't copy to the clipboard.");
        } }, N.icon("copy", 14));
        return h("div.r", h("span.k", label), v, btn || h("span"));
      }));
      const copyAll = h("button.btn.sm", { type: "button", disabled: true, onclick: async () => {
        if (await N.copy(rows.map(([k, l]) => `${l}: ${val(k)}`).join("\n"))) N.toast("Device details copied", "ok", 1600);
        else N.err("Couldn't copy to the clipboard.");
      } }, N.icon("copy", 13), "Copy all");
      const dev = h("section.panel." + (N.isLinux ? "c12" : "c5"), h("div.hd", h("h2", "Device"), h("div.grow"), copyAll), kv);

      /* switches (Windows AcerAgentService only) */
      const swBody = h("div", h("span.sk", { style: "width:100%;height:60px" }));
      const sw = !N.isLinux && h("section.panel.c7", h("div.hd", h("h2", "NitroSense settings"), h("span.sub", "Only the ones this laptop answers")), swBody);

      /* diagnostics */
      const out = h("div");
      const sum = h("div", { style: "display:flex;gap:8px;align-items:center;flex-wrap:wrap" });
      const run = h("button.btn.sm", { type: "button", onclick: go }, N.icon("play", 12), "Run checks");
      const diag = h("section.panel.c12", h("div.hd", h("h2", "Diagnostics"), sum, h("div.grow"), run), out);

      root.append(N.page("System"), N.isLinux ? h("div.grid", dev, diag) : h("div.grid", dev, sw, diag));

      N.api.deviceInfo().then(
        (d) => {
          if (dead) return;
          info = d;
          rows.forEach(([k]) => (cells[k].textContent = val(k)));
          copyAll.disabled = false;
        },
        (e) => {
          rows.forEach(([k]) => (cells[k].textContent = "—"));
          N.err("Couldn't read the device info.", e);
        }
      );

      if (!N.isLinux) N.api.toggles().then(
        (list) => {
          if (dead) return;
          if (!list || !list.length) return swBody.replaceChildren(h("p.empty", "This model answers none of them."));
          swBody.replaceChildren(...list.map((t) => {
            const s = N.switch(t.label, t.on, async (v) => {
              s.set(v);
              try {
                await N.api.setToggle(t.id, v);
              } catch (e) {
                s.set(!v);
                N.err(`Couldn't change ${t.label.toLowerCase()}.`, e);
              }
            });
            return h("div.row", h("div.t", h("b", t.label), h("span", t.detail)), s);
          }));
        },
        (e) => swBody.replaceChildren(h("p.empty", "Couldn't read them. " + (e.message || "")))
      );

      function render(list) {
        const groups = new Map();
        list.forEach((c) => groups.set(c.area, [...(groups.get(c.area) || []), c]));
        const n = {};
        list.forEach((c) => (n[c.status] = (n[c.status] || 0) + 1));
        sum.replaceChildren(...["ok", "warn", "fail", "skip"].filter((k) => n[k]).map((k) => h("span.chip", h("span.dot." + k, { style: "margin-right:6px" }), `${n[k]} ${ST[k].toLowerCase()}`)),
          h("span.dim.small", "Ran at " + N.clock(lastRun)));
        out.replaceChildren(h("div", { style: "display:grid;grid-template-columns:repeat(auto-fill,minmax(340px,1fr));gap:4px 32px" },
          [...groups].map(([area, cs]) => h("div", { style: "margin-top:8px" }, h("div.vgrp", { style: "border:0" }, AREA[area] || N.cap(area)),
            ...cs.map((c) => h("div.check", h("span.dot." + c.status), h("div", h("div", c.name), c.detail && h("div.d", c.detail)), h("span.s", ST[c.status] || c.status)))))));
      }
      async function go() {
        run.disabled = true;
        run.replaceChildren("Running…");
        out.replaceChildren(h("span.sk", { style: "width:100%;height:80px" }));
        try {
          const list = (await N.api.diagnose()) || [];
          lastRun = Date.now();
          lastList = list;
          if (!dead) render(list);
          const bad = list.filter((c) => c.status === "fail").length, warn = list.filter((c) => c.status === "warn").length;
          N.toast(bad ? `${bad} check${bad > 1 ? "s" : ""} failed.` : warn ? `Done, ${warn} warning${warn > 1 ? "s" : ""}.` : "All checks passed.", bad ? "err" : "ok");
        } catch (e) {
          if (!dead) out.replaceChildren(h("p.empty", "The checks didn't finish."));
          N.err("The checks didn't finish.", e);
        }
        if (!dead) {
          run.disabled = false;
          run.replaceChildren(N.icon("play", 12), "Run again");
        }
      }
      if (lastList) {
        render(lastList);
        run.replaceChildren(N.icon("play", 12), "Run again");
      } else out.append(h("p.empty", N.isLinux ? "Checks fans, thermals, battery, storage, memory, GPU and kernel drivers. Nothing runs until you press the button." : "Checks fans, thermals, battery, storage, drivers and the Acer services. Nothing runs until you press the button."));
      return { destroy: () => (dead = true) };
    },
  };
})();
