/* Stand-in for the Wails bridge so the real frontend runs in a plain browser.
   Not shipped: the app embeds cmd/nitro-app/frontend only. */
(function () {
  const q = new URLSearchParams(location.search);
  const st = { fan: q.get("mode") || "curve", op: "balanced", pct: 35, gpuMode: "hybrid", asleep: q.get("gpu") === "asleep" };
  const cfgKey = "nitro-preview-settings";
  const wait = (v, ms) => new Promise((r) => setTimeout(() => r(v), ms == null ? 120 : ms));
  const wob = (t, a, p, ph) => a * Math.sin(t / p + (ph || 0));

  function sample(ms) {
    const t = ms / 1000;
    const load = 34 + wob(t, 16, 38) + wob(t, 7, 9, 1) + wob(t, 4, 3.1, 2);
    const cpu = 54 + wob(t, 7, 41) + wob(t, 2.2, 7, 1) + (load - 34) * 0.12;
    const gpu = st.asleep ? 0 : 47 + wob(t, 4, 53, 2) + wob(t, 1.1, 6);
    const hot = Math.max(cpu, gpu);
    let rpm = Math.max(0, 2300 + (hot - 50) * 105);
    if (st.fan === "max") rpm = 6150 + wob(t, 40, 5);
    if (st.fan === "custom") rpm = 1500 + st.pct * 42;
    if (st.fan === "auto" && hot < 52) rpm = 0;
    return {
      time: new Date(ms).toISOString(),
      cpu_temp: cpu, gpu_temp: gpu, sys_temp: 38 + wob(t, 2.5, 90) + wob(t, 0.4, 8),
      cpu_fan_rpm: Math.round(rpm), gpu_fan_rpm: Math.round(rpm * 0.93),
      cpu_usage: Math.max(2, load), gpu_usage: st.asleep ? 0 : Math.max(0, 9 + wob(t, 8, 27)), ram_usage: 61 + wob(t, 2, 120),
      fan_mode: st.fan, fan_pct: st.fan === "custom" ? st.pct : st.fan === "curve" || st.fan === "smart" ? Math.round(rpm / 65) : 0,
      operating_mode: st.op,
    };
  }

  const subs = {};
  window.runtime = {
    EventsOn(name, fn) { (subs[name] = subs[name] || []).push(fn); return () => {}; },
  };
  setInterval(() => (subs.snapshot || []).forEach((f) => f(sample(Date.now()))), 1500);

  let procs = [{ pid: 4242, name: "chrome.exe", vram_mb: 410 }, { pid: 9912, name: "Code.exe", vram_mb: 188 }, { pid: 1308, name: "dwm.exe", vram_mb: 96 }];
  const ok = () => wait(null);
  window.go = { main: { App: {
    Info: () => wait({ version: "preview", fake: true, browser: true }, 0),
    History() {
      const now = Date.now(), out = [];
      for (let t = now - 300000; t < now; t += 1500) out.push(sample(t));
      return wait(out, 0);
    },
    Snapshot: () => wait(sample(Date.now())),
    SetFanMode(mode, c) { st.fan = mode; st.pct = c; return ok(); },
    OperatingModes: () => wait(["quiet", "balanced", "performance", "turbo"], 350),
    SetOperatingMode(m) { st.op = m; return ok(); },
    GPU() {
      const t = Date.now() / 1000, awake = !st.asleep;
      return wait({
        name: "NVIDIA GeForce RTX 4050 Laptop GPU", driver: "581.57", awake, temp_c: awake ? 47 + wob(t, 2, 20) : 0,
        power_w: awake ? 14 + wob(t, 3, 11) : 0, power_limit_w: 95, min_limit_w: 35, max_limit_w: 115,
        core_mhz: awake ? 1380 + Math.round(wob(t, 90, 7)) : 0, mem_mhz: awake ? 8001 : 0, util_pct: awake ? 11 + wob(t, 6, 13) : 0,
        vram_used_mb: awake ? 704 : 0, vram_total_mb: 6144, pstate: "P5", throttle_reasons: awake ? ["Idle clocks"] : [],
        processes: awake ? procs : [], gpu_mode: st.gpuMode,
      }, 380);
    },
    SetGPUPowerLimit: ok, LockGPUClocks: ok, ResetGPUClocks: ok,
    SetGPUMode(m) { return ok(); },
    KillGPUProcess(pid) { procs = procs.filter((p) => p.pid !== pid); return ok(); },
    DeviceInfo: () => wait({ model: "Nitro ANV15-51", serial: "NHQNBSA0042310A1B77600", snid: "42310A1B776", bios: "V1.12", cpu: "Intel Core i5-13420H", gpu: "NVIDIA GeForce RTX 4050 Laptop GPU", ram_mb: 16384, os: "Windows 11 Home 24H2 (26100)" }, 420),
    Diagnose: () => wait([
      { area: "fans", name: "CPU fan tach", status: "ok", detail: "Responds from 0 to 6,300 rpm" },
      { area: "fans", name: "GPU fan tach", status: "ok", detail: "Responds from 0 to 5,900 rpm" },
      { area: "thermals", name: "Idle temperatures", status: "ok", detail: "CPU 41 °C, GPU asleep" },
      { area: "thermals", name: "Sustained load", status: "skip", detail: "Skipped. Takes about a minute and spins the fans up." },
      { area: "battery", name: "Wear level", status: "warn", detail: "Holds 82% of its design capacity" },
      { area: "storage", name: "SMART status", status: "ok", detail: "NVMe reports healthy" },
      { area: "gpu", name: "Driver", status: "ok", detail: "581.57, current" },
      { area: "acer-services", name: "AcerAgentService", status: "ok", detail: "Running" },
      { area: "acer-services", name: "Acer Quick Access", status: "fail", detail: "Not installed. Fn shortcuts may not respond." },
    ], 900),
    GetSettings() { try { return wait(Object.assign({ theme: "system", accent: "neutral", start_minimized: false }, JSON.parse(localStorage.getItem(cfgKey) || "{}")), 0); } catch (e) { return wait({}, 0); } },
    SaveSettings(s) { localStorage.setItem(cfgKey, JSON.stringify(s)); return ok(); },
    SetTheme: () => wait(null, 0),
    Copy: (t) => navigator.clipboard.writeText(t),
  } } };
})();
