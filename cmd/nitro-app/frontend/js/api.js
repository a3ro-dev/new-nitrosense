/* Backend bridge (Wails bindings) and the live sample store. */
(function () {
  const N = window.N;
  const WINDOW_MS = 5 * 60 * 1000;

  const app = () => window.go && window.go.main && window.go.main.App;
  const msg = (e) => new Error(typeof e === "string" ? e : (e && e.message) || "Unknown error");

  async function call(name, ...args) {
    const a = app();
    if (!a || !a[name]) throw new Error("The backend isn't available.");
    try {
      return await a[name](...args);
    } catch (e) {
      throw msg(e);
    }
  }

  /* Wails injects window.go after the page loads, so wait for it. */
  N.ready = function () {
    return new Promise((resolve, reject) => {
      const t0 = Date.now();
      (function poll() {
        if (app()) return resolve();
        if (Date.now() - t0 > 8000) return reject(new Error("The backend didn't start."));
        setTimeout(poll, 40);
      })();
    });
  };

  N.api = {
    info: () => call("Info"),
    history: () => call("History"),
    snapshot: () => call("Snapshot"),
    setFanMode: (mode, cpu, gpu) => call("SetFanMode", mode, Math.round(cpu || 0), Math.round(gpu || 0)),
    operatingModes: () => call("OperatingModes"),
    setOperatingMode: (m) => call("SetOperatingMode", m),
    gpu: () => call("GPU"),
    setGPUPowerLimit: (w) => call("SetGPUPowerLimit", w),
    lockGPUClocks: (min, max) => call("LockGPUClocks", Math.round(min), Math.round(max)),
    resetGPUClocks: () => call("ResetGPUClocks"),
    setGPUMode: (m) => call("SetGPUMode", m),
    killGPUProcess: (pid) => call("KillGPUProcess", pid),
    deviceInfo: () => call("DeviceInfo"),
    diagnose: () => call("Diagnose"),
    settings: () => call("GetSettings"),
    saveSettings: (s) => call("SaveSettings", s),
    setTheme: (t) => call("SetTheme", t),
    quit: () => call("Quit"),
  };

  /* Wails events. The runtime object also appears late, so subscribe lazily. */
  N.onEvent = function (name, fn) {
    const t0 = Date.now();
    (function attach() {
      if (window.runtime && window.runtime.EventsOn) return window.runtime.EventsOn(name, fn);
      if (Date.now() - t0 < 8000) setTimeout(attach, 50);
    })();
  };

  /* ---- sample store: 5 minutes of history per series ---- */
  const KEYS = {
    cpu: (s) => s.cpu_temp,
    gpu: (s) => s.gpu_temp,
    sys: (s) => s.sys_temp,
    cpuFan: (s) => s.cpu_fan_rpm,
    gpuFan: (s) => s.gpu_fan_rpm,
    cpuUse: (s) => s.cpu_usage,
    gpuUse: (s) => s.gpu_usage,
    ram: (s) => s.ram_usage,
  };
  const S = (N.store = {
    snap: null,
    status: "loading", // loading | live | error
    lastT: 0,
    h: {},
    subs: new Set(),
  });
  Object.keys(KEYS).forEach((k) => (S.h[k] = []));

  function add(s, t) {
    for (const k in KEYS) {
      const a = S.h[k];
      const v = KEYS[k](s);
      if (typeof v !== "number" || Number.isNaN(v)) continue;
      if (a.length && t <= a[a.length - 1].t) continue;
      a.push({ t, v });
      while (a.length && a[0].t < t - WINDOW_MS - 3000) a.shift();
    }
    S.lastT = Math.max(S.lastT, t);
  }
  S.backfill = (list) => {
    (list || []).forEach((s) => {
      const t = Date.parse(s.time);
      if (!Number.isNaN(t)) add(s, t);
    });
  };
  S.push = (s) => {
    S.snap = s;
    S.status = "live";
    add(s, Date.now());
    S.subs.forEach((fn) => fn(s));
  };
  S.fail = (m) => {
    const first = S.status !== "error";
    S.status = "error";
    S.subs.forEach((fn) => fn(null));
    if (first) N.toast("Can't read sensors. Retrying. " + (m || ""), "err");
  };
  S.on = (fn) => {
    S.subs.add(fn);
    return () => S.subs.delete(fn);
  };
  S.stats = (k) => {
    const a = S.h[k];
    if (!a.length) return null;
    let min = Infinity, max = -Infinity, sum = 0;
    for (const p of a) {
      if (p.v < min) min = p.v;
      if (p.v > max) max = p.v;
      sum += p.v;
    }
    return { min, max, avg: sum / a.length };
  };
  S.WINDOW_MS = WINDOW_MS;
})();
