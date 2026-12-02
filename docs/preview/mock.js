/* Stand-in for the Wails bridge so the real frontend runs in a plain browser. Not shipped: the app embeds
   cmd/nitro-app/frontend only. It replays trace.json, which holds real readings recorded read-only from this
   laptop (see "note" in that file), and answers every call the way core.Service does.

   Query switches for checking layouts the recording didn't happen to cover. They change the replayed numbers,
   so they are synthetic: ?cpu=sim (CPU sensor valid), ?gpu=awake, ?bat=discharge, ?mode=curve|smart|custom|max,
   ?events=sample (a few made-up timeline entries). */
(function () {
  const q = new URLSearchParams(location.search);
  const st = { fan: q.get("mode"), op: null, pct: 50, curve: [{ temp: 40, pct: 25 }, { temp: 55, pct: 35 }, { temp: 65, pct: 50 }, { temp: 75, pct: 70 }, { temp: 85, pct: 100 }] };
  const DEFAULT = JSON.parse(JSON.stringify(st.curve));
  const wait = (v, ms) => new Promise((r) => setTimeout(() => r(v), ms == null ? 60 : ms));
  const subs = {};
  const emit = (n, d) => (subs[n] || []).forEach((f) => f(d));
  window.runtime = { EventsOn(n, fn) { (subs[n] = subs[n] || []).push(fn); return () => {}; } };

  const TOGGLES = [
    { id: "backlight_30s", label: "Keyboard backlight timeout", detail: "Turn the keyboard light off after 30 seconds without input." },
    { id: "win_key", label: "Windows key", detail: "Off disables the Windows key, so it can't interrupt a game." },
    { id: "sticky_key", label: "Sticky keys shortcut", detail: "Pressing Shift five times opens the Sticky Keys prompt." },
  ];
  const OPS = { 0: "quiet", 1: "balanced", 4: "performance", 5: "turbo", 6: "eco" };

  Promise.all([fetch("trace.json").then((r) => r.json()), fetch("hw.json").then((r) => r.json())]).then(([T, HW]) => {
    const n = T.snaps.length, span = T.snaps[n - 1].t;
    const start = Date.now() - span;
    const on = Object.fromEntries(T.toggles.map((t) => [t.id, t.on]));
    st.op = st.op || T.snaps[n - 1].operating_mode;
    const sim = q.get("cpu") === "sim", awake = q.get("gpu") === "awake", drain = q.get("bat") === "discharge";
    const rnd = (i, k) => Math.sin(i * 12.9898 + k * 78.233) * 0.5 + 0.5; // stable pseudo noise

    function snap(i, t) {
      const b = T.snaps[i];
      const mode = st.fan || b.fan_mode;
      const s = { time: new Date(t).toISOString(), cpu_temp: 25, cpu_temp_valid: false, gpu_temp: b.gpu_temp, sys_temp: b.sys_temp,
        cpu_fan_rpm: b.cpu_fan_rpm, gpu_fan_rpm: b.gpu_fan_rpm, cpu_usage: b.cpu_usage, gpu_usage: b.gpu_usage, ram_usage: b.ram_usage,
        fan_mode: mode, fan_pct: mode === "custom" ? st.pct : mode === "curve" || mode === "smart" ? Math.round(pct(Math.max(b.gpu_temp, b.sys_temp))) : 0, operating_mode: st.op };
      if (sim) {
        s.cpu_temp_valid = true;
        s.cpu_temp = Math.round((42 + b.cpu_usage * 0.5 + rnd(i, 1) * 3) * 10) / 10;
        s.cpu_core_temps = Array.from({ length: 8 }, (_, c) => Math.round((s.cpu_temp - 6 + rnd(i, c + 2) * 9) * 10) / 10);
        s.cpu_power_w = Math.round((7 + b.cpu_usage * 0.42 + rnd(i, 9) * 2) * 10) / 10;
      }
      if (awake) { s.gpu_usage = Math.round(20 + rnd(i, 4) * 50); s.gpu_temp = Math.round(60 + rnd(i, 5) * 12); }
      return s;
    }
    function pct(temp) {
      const p = st.curve;
      if (temp <= p[0].temp) return p[0].pct;
      for (let i = 1; i < p.length; i++) if (temp <= p[i].temp) return p[i - 1].pct + ((temp - p[i - 1].temp) * (p[i].pct - p[i - 1].pct)) / (p[i].temp - p[i - 1].temp);
      return p[p.length - 1].pct;
    }
    const gpuStatus = (i) => awake
      ? { name: "NVIDIA GeForce RTX 4050 Laptop GPU", driver: "581.57", awake: true, temp_c: 64 + Math.round(rnd(i, 5) * 6), power_w: 14 + rnd(i, 6) * 22, power_limit_w: 70, min_limit_w: 35, max_limit_w: 115, core_mhz: 1480, mem_mhz: 8001, util_pct: Math.round(20 + rnd(i, 4) * 50), vram_used_mb: 2240, vram_total_mb: 6144, pstate: "P2", throttle_reasons: ["sw_power_cap"], processes: [{ pid: 4242, name: "Cyberpunk2077.exe", vram_mb: 1810 }, { pid: 9912, name: "chrome.exe", vram_mb: 310 }, { pid: 1308, name: "dwm.exe", vram_mb: 120 }], gpu_mode: "" }
      : { name: "NVIDIA GeForce RTX 4050 Laptop GPU", driver: "", awake: false, temp_c: 0, power_w: 0, power_limit_w: 0, min_limit_w: 0, max_limit_w: 0, core_mhz: 0, mem_mhz: 0, util_pct: 0, vram_used_mb: 0, vram_total_mb: 0, pstate: "", throttle_reasons: [], processes: [], gpu_mode: "" };
    const gSample = (i, t) => {
      const g = gpuStatus(i);
      return { time: new Date(t).toISOString(), awake: g.awake, power_w: g.power_w, util_pct: g.util_pct, temp_c: g.temp_c, core_mhz: g.core_mhz };
    };
    const B = T.meta.battery;
    const battery = (t) => {
      const pctNow = drain ? 71 : B.percent, rate = drain ? -21.6 : 0;
      return { present: true, percent: pctNow, ac_online: !drain, charging: false, rate_w: rate, voltage_v: drain ? 15.2 : 0, remaining_wh: Math.round(B.full_wh * pctNow) / 100,
        full_wh: B.full_wh, design_wh: B.design_wh, health_pct: Math.round((B.full_wh / B.design_wh) * 1000) / 10, cycles: B.cycles, minutes_left: drain ? Math.round((B.full_wh * pctNow / 100 / 21.6) * 60) : -1 };
    };

    const events = [{ time: new Date(start).toISOString(), kind: "app", level: "info", title: "Started watching", detail: `${st.fan || T.snaps[0].fan_mode} fans, ${st.op} mode` }];
    if (q.get("events") === "sample") {
      const at = (min) => new Date(Date.now() - min * 60000).toISOString();
      events.unshift(
        { time: at(41), kind: "gpu", level: "info", title: "dGPU woke up", detail: "used by Cyberpunk2077.exe, chrome.exe" },
        { time: at(38), kind: "thermal", level: "warn", title: "GPU reached 81 °C", detail: "above 80 °C" },
        { time: at(37), kind: "throttle", level: "warn", title: "GPU throttling", detail: "software power cap" },
        { time: at(29), kind: "thermal", level: "info", title: "GPU back under 80 °C", detail: "now 76 °C" },
        { time: at(22), kind: "gpu", level: "info", title: "dGPU went to sleep", detail: "was awake for 19 min 12 s" },
        { time: at(12), kind: "mode", level: "info", title: "Fan mode: Curve", detail: "was Auto" },
        { time: at(6), kind: "power", level: "info", title: "Running on battery", detail: "battery at 100%" },
        { time: at(3), kind: "power", level: "info", title: "Charger connected", detail: "battery at 94%" });
    }

    let idx = n - 1, dir = -1; // continue backwards from the end of the history so the chart has no jump
    setInterval(() => {
      idx += dir;
      if (idx >= n - 1 || idx <= 0) dir = -dir;
      emit("snapshot", snap(idx, Date.now()));
    }, 1600);
    setInterval(() => emit("gpu", { sample: gSample(idx, Date.now()), status: gpuStatus(idx) }), 3000);
    setInterval(() => emit("battery", battery(Date.now())), 10000);

    const ok = () => wait(null);
    const bad = (m) => Promise.reject(m);
    const validate = (p) => {
      if (p.length < 2 || p.length > 10) return `a fan curve needs 2 to 10 points, got ${p.length}`;
      const s = [...p].sort((a, b) => a.temp - b.temp);
      for (let i = 1; i < s.length; i++) { if (s[i].temp === s[i - 1].temp) return `two points at ${s[i].temp}°C`; if (s[i].pct < s[i - 1].pct) return "the fan would slow down as it gets hotter"; }
      const l = s[s.length - 1];
      return l.pct < 70 || l.temp > 90 ? "the curve must reach at least 70% by 90°C" : "";
    };
    const info = { model: "Acer Nitro ANV15-51", serial: "NXXXXXXXXXXXXXXXXXXXXX", snid: "XXXXXXXXXXXX", bios: "V1.12", cpu: "13th Gen Intel Core i5-13420H", gpu: "NVIDIA GeForce RTX 4050 Laptop GPU", ram_mb: Math.round(T.meta.ram_total_mb), os: "Windows 11 Home 24H2" };

    window.go = { main: { App: {
      Info: () => wait({ version: "preview", dev: false, browser: true }, 0),
      History() { const now = Date.now(); return wait(T.snaps.map((s, i) => snap(i, now - span + s.t)), 0); },
      GPUHistory() { const now = Date.now(); return wait(T.gpu.map((g) => gSample(Math.min(n - 1, Math.round((g.t / span) * (n - 1))), now - span + g.t)), 0); },
      BatteryHistory() { const now = Date.now(), b = battery(now); return wait(Array.from({ length: 30 }, (_, i) => ({ time: new Date(now - (29 - i) * 10000).toISOString(), percent: b.percent, rate_w: b.rate_w })), 0); },
      Events: () => wait(events, 0),
      Snapshot: () => wait(snap(idx, Date.now())),
      SetFanMode(m, c) { st.fan = m; st.pct = c || st.pct; return ok(); },
      FanCurve: () => wait(JSON.parse(JSON.stringify(st.curve))),
      DefaultCurve: () => wait(JSON.parse(JSON.stringify(DEFAULT)), 0),
      SetFanCurve(p) { const e = validate(p); if (e) return bad(e); st.curve = [...p].sort((a, b) => a.temp - b.temp); return ok(); },
      Toggles: () => wait(TOGGLES.map((t) => ({ ...t, on: on[t.id] })), 150),
      SetToggle(id, v) { on[id] = v; return ok(); },
      OperatingModes: () => wait(["whisper", "eco", "quiet", "balanced", "performance", "ultimate"], 200), // core.availableProfiles for [0 1 4 6]
      SetOperatingMode(m) { st.op = m; return ok(); },
      GPU: () => wait(gpuStatus(idx)),
      SetGPUPowerLimit: ok, LockGPUClocks: ok, ResetGPUClocks: ok, SetGPUMode: ok, KillGPUProcess: ok,
      Battery: () => wait(battery(Date.now())),
      DeviceInfo: () => wait(info, 150),
      Diagnose: () => wait([
        { area: "fans", name: "Fan response", status: "ok", detail: "Both fans answer the controller." },
        { area: "thermals", name: "CPU temperature source", status: "warn", detail: "Using the EC value, which is frozen at 25 °C. Run Nitro elevated for the real sensor." },
        { area: "thermals", name: "GPU and system sensors", status: "ok", detail: "Both read inside the normal range." },
        { area: "battery", name: "Battery health", status: "warn", detail: "62% of design capacity after 718 cycles." },
        { area: "gpu", name: "NVIDIA driver", status: "ok", detail: "nvidia-smi answers." },
        { area: "memory", name: "Memory use", status: "warn", detail: "91% of 16 GB in use." },
        { area: "acer-services", name: "AcerAgentService", status: "ok", detail: "Running, port 46933 answers." },
      ], 700),
      GetSettings: () => wait({ theme: q.get("theme") || "dark", accent: "neutral", start_minimized: false }, 0),
      // hw.json: one read of each hardware call on this laptop (MAC addresses blanked); CPULive and GPULive wobble around it
      CPUTopology: () => wait(HW.topo, 80),
      CPULive() { const k = Date.now() / 1000; return wait({ util: HW.live.util.map((u, i) => Math.max(0, Math.min(100, u + 12 * Math.sin(k + i)))), mhz: HW.live.mhz.map((m, i) => m * (1 + 0.6 * Math.max(0, Math.sin(k / 3 + i)))) }); },
      GPULive: () => wait(HW.gpus.map((g) => ({ ...g, util: Math.max(0, g.util + 6 * Math.sin(Date.now() / 1500)) }))),
      Displays: () => wait(HW.displays, 120), Panels: () => wait(HW.panels, 300), Ports: () => wait(HW.ports, 600), Audio: () => wait(HW.audio, 500),
      SetRefreshRate(dev, hz) { HW.displays[0].current.hz = hz; return ok(); }, OpenDTS: ok, RestoreAudio: ok, OpenURL: ok,
      SaveSettings: ok, SetTheme: ok, Quit: ok, WindowMinimise: ok, WindowToggleMaximise: ok, WindowHide: ok, Copy: ok,
    } } };
  });
})();
