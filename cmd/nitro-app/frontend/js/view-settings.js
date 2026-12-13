/* Settings: theme, start-up, quit, version. */
(function () {
  const N = window.N, h = N.h, S = N.store;

  N.views.settings = {
    mount(root) {
      const cfg = N.settings;
      const themeSeg = N.seg([{ value: "system", label: "System" }, { value: "light", label: "Light" }, { value: "dark", label: "Dark" }], cfg.theme, (v) => change({ theme: v }), { label: "Theme" });
      const mini = N.switch("Start minimised", cfg.start_minimized, (v) => change({ start_minimized: v }));
      async function change(p) {
        const prev = { ...cfg };
        Object.assign(cfg, p);
        themeSeg.set(cfg.theme);
        mini.set(cfg.start_minimized);
        N.applyTheme();
        try {
          await N.api.saveSettings({ ...cfg });
        } catch (e) {
          Object.assign(cfg, prev);
          themeSeg.set(cfg.theme);
          mini.set(cfg.start_minimized);
          N.applyTheme();
          N.err("Couldn't save the settings.", e);
        }
      }
      const row = (t, d, c) => h("div.row", h("div.t", h("b", t), h("span", d)), c);
      const quit = h("button.btn", {
        type: "button",
        onclick: async () => {
          if (await N.confirm({ title: "Quit Nitro?", body: N.isLinux ? "The fans go back to Auto." : "The fans go back to Auto. The NitroSense key opens Nitro again.", ok: "Quit" })) N.api.quit().catch((e) => N.err("Couldn't quit.", e));
        },
      }, "Quit");
      root.append(
        N.page("Settings"),
        h("div", { style: "display:grid;gap:12px;max-width:720px" },
          h("section.panel", row("Theme", N.isLinux ? "System follows your desktop theme." : "System follows Windows.", themeSeg.el), row("Start minimised", "Open to the tray instead of showing the window.", mini)),
          h("section.panel",
            row("Quit Nitro", "Closing the window keeps your fan mode running. Quitting hands the fans back to the firmware.", quit),
            row("Version", "", h("span.dim", S.info.version || "dev")))));
      return {};
    },
  };
})();
