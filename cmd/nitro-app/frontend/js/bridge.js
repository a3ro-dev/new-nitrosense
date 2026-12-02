/* Backend bridge (Wails bindings) and the live sample store. */
(function () {
  const N = window.N;
  const KEEP_MS = 31 * 60 * 1000;

  const app = () => window.go && window.go.main && window.go.main.App;
  const msg = (e) => new Error(typeof e === "string" ? e : (e && e.message) || "Unknown error");

  async function call(name, ...args) {
    await N.ready();
    const a = app();
    if (!a || !a[name]) throw new Error("The backend isn't available.");
    try {
      return await a[name](...args);
    } catch (e) {
      throw msg(e);
    }
  }

  /* Wails injects window.go after the page loads, so wait for it. */
  N.ready = () =>
    new Promise((resolve, reject) => {
      const t0 = Date.now();
      (function poll() {
        if (app()) return resolve();
        if (Date.now() - t0 > 8000) return reject(new Error("The backend didn't start."));
        setTimeout(poll, 40);
      })();
    });

  N.api = {
    info: () => call("Info"),
    history: () => call("History"),
    gpuHistory: () => call("GPUHistory"),
    batteryHistory: () => call("BatteryHistory"),
    events: () => call("Events"),
    snapshot: () => call("Snapshot"),
    setFanMode: (mode, cpu, gpu) => call("SetFanMode", mode, Math.round(cpu || 0), Math.round(gpu || 0)),
    fanCurve: () => call("FanCurve"),
    defaultCurve: () => call("DefaultCurve"),
    setFanCurve: (pts) => call("SetFanCurve", pts),
    toggles: () => call("Toggles"),
    setToggle: (id, on) => call("SetToggle", id, on),
    operatingModes: () => call("OperatingModes"),
    setOperatingMode: (m) => call("SetOperatingMode", m),
    gpu: () => call("GPU"),
    setGPUPowerLimit: (w) => call("SetGPUPowerLimit", w),
    lockGPUClocks: (a, b) => call("LockGPUClocks", Math.round(a), Math.round(b)),
    resetGPUClocks: () => call("ResetGPUClocks"),
    setGPUMode: (m) => call("SetGPUMode", m),
    killGPUProcess: (pid) => call("KillGPUProcess", pid),
    battery: () => call("Battery"),
    deviceInfo: () => call("DeviceInfo"),
    diagnose: () => call("Diagnose"),
    settings: () => call("GetSettings"),
    saveSettings: (s) => call("SaveSettings", s),
    setTheme: (t) => call("SetTheme", t),
    quit: () => call("Quit"),
    minimise: () => call("WindowMinimise"),
    maximise: () => call("WindowToggleMaximise"),
    hide: () => call("WindowHide"),
    cpuTopology: () => call("CPUTopology"),
    cpuLive: () => call("CPULive"),
    gpuLive: () => call("GPULive"),
    displays: () => call("Displays"),
    panels: () => call("Panels"),
    setRefreshRate: (dev, hz) => call("SetRefreshRate", dev, hz),
    ports: () => call("Ports"),
    audio: () => call("Audio"),
    openDTS: (id) => call("OpenDTS", id),
    restoreAudio: () => call("RestoreAudio"),
    openURL: (u) => call("OpenURL", u),
  };

  N.onEvent = function (name, fn) {
    const t0 = Date.now();
    (function attach() {
      if (window.runtime && window.runtime.EventsOn) return window.runtime.EventsOn(name, fn);
      if (Date.now() - t0 < 8000) setTimeout(attach, 50);
    })();
  };

  /* ---- store ---- */
  const S = (N.store = {
    snap: null,
    status: "loading", // loading | live | error
    snaps: [], // {t, ...snapshot}, oldest first, 30 min
    gpu: [], // {t, awake, power_w, util_pct, temp_c, core_mhz}
    gpuStatus: null, // last full GPU status, kept for the name, limits and process list
    bat: null,
    batHist: [], // {t, percent, rate_w}
    events: [],
    info: { version: "", dev: false },
    range: +localStorage.getItem("nitro-range") || 5 * 60 * 1000,
    subs: new Set(),
  });
  const trim = (a, t) => {
    while (a.length && a[0].t < t - KEEP_MS) a.shift();
  };
  const stamp = (x) => ({ ...x, t: Date.parse(x.time) });
  const emit = (what) => S.subs.forEach((fn) => fn(what));
  S.on = (fn) => (S.subs.add(fn), () => S.subs.delete(fn));
  S.setRange = (ms) => {
    S.range = ms;
    localStorage.setItem("nitro-range", ms);
    emit("range");
  };

  S.backfill = (list) => {
    const have = S.snaps.length ? S.snaps[0].t : Infinity;
    const old = (list || []).map(stamp).filter((s) => !Number.isNaN(s.t) && s.t < have);
    S.snaps = old.concat(S.snaps);
    emit("snap");
  };
  S.push = (s) => {
    const x = stamp(s);
    if (Number.isNaN(x.t)) x.t = Date.now();
    S.snap = x;
    S.status = "live";
    if (!S.snaps.length || x.t > S.snaps[S.snaps.length - 1].t) {
      S.snaps.push(x);
      trim(S.snaps, x.t);
    }
    emit("snap");
  };
  S.fail = (m) => {
    const first = S.status !== "error";
    S.status = "error";
    emit("snap");
    if (first) N.toast("Can't read the sensors. Retrying. " + (m || ""), "err");
  };
  S.pushGPU = (smp, status) => {
    const x = stamp(smp);
    if (!S.gpu.length || x.t > S.gpu[S.gpu.length - 1].t) {
      S.gpu.push(x);
      trim(S.gpu, x.t);
    }
    if (status && status.name) S.gpuStatus = status;
    emit("gpu");
  };
  S.backfillGPU = (list) => {
    S.gpu = (list || []).map(stamp).concat(S.gpu);
    emit("gpu");
  };
  S.pushBat = (b) => {
    S.bat = b;
    if (b && b.present) {
      const t = Date.now();
      if (!S.batHist.length || t - S.batHist[S.batHist.length - 1].t > 5000) S.batHist.push({ t, percent: b.percent, rate_w: b.rate_w });
      trim(S.batHist, t);
    }
    emit("bat");
  };
  S.backfillBat = (list) => {
    S.batHist = (list || []).map(stamp).concat(S.batHist);
    emit("bat");
  };
  S.pushEvent = (e) => {
    S.events.push({ ...e, t: Date.parse(e.time) });
    if (S.events.length > 300) S.events.shift();
    emit("event");
  };
  S.setEvents = (list) => {
    S.events = (list || []).map((e) => ({ ...e, t: Date.parse(e.time) })).sort((a, b) => a.t - b.t);
    emit("event");
  };

  /* The temperature that drives the shared fan curve: the CPU counts 10 °C cooler (see core.cpuOffset). */
  S.driving = (s) => Math.max(s.gpu_temp || 0, (s.sys_temp_valid && s.sys_temp) || 0, s.cpu_temp_valid ? s.cpu_temp - 10 : 0);
  /* The hottest real sensor, and its name. */
  S.hottest = (s) => {
    const c = [["GPU", s.gpu_temp], ["System", s.sys_temp_valid ? s.sys_temp : 0]];
    if (s.cpu_temp_valid) c.push(["CPU", s.cpu_temp]);
    return c.reduce((a, b) => (b[1] > a[1] ? b : a), ["", -Infinity]);
  };
  S.awake = () => {
    const g = S.gpu[S.gpu.length - 1];
    return g ? g.awake : null;
  };
  S.window = (arr, ms) => {
    const t0 = Date.now() - (ms || S.range);
    let i = arr.length;
    while (i > 0 && arr[i - 1].t >= t0) i--;
    return arr.slice(Math.max(0, i - 1));
  };
})();
