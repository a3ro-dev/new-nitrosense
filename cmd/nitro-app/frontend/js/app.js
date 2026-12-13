/* Shell: title bar, sidebar, router, theme, boot. */
(function () {
  const N = window.N, h = N.h, S = N.store;
  N.isLinux = /linux/i.test(navigator.platform || navigator.userAgent);

  const NAV = [
    ["overview", "Overview", "overview"],
    ["thermals", "Thermals", "thermo"],
    ["fans", "Fans", "fans"],
    ["power", "Power", "power"],
    "sep",
    ["cpu", "CPU", "cpu"],
    ["gpu", "Graphics", "gpu"],
    ["display", "Display", "display"],
    ["audio", "Audio", "audio"],
    ["ports", "Ports", "ports"],
    "sep",
    ["activity", "Activity", "activity"],
    ["system", "System", "system"],
    ["settings", "Settings", "settings"],
  ];
  const ORDER = NAV.filter((n) => n !== "sep").map((n) => n[0]);
  N.settings = { theme: "system", accent: "neutral", start_minimized: false };

  /* ---- theme ---- */
  const dark = window.matchMedia("(prefers-color-scheme: dark)");
  N.applyTheme = function () {
    const t = N.settings.theme === "system" ? (dark.matches ? "dark" : "light") : N.settings.theme;
    document.documentElement.dataset.theme = t;
    N.readColors();
    if (N.api.setTheme) N.api.setTheme(N.settings.theme).catch(() => {});
  };
  dark.addEventListener("change", () => N.settings.theme === "system" && N.applyTheme());

  /* ---- shared page-header pieces ---- */
  N.rangeSeg = function () {
    const seg = N.seg([{ value: "60000", label: "1m" }, { value: "300000", label: "5m" }, { value: "1800000", label: "30m" }], String(S.range), (v) => {
      S.setRange(+v);
      seg.set(v);
    }, { small: true, label: "Time range" });
    seg.el.classList.add("range");
    return seg.el;
  };
  /* A page = header row (title + right-hand controls) + body. */
  N.page = (title, right) => h("header.ph-row", h("h1", title), h("div.grow"), right);

  /* ---- sidebar ---- */
  const side = h("nav.side", { "aria-label": "Sections" });
  const items = {};
  NAV.forEach((n) => {
    if (n === "sep") return side.append(h("div", { style: "height:10px" }));
    const b = h("button.nav", { type: "button", title: n[1], "data-name": n[0], onclick: () => go(n[0]) }, N.icon(n[2], 17), h("span.lb", n[1]));
    items[n[0]] = b;
    side.append(b);
  });

  /* ---- router ---- */
  let cur = null, curName = null;
  const root = () => N.$("#view");
  function go(name, instant) {
    if (!N.views[name] || name === curName) return;
    if (cur && cur.destroy) cur.destroy();
    curName = name;
    Object.entries(items).forEach(([k, b]) => (k === name ? b.setAttribute("aria-current", "page") : b.removeAttribute("aria-current")));
    const page = h("div.page" + (instant || N.reduced ? ".instant" : ""));
    root().replaceChildren(page);
    root().scrollTop = 0;
    try {
      cur = N.views[name].mount(page) || null;
    } catch (e) {
      cur = null;
      console.error(e);
      page.append(h("p.empty", "This screen failed to load."));
      N.err("This screen failed to load.", e);
    }
    document.title = N.cap(name) + " · Nitro";
    if (location.hash.slice(1) !== name) history.replaceState(null, "", "#" + name);
  }
  window.addEventListener("hashchange", () => go(location.hash.slice(1) || "overview"));
  window.addEventListener("keydown", (e) => {
    if (e.ctrlKey || e.metaKey || e.altKey || /^(INPUT|TEXTAREA|SELECT)$/.test(e.target.tagName)) return;
    const i = "123456789".indexOf(e.key);
    if (i >= 0 && ORDER[i]) go(ORDER[i], true);
  });

  /* ---- title bar ---- */
  const dot = h("span.dot.idle");
  const stateTxt = h("span", "Connecting");
  const MODE = { auto: "Auto", max: "Max", custom: "Custom", curve: "Curve", smart: "Smart" };
  S.on(() => {
    const s = S.snap;
    if (S.status === "error" || !s) {
      dot.className = "dot " + (S.status === "error" ? "crit" : "idle");
      stateTxt.textContent = S.status === "error" ? "No sensor data" : "Connecting";
      return;
    }
    dot.className = "dot ok";
    stateTxt.textContent = `${MODE[s.fan_mode] || N.cap(s.fan_mode)} fans · ${N.cap(s.operating_mode)}`;
  });
  const devChip = h("span.pill", { hidden: true }, "Simulated sensors"); // only with --dev-fake
  const wb = (cls, label, svg, fn) => h("button" + cls, { type: "button", "aria-label": label, onclick: () => fn().catch(() => {}), html: svg });
  const bar = h("header.titlebar",
    h("div.brand", N.logo(), h("span", "Nitro")),
    h("div.tb-gap"),
    devChip,
    h("span.pill", { "aria-live": "polite" }, dot, stateTxt),
    h("div.winbtns",
      wb("", "Minimise", '<svg width="10" height="10" viewBox="0 0 10 10"><path d="M0 5h10" stroke="currentColor"/></svg>', () => N.api.minimise()),
      wb("", "Maximise", '<svg width="10" height="10" viewBox="0 0 10 10"><rect x=".5" y=".5" width="9" height="9" fill="none" stroke="currentColor"/></svg>', () => N.api.maximise()),
      wb(".x", "Close to the background", '<svg width="10" height="10" viewBox="0 0 10 10"><path d="M0 0l10 10M10 0L0 10" stroke="currentColor"/></svg>', () => N.api.hide())));
  bar.addEventListener("dblclick", (e) => e.target === bar && N.api.maximise().catch(() => {}));

  /* ---- boot ---- */
  async function boot() {
    N.$("#app").prepend(bar, side);
    N.applyTheme();
    go(location.hash.slice(1) || "overview", true);
    try {
      await N.ready();
    } catch (e) {
      N.err("Couldn't start.", e);
      return;
    }
    const [cfg, info] = await Promise.all([N.api.settings().catch(() => null), N.api.info().catch(() => null)]);
    if (cfg) Object.assign(N.settings, cfg);
    if (info) {
      S.info = info;
      devChip.hidden = !info.dev;
      if (info.os) N.isLinux = info.os === "linux";
      document.documentElement.classList.toggle("native", !info.browser);
      document.documentElement.classList.toggle("linux", N.isLinux);
    }
    N.applyTheme();
    N.onEvent("snapshot", (s) => S.push(s));
    N.onEvent("snapshot:error", (m) => S.fail(String(m || "")));
    N.onEvent("gpu", (d) => d && S.pushGPU(d.sample, d.status));
    N.onEvent("battery", (b) => S.pushBat(b));
    N.onEvent("event", (e) => S.pushEvent(e));
    N.api.history().then((l) => S.backfill(l), () => {});
    N.api.gpuHistory().then((l) => S.backfillGPU(l), () => {});
    N.api.batteryHistory().then((l) => S.backfillBat(l), () => {});
    N.api.events().then((l) => S.setEvents(l), () => {});
    N.api.gpu().then((g) => g && g.name && ((S.gpuStatus = g), S.subs.forEach((f) => f("gpu"))), () => {});
    N.api.battery().then((b) => S.pushBat(b), () => {});
    N.api.snapshot().then((s) => S.push(s), () => {});
  }
  document.addEventListener("DOMContentLoaded", boot);
})();
