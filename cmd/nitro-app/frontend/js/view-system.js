/* System (device info + copy), Diagnostics, Settings. */
(function () {
  const N = window.N, h = N.h;

  /* ---------------- System ---------------- */
  N.views.system = {
    title: "System",
    sub: "This machine, as the firmware reports it.",
    narrow: 760,
    mount(root) {
      let info = null;
      let dead = false;
      const rows = [
        ["model", "Model", true],
        ["serial", "Serial number", true],
        ["snid", "SNID", true],
        ["bios", "BIOS", true],
        ["cpu", "Processor"],
        ["gpu", "Graphics"],
        ["ram_mb", "Memory"],
        ["os", "Windows"],
      ];
      const cells = {};
      const list = h("div.kv", rows.map(([k, label, copy]) => {
        const v = h("span.mono.v", h("span.sk", { style: "width:" + (120 + (k.length * 13) % 90) + "px" }));
        const btn = copy ? h("button.ibtn", { type: "button", "aria-label": "Copy " + label.toLowerCase(), onclick: () => doCopy(k, label, btn) }, N.icon("copy", 15)) : h("span.ibtn.ph");
        cells[k] = v;
        return h("div.kv-row", h("span.k", label), v, btn);
      }));
      const status = h("span.sr", { "aria-live": "polite" });
      const all = h("button.btn", { type: "button", disabled: true, onclick: copyAll }, N.icon("copy", 15), "Copy all");

      function val(k) {
        if (!info) return "";
        return k === "ram_mb" ? N.mb(info.ram_mb) : info[k] || "—";
      }
      async function doCopy(k, label, btn) {
        const ok = await N.copy(String(info[k]));
        if (!ok) return N.err("Couldn't copy to the clipboard.");
        btn.classList.add("done");
        btn.replaceChildren(N.icon("check", 15));
        status.textContent = label + " copied";
        N.toast(label + " copied", "ok", 1800);
        setTimeout(() => { btn.classList.remove("done"); btn.replaceChildren(N.icon("copy", 15)); }, 1600);
      }
      async function copyAll() {
        const txt = rows.map(([k, l]) => `${l}: ${val(k)}`).join("\n");
        if (await N.copy(txt)) N.toast("Device details copied", "ok", 1800);
        else N.err("Couldn't copy to the clipboard.");
      }

      root.append(h("div.sys", h("section.card", h("div.card-head", h("h2", "Device"), all), list), status));
      N.api.deviceInfo().then(
        (d) => {
          if (dead) return;
          info = d;
          rows.forEach(([k]) => (cells[k].textContent = val(k)));
          all.disabled = false;
        },
        (e) => {
          if (dead) return;
          rows.forEach(([k]) => (cells[k].textContent = "—"));
          N.err("Couldn't read the device info.", e);
        }
      );
      return { destroy() { dead = true; } };
    },
  };

  /* ---------------- Diagnostics ---------------- */
  const AREA = { fans: "Fans", thermals: "Thermals", battery: "Battery", storage: "Storage", gpu: "GPU", memory: "Memory", drivers: "Drivers", "acer-services": "Acer services" };
  const STATUS = { ok: "OK", warn: "Warning", fail: "Failed", skip: "Skipped" };
  let lastRun = null, lastList = null; // survive leaving the screen

  N.views.diagnostics = {
    title: "Diagnostics",
    sub: "Check fans, thermals, battery, drivers and services.",
    mount(root) {
      let dead = false;
      let running = false;
      const out = h("div.diag-out");
      const sum = h("div.diag-sum");
      const run = h("button.btn.primary", { type: "button", onclick: go }, N.icon("play", 14), "Run checks");

      function render(list) {
        const groups = new Map();
        list.forEach((c) => groups.set(c.area, [...(groups.get(c.area) || []), c]));
        const n = { ok: 0, warn: 0, fail: 0, skip: 0 };
        list.forEach((c) => (n[c.status] = (n[c.status] || 0) + 1));
        sum.replaceChildren(
          ...["ok", "warn", "fail", "skip"].filter((k) => n[k]).map((k) => h("span.pill", h("span.dot." + k), `${n[k]} ${STATUS[k].toLowerCase()}`)),
          h("span.sub", "Ran at " + new Date(lastRun).toLocaleTimeString([], { hour: "2-digit", minute: "2-digit", second: "2-digit" }))
        );
        let i = 0;
        out.replaceChildren(
          ...[...groups].map(([area, cs]) =>
            h("section.card.group", h("div.card-head", h("h2", AREA[area] || N.cap(area))),
              ...cs.map((c) =>
                h("div.check", { style: `--i:${i++}` }, h("span.dot." + c.status), h("div.c-main", h("div.c-name", c.name), h("div.sub", c.detail || "")), h("span.c-st." + c.status, STATUS[c.status] || c.status))
              ))
          )
        );
      }
      function skeleton() {
        sum.replaceChildren();
        out.replaceChildren(
          h("section.card.group", h("div.card-head", h("span.sk", { style: "width:70px;height:12px" })),
            ...[0, 1, 2].map(() => h("div.check", h("span.dot"), h("div.c-main", h("span.sk", { style: "width:180px;height:14px" }), h("span.sk", { style: "width:260px;height:11px;margin-top:6px" })))))
        );
      }
      async function go() {
        if (running) return;
        running = true;
        run.disabled = true;
        run.replaceChildren(h("span.spin"), "Running…");
        skeleton();
        try {
          const [list] = await Promise.all([N.api.diagnose(), new Promise((r) => setTimeout(r, N.reduced ? 0 : 450))]);
          lastRun = Date.now();
          lastList = list || [];
          if (!dead) render(lastList);
          const bad = (list || []).filter((c) => c.status === "fail").length;
          const warn = (list || []).filter((c) => c.status === "warn").length;
          N.toast(bad ? `${bad} check${bad > 1 ? "s" : ""} failed.` : warn ? `Done. ${warn} warning${warn > 1 ? "s" : ""}.` : "All checks passed.", bad ? "err" : "ok");
        } catch (e) {
          if (!dead) out.replaceChildren(empty());
          N.err("The checks didn't finish.", e);
        }
        running = false;
        if (!dead) {
          run.disabled = false;
          run.replaceChildren(N.icon("play", 14), "Run again");
        }
      }
      const empty = () => h("section.card.empty-card", h("p.empty", "No results yet. Run the checks to scan fans, thermals, battery, storage, drivers and services."));

      root.append(h("div.diag", h("div.diag-bar", sum, run), out));
      if (lastRun && lastList) {
        render(lastList);
        run.replaceChildren(N.icon("play", 14), "Run again");
      } else out.append(empty());
      return { destroy() { dead = true; } };
    },
  };

  /* ---------------- Settings ---------------- */
  N.views.settings = {
    title: "Settings",
    sub: "Appearance and startup.",
    narrow: 720,
    mount(root) {
      const cfg = N.settings;
      const themeSeg = N.seg([{ value: "system", label: "System" }, { value: "light", label: "Light" }, { value: "dark", label: "Dark" }], cfg.theme, (v) => change({ theme: v }), { label: "Theme" });
      const swatches = ["neutral", "cool", "warm"].map((a) =>
        h("button.swatch", { type: "button", role: "radio", "data-a": a, "aria-label": N.cap(a), title: N.cap(a), onclick: () => change({ accent: a }) }, h("i"))
      );
      const sw = h("div.swatches", { role: "radiogroup", "aria-label": "Accent" }, swatches);
      const mini = h("button.switch", { type: "button", role: "switch", "aria-label": "Start minimised", onclick: () => change({ start_minimized: !cfg.start_minimized }) });

      function paint() {
        themeSeg.set(cfg.theme);
        swatches.forEach((b) => b.setAttribute("aria-checked", b.dataset.a === cfg.accent));
        mini.setAttribute("aria-checked", !!cfg.start_minimized);
      }
      async function change(p) {
        const prev = { ...cfg };
        Object.assign(cfg, p);
        paint();
        N.applyTheme();
        try {
          await N.api.saveSettings({ ...cfg });
        } catch (e) {
          Object.assign(cfg, prev);
          paint();
          N.applyTheme();
          N.err("Couldn't save the settings.", e);
        }
      }
      const aboutTxt = h("div.sub", N.about || "");
      const offInfo = N.bus.on("info", () => (aboutTxt.textContent = N.about || ""));
      const row = (title, desc, ctl) => h("div.set-row", h("div", h("div.set-t", title), h("div.sub", desc)), ctl);
      root.append(
        h("div.settings",
          h("section.card", h("div.card-head", h("h2", "Appearance")),
            row("Theme", "System follows Windows.", themeSeg.el),
            h("div.hr"),
            row("Accent", "A tint of grey for highlights and sliders.", sw)),
          h("section.card", h("div.card-head", h("h2", "Startup")),
            row("Start minimised", "Open to the taskbar instead of the window.", mini),
            h("div.hr"),
            row("Quit Nitro", "Closing the window keeps your fan mode running. This stops it and hands the fans back to Auto.",
              h("button.btn", { type: "button", onclick: async () => {
                if (await N.confirm({ title: "Quit Nitro?", body: "The fans go back to Auto. The NitroSense key opens it again.", ok: "Quit" }))
                  N.api.quit().catch((e) => N.err("Couldn't quit.", e));
              } }, "Quit"))),
          h("section.card", h("div.card-head", h("h2", "About")),
            h("div.about", h("span.logo", N.logo()), h("div", h("div.set-t", "Nitro"), aboutTxt)))
        )
      );
      paint();
      return { destroy: offInfo };
    },
  };
})();
