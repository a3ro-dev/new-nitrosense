/* Shell: top bar, dock, router, theme, boot. */
(function () {
  const N = window.N, h = N.h;

  const NAV = [
    ["overview", "Overview", "overview"],
    ["fans", "Fans", "fans"],
    ["performance", "Performance", "perf"],
    ["gpu", "GPU", "gpu"],
    "sep",
    ["system", "System", "system"],
    ["diagnostics", "Diagnostics", "diag"],
    "sep",
    ["settings", "Settings", "settings"],
  ];
  const ORDER = NAV.filter((n) => n !== "sep").map((n) => n[0]);

  N.settings = { theme: "system", accent: "neutral", start_minimized: false };

  /* ---- theme ---- */
  const dark = window.matchMedia("(prefers-color-scheme: dark)");
  N.applyTheme = function () {
    const t = N.settings.theme === "system" ? (dark.matches ? "dark" : "light") : N.settings.theme;
    const r = document.documentElement;
    r.dataset.theme = t;
    r.dataset.accent = N.settings.accent || "neutral";
    N.readColors();
    if (N.api && N.api.setTheme) N.api.setTheme(N.settings.theme).catch(() => {});
  };
  dark.addEventListener("change", () => N.settings.theme === "system" && N.applyTheme());

  /* ---- dock ---- */
  const dock = h("nav.dock", { "aria-label": "Sections" });
  const tip = h("div.dock-tip", { "aria-hidden": "true" });
  const items = {};
  NAV.forEach((n) => {
    if (n === "sep") return dock.append(h("span.sep"));
    const b = h("button.item", { type: "button", "aria-label": n[1], "data-name": n[0], onclick: () => go(n[0]) }, N.icon(n[2], 21));
    items[n[0]] = b;
    dock.append(b);
  });
  dock.append(tip);
  const showTip = (b) => {
    tip.textContent = b.getAttribute("aria-label");
    const dr = dock.getBoundingClientRect(), br = b.getBoundingClientRect();
    tip.style.left = br.left - dr.left + br.width / 2 + "px";
    tip.classList.add("on");
  };
  dock.addEventListener("pointermove", (e) => {
    if (N.reduced || e.pointerType === "touch") return;
    Object.values(items).forEach((b) => {
      const r = b.getBoundingClientRect();
      const d = Math.abs(e.clientX - (r.left + r.width / 2));
      b.style.setProperty("--s", (1 + 0.3 * Math.exp(-((d / 62) ** 2))).toFixed(3));
    });
    const hit = e.target.closest(".item");
    if (hit) showTip(hit);
    else tip.classList.remove("on");
  });
  dock.addEventListener("pointerleave", () => {
    Object.values(items).forEach((b) => b.style.removeProperty("--s"));
    tip.classList.remove("on");
  });
  dock.addEventListener("focusin", (e) => e.target.matches(".item:focus-visible") && showTip(e.target));
  dock.addEventListener("focusout", () => tip.classList.remove("on"));

  /* ---- router ---- */
  let cur = null, curName = null;
  const root = () => N.$("#view");
  function go(name, instant) {
    if (!N.views[name] || name === curName) return;
    if (cur && cur.destroy) cur.destroy();
    const v = N.views[name];
    curName = name;
    Object.entries(items).forEach(([k, b]) => (k === name ? b.setAttribute("aria-current", "page") : b.removeAttribute("aria-current")));
    const page = h("div.page" + (instant || N.reduced ? ".instant" : ""), h("header.vh", h("h1", v.title), h("p", v.sub)));
    if (v.narrow) page.style.maxWidth = v.narrow + "px";
    const host = h("div.page-body");
    page.append(host);
    root().replaceChildren(page);
    root().scrollTop = 0;
    try {
      cur = v.mount(host) || null;
    } catch (e) {
      cur = null;
      console.error(e);
      host.append(h("p.empty", "This screen failed to load."));
      N.err("This screen failed to load.", e);
    }
    document.title = v.title + " · Nitro";
    if (location.hash.slice(1) !== name) history.replaceState(null, "", "#" + name);
  }
  window.addEventListener("hashchange", () => go(location.hash.slice(1) || "overview"));
  window.addEventListener("keydown", (e) => {
    if (e.ctrlKey || e.metaKey || e.altKey || /^(INPUT|TEXTAREA|SELECT)$/.test(e.target.tagName)) return;
    const i = "1234567".indexOf(e.key);
    if (i >= 0 && ORDER[i]) go(ORDER[i], true);
  });

  /* ---- status chip ---- */
  const chipDot = h("span.dot");
  const chipTxt = h("span", "Connecting");
  const demo = h("span.chip", { hidden: true }, "Demo data");
  const MODE = { auto: "Auto", max: "Max", custom: "Custom", curve: "Curve", smart: "Smart" };
  function chip(s) {
    if (!s) {
      chipDot.className = "dot fail";
      chipTxt.textContent = "No sensor data";
      return;
    }
    chipDot.className = "dot live";
    chipTxt.textContent = `${MODE[s.fan_mode] || N.cap(s.fan_mode)} fans · ${N.cap(s.operating_mode)}`;
  }

  /* ---- boot ---- */
  async function boot() {
    const bar = h("header.topbar", h("div.brand", N.logo(), h("span", "Nitro")), h("div.top-right", demo, h("span.pill", { "aria-live": "polite" }, chipDot, chipTxt)));
    const app = N.$("#app");
    app.append(bar, h("div.dock-wrap", dock));
    N.applyTheme();
    N.store.on(chip);
    go(location.hash.slice(1) || "overview", true);

    try {
      await N.ready();
    } catch (e) {
      N.err("Couldn't start.", e);
      return;
    }
    document.documentElement.classList.add("native-ready");
    const [cfg, info] = await Promise.all([N.api.settings().catch(() => null), N.api.info().catch(() => null)]);
    if (cfg) Object.assign(N.settings, cfg);
    N.applyTheme();
    if (info) {
      demo.hidden = !info.fake;
      N.about = `Version ${info.version || "dev"}${info.fake ? " · showing demo data" : ""}`;
      N.bus.emit("info");
      document.documentElement.classList.toggle("native", !info.browser);
    }
    N.api.history().then((l) => N.store.backfill(l), () => {});
    N.onEvent("snapshot", (s) => N.store.push(s));
    N.onEvent("snapshot:error", (m) => N.store.fail(String(m || "")));
    N.api.snapshot().then((s) => N.store.push(s), () => {});
  }
  document.addEventListener("DOMContentLoaded", boot);
})();
