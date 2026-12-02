/* Clean mic: the chosen microphone through RNNoise and out to a virtual cable (VB-Audio), so any app that picks
   the cable's other end as its mic hears the cleaned voice. Runs in this window, so it keeps going while the
   window is hidden to the tray, and starts with the app when it was on. */
(function () {
  const N = window.N;
  const KEY = "nitro-denoise";
  const D = (N.denoise = {
    cfg: Object.assign({ on: false, input: "", output: "", strength: 0.9 }, JSON.parse(localStorage.getItem(KEY) || "{}")),
    running: false,
    vad: 0,
    err: "",
    subs: new Set(),
  });
  let ctx = null, stream = null, node = null, mod = null, monitorEl = null;
  const emit = () => D.subs.forEach((f) => f());
  const save = () => localStorage.setItem(KEY, JSON.stringify(D.cfg));
  D.on = (f) => (D.subs.add(f), () => D.subs.delete(f));
  D.set = (patch) => {
    Object.assign(D.cfg, patch);
    save();
    if (node && patch.strength != null) node.port.postMessage({ strength: D.cfg.strength });
  };

  /* Ask for the mic once so device names show up. */
  D.unlock = async () => {
    const s = await navigator.mediaDevices.getUserMedia({ audio: true });
    s.getTracks().forEach((t) => t.stop());
  };
  D.devices = async () => {
    const all = await navigator.mediaDevices.enumerateDevices();
    return { inputs: all.filter((d) => d.kind === "audioinput"), outputs: all.filter((d) => d.kind === "audiooutput") };
  };
  /* The cable's render end, where the clean voice goes. */
  D.pickCable = (outputs) => outputs.find((d) => /VB-Audio Virtual Cable|CABLE Input/i.test(d.label)) || outputs.find((d) => /VB-Audio|CABLE/i.test(d.label));

  D.start = async () => {
    await D.stop(true);
    D.err = "";
    try {
      if (!D.cfg.output) throw new Error("Pick where the clean voice goes (a virtual cable).");
      ctx = new AudioContext({ sampleRate: 48000, latencyHint: "interactive" });
      if (!mod) {
        const bytes = await (await fetch(N.asset("vendor/rnnoise/rnnoise.wasm"))).arrayBuffer();
        mod = await WebAssembly.compile(bytes);
      }
      await ctx.audioWorklet.addModule(N.asset("js/denoise-worklet.js"));
      stream = await navigator.mediaDevices.getUserMedia({
        audio: { deviceId: D.cfg.input ? { exact: D.cfg.input } : undefined, channelCount: 1, echoCancellation: false, noiseSuppression: false, autoGainControl: false },
      });
      const src = ctx.createMediaStreamSource(stream);
      node = new AudioWorkletNode(ctx, "rnnoise", { processorOptions: { module: mod }, outputChannelCount: [2] });
      node.port.postMessage({ strength: D.cfg.strength });
      node.port.onmessage = (e) => {
        D.vad = e.data.vad;
        emit();
      };
      D.rawTap = ctx.createAnalyser();
      D.cleanTap = ctx.createAnalyser();
      D.rawTap.fftSize = D.cleanTap.fftSize = 1024;
      src.connect(D.rawTap);
      src.connect(node).connect(D.cleanTap);
      node.connect(ctx.destination);
      await ctx.setSinkId(D.cfg.output);
      if (ctx.state !== "running") await ctx.resume();
      D.running = true;
      D.set({ on: true });
    } catch (e) {
      D.err = e.message || String(e);
      await D.stop(true);
    }
    emit();
    return D.running;
  };
  D.stop = async (keepCfg) => {
    if (node) node.port.postMessage({ stop: true });
    if (stream) stream.getTracks().forEach((t) => t.stop());
    if (monitorEl) (monitorEl.pause(), (monitorEl = null));
    if (ctx) await ctx.close().catch(() => {});
    ctx = stream = node = null;
    D.rawTap = D.cleanTap = null;
    D.running = false;
    D.vad = 0;
    if (!keepCfg) D.set({ on: false });
    emit();
  };
  /* Hear yourself through the default speakers or headphones, to judge the result. */
  D.monitor = async (on) => {
    if (!on || !ctx) {
      if (monitorEl) (monitorEl.pause(), (monitorEl = null));
      return;
    }
    const dest = ctx.createMediaStreamDestination();
    node.connect(dest);
    monitorEl = new Audio();
    monitorEl.srcObject = dest.stream;
    await monitorEl.setSinkId("default").catch(() => {});
    await monitorEl.play();
  };
  D.level = (an) => {
    if (!an) return 0;
    const b = new Float32Array(an.fftSize);
    an.getFloatTimeDomainData(b);
    let s = 0;
    for (const v of b) s += v * v;
    const db = 10 * Math.log10(s / b.length + 1e-12);
    return Math.max(0, Math.min(1, (db + 70) / 70)); // -70..0 dBFS
  };

  document.addEventListener("DOMContentLoaded", () => D.cfg.on && N.ready().then(() => D.start()).catch(() => {}));
})();
