/* Audio: the clean-mic denoiser, speaker and microphone tests, DTS:X Ultra, and every audio device's state. */
(function () {
  const N = window.N, h = N.h, D = N.denoise;

  const select = (label) => h("select.field.sel", { "aria-label": label });
  const fillSelect = (sel, list, value, none) => {
    sel.replaceChildren(...(none ? [h("option", { value: "" }, none)] : []), ...list.map((d) => h("option", { value: d.deviceId }, d.label || "Unnamed device")));
    if (value && list.some((d) => d.deviceId === value)) sel.value = value;
  };
  const meter = () => {
    const bar = h("i"), mark = h("b");
    return { el: h("div.meter", bar, mark), set: (v, peak) => ((bar.style.width = v * 100 + "%"), (mark.style.left = (peak || 0) * 100 + "%")) };
  };

  N.views.audio = {
    mount(root) {
      let dead = false, raf = 0, devs = { inputs: [], outputs: [] }, status = null;

      /* ---- clean mic ---- */
      const sw = N.switch("Clean microphone", D.running, async (v) => {
        sw.disabled = true;
        if (v) await D.start();
        else await D.stop();
        sw.disabled = false;
        paintClean();
      });
      const inSel = select("Microphone to clean"), outSel = select("Send the clean voice to");
      inSel.onchange = () => (D.set({ input: inSel.value }), D.running && D.start());
      outSel.onchange = () => (D.set({ output: outSel.value }), D.running && D.start());
      const stV = h("output", Math.round(D.cfg.strength * 100) + "%");
      const st = N.slider(50, 100, 1, Math.round(D.cfg.strength * 100), (v) => ((stV.textContent = v + "%"), D.set({ strength: v / 100 })));
      st.setAttribute("aria-label", "Noise removal strength");
      const mRaw = meter(), mClean = meter(), mVoice = meter();
      const listen = N.switch("Listen to the result", false, async (v) => {
        listen.set(v);
        await D.monitor(v).catch((e) => N.err("Couldn't play it back.", e));
      });
      const howto = h("p.lead", { style: "margin-top:10px" });
      const cleanErr = h("p.small.crit", { role: "alert" });
      const unlockBtn = h("button.btn.sm", { type: "button", hidden: true, onclick: unlock }, "Allow microphone access");
      const clean = h("section.panel.c7", { "aria-label": "Clean microphone" },
        h("div.hd", h("h2", "Clean microphone"), h("span.sub", "RNNoise, a small recurrent network"), h("div.grow"), sw),
        unlockBtn,
        h("div.sl", { style: "grid-template-columns:120px 1fr" }, h("span.dim", "Microphone"), inSel),
        h("div.sl", { style: "grid-template-columns:120px 1fr;margin-top:6px" }, h("span.dim", "Send it to"), outSel),
        h("div.sl", { style: "grid-template-columns:120px 1fr 44px;margin-top:6px" }, h("span.dim", "Strength"), st, stV),
        h("p.dim.small", "Lower keeps more of your own voice: 85 to 90% removes fans and keyboards without the muffled sound."),
        h("div.rule"),
        h("div.sl", { style: "grid-template-columns:120px 1fr" }, h("span.dim", "Raw"), mRaw.el),
        h("div.sl", { style: "grid-template-columns:120px 1fr" }, h("span.dim", "Clean"), mClean.el),
        h("div.sl", { style: "grid-template-columns:120px 1fr" }, h("span.dim", "Voice"), mVoice.el),
        h("div.row", { style: "border:0;padding:8px 0 0" }, h("div.t", h("b", "Listen to the result"), h("span", "Through your default speakers; use headphones")), listen),
        howto, cleanErr);

      /* ---- speakers ---- */
      const spkSel = select("Speaker to test");
      let tctx = null;
      async function tone(pan, sweep) {
        try {
          if (!tctx) tctx = new AudioContext();
          if (spkSel.value) await tctx.setSinkId(spkSel.value).catch(() => {});
          const o = tctx.createOscillator(), g = tctx.createGain(), p = tctx.createStereoPanner();
          const t = tctx.currentTime, len = sweep ? 6 : 1.2;
          o.frequency.setValueAtTime(sweep ? 30 : 440, t);
          if (sweep) o.frequency.exponentialRampToValueAtTime(16000, t + len);
          g.gain.setValueAtTime(0, t);
          g.gain.linearRampToValueAtTime(0.25, t + 0.05);
          g.gain.setValueAtTime(0.25, t + len - 0.1);
          g.gain.linearRampToValueAtTime(0, t + len);
          p.pan.value = pan;
          o.connect(g).connect(p).connect(tctx.destination);
          o.start(t);
          o.stop(t + len);
        } catch (e) {
          N.err("Couldn't play the test tone.", e);
        }
      }
      const spk = h("section.panel.c5", { "aria-label": "Speakers" }, h("div.hd", h("h2", "Speakers")), spkSel,
        h("div", { style: "display:flex;gap:8px;flex-wrap:wrap;margin-top:10px" },
          h("button.btn.sm", { type: "button", onclick: () => tone(-1) }, "Left"), h("button.btn.sm", { type: "button", onclick: () => tone(1) }, "Right"),
          h("button.btn.sm", { type: "button", onclick: () => tone(0) }, "Both"), h("button.btn.sm", { type: "button", onclick: () => tone(0, true) }, "Sweep 30 Hz–16 kHz")),
        h("p.dim.small", { style: "margin-top:8px" }, "Left and right should come from their own side. In the sweep, a rattle or a sudden drop marks a weak speaker; laptop speakers fade out below about 150 Hz."));

      /* ---- mic test ---- */
      const micSel = select("Microphone to test");
      const mMic = meter();
      const micInfo = h("div.stat3", { style: "margin-top:10px" }, h("div.s", h("div.l", "Level"), h("div.big", "—")), h("div.s", h("div.l", "Noise floor"), h("div.big", "—")), h("div.s", h("div.l", "Clipping"), h("div.big", "—")));
      const recBtn = h("button.btn.sm", { type: "button", onclick: record }, N.icon("play", 12), "Record 5 s and play back");
      let mctx = null, man = null, mstream = null, floor = [], clipped = 0, peakHold = 0;
      async function openMic() {
        closeMic();
        try {
          mstream = await navigator.mediaDevices.getUserMedia({ audio: { deviceId: micSel.value ? { exact: micSel.value } : undefined, echoCancellation: false, noiseSuppression: false, autoGainControl: false } });
          mctx = new AudioContext();
          man = mctx.createAnalyser();
          man.fftSize = 2048;
          mctx.createMediaStreamSource(mstream).connect(man);
          floor = [];
          clipped = 0;
        } catch (e) {
          N.err("Couldn't open the microphone.", e);
        }
      }
      function closeMic() {
        if (mstream) mstream.getTracks().forEach((t) => t.stop());
        if (mctx) mctx.close().catch(() => {});
        mstream = mctx = man = null;
      }
      async function record() {
        if (!mstream) await openMic();
        if (!mstream) return;
        recBtn.disabled = true;
        recBtn.replaceChildren("Recording… speak now");
        const rec = new MediaRecorder(mstream), parts = [];
        rec.ondataavailable = (e) => parts.push(e.data);
        rec.onstop = () => {
          const a = new Audio(URL.createObjectURL(new Blob(parts, { type: rec.mimeType })));
          a.play();
          recBtn.replaceChildren("Playing back…");
          a.onended = () => {
            recBtn.disabled = false;
            recBtn.replaceChildren(N.icon("play", 12), "Record again");
          };
        };
        rec.start();
        setTimeout(() => rec.state === "recording" && rec.stop(), 5000);
      }
      micSel.onchange = openMic;
      const mic = h("section.panel." + (N.isLinux ? "c6" : "c7"), { "aria-label": "Microphone test" }, h("div.hd", h("h2", "Microphone test"), h("div.grow"), recBtn), micSel,
        h("div", { style: "margin-top:12px" }, mMic.el), micInfo,
        h("p.dim.small", { style: "margin-top:8px" }, N.isLinux ? "The raw signal, with OS processing off. Stay quiet for a few seconds to read the noise floor; below −60 dB is a quiet room." : "The raw signal, with Windows' own processing off. Stay quiet for a few seconds to read the noise floor; below −60 dB is a quiet room."));

      /* ---- DTS (Windows only) ---- */
      const dtsBody = h("div", h("span.sk", { style: "width:100%;height:90px" }));
      const dts = !N.isLinux && h("section.panel.c5", { "aria-label": "DTS:X Ultra" }, h("div.hd", h("h2", "DTS:X Ultra")), dtsBody);

      /* ---- devices ---- */
      const devBody = h("div", h("span.sk", { style: "width:100%;height:80px" }));
      const devP = h("section.panel." + (N.isLinux ? "c6" : "c12"), { "aria-label": "Audio devices" }, h("div.hd", h("h2", "Audio devices"), h("span.sub", N.isLinux ? "as PipeWire / ALSA sees them" : "as Windows sees them")), devBody);

      root.append(N.page("Audio"), N.isLinux ? h("div.grid", clean, spk, mic, devP) : h("div.grid", clean, dts, mic, spk, devP));

      async function unlock() {
        try {
          await D.unlock();
          await loadDevices();
        } catch (e) {
          N.err(N.isLinux ? "Couldn't access the microphone." : "Windows didn't allow the microphone.", e);
        }
      }
      async function loadDevices() {
        devs = await D.devices();
        const named = devs.inputs.some((d) => d.label);
        unlockBtn.hidden = named;
        const realMics = devs.inputs.filter((d) => !/VB-Audio|CABLE|Stereo Mix/i.test(d.label));
        if (!D.cfg.output) {
          const c = D.pickCable(devs.outputs);
          if (c) D.set({ output: c.deviceId });
        }
        fillSelect(inSel, realMics, D.cfg.input, "Default microphone");
        fillSelect(outSel, devs.outputs, D.cfg.output, "Choose a virtual cable");
        fillSelect(spkSel, devs.outputs, "", "Default speakers");
        fillSelect(micSel, devs.inputs, "", "Default microphone");
        paintClean();
        if (named && !mstream) openMic();
      }
      function paintClean() {
        sw.set(D.running);
        cleanErr.textContent = D.err;
        const out = devs.outputs.find((d) => d.deviceId === D.cfg.output);
        const driver = out && (out.label.match(/\(([^)]+)\)\s*$/) || [])[1];
        const partner = driver && devs.inputs.find((d) => d.label.includes("(" + driver + ")"));
        howto.textContent = !out
          ? (N.isLinux ? "Pick a PipeWire virtual sink to route clean audio to other apps, or test locally with “Listen to the result”." : "Needs a virtual cable to carry the clean voice to other apps. VB-Audio Virtual Cable is free.")
          : `${D.running ? "Running." : "Off."} In Discord, OBS or a game, choose “${partner ? partner.label : "the cable's output"}” as the microphone.`;
      }

      function paintDTS(a) {
        if (N.isLinux) return;
        const d = a.dts;
        const row = (name, ok, detail) => h("div.check", h("span.dot." + (ok ? "ok" : "fail")), h("div", h("div", name), detail && h("div.d", detail)), h("span.s", ok ? "OK" : "Missing"));
        const verdict = d.active
          ? "DTS is running on the speakers."
          : d.dsp_status === "fail"
          ? "Off because Intel Smart Sound's DSP fails to start. The DTS:X Ultra extension that holds this laptop's license only binds to the audio chip while that DSP runs, and the built-in microphone array goes through it too."
          : "The DTS components aren't installed on the audio chip.";
        dtsBody.replaceChildren(
          row("DTS:X Ultra app", d.app_installed),
          row("Intel Smart Sound DSP", d.dsp_status === "ok", d.dsp_status === "ok" ? "" : "OED driver in error (code 10)"),
          row("Audio chip on the DSP", d.on_dsp, d.codec ? d.codec.split("\\")[0] + " bus" : ""),
          row("DTS components", d.components > 0, d.components ? d.components + " installed" : "none bound"),
          h("p.lead", { style: "margin-top:10px" }, verdict),
          h("div", { style: "display:flex;gap:8px;margin-top:10px;flex-wrap:wrap" },
            !d.active && h("button.btn.sm.primary", { type: "button", onclick: restore }, d.dsp_status === "ok" ? "Restore DTS:X Ultra" : "Fix the mic and DTS:X Ultra"),
            d.app_installed && h("button.btn.sm", { type: "button", onclick: () => N.api.openDTS(d.app_id).catch((e) => N.err("Couldn't open DTS:X Ultra.", e)) }, "Open DTS:X Ultra")),
          !d.active && h("p.dim.small", { style: "margin-top:8px" }, "This downloads Acer's own Intel Smart Sound and DTS packages for the ANV15-51, checks they are signed by Microsoft, and installs them. Windows asks for permission first; restart afterwards."));
      }
      async function restore() {
        if (!(await N.confirm({ title: "Fix the built-in mic and DTS:X Ultra?", body: "This puts Acer's Intel Smart Sound drivers back (the built-in mic runs on them) and installs Acer's DTS package. Sound may cut out for a moment. Restart Windows when it finishes.", ok: "Install" }))) return;
        try {
          await N.api.restoreAudio();
          N.toast("Installing in the window that opened. Restart when it says Done.", "ok", 8000);
        } catch (e) {
          N.err("Couldn't start the restore.", e);
        }
      }
      function paintDevices(a) {
        const caps = a.endpoints.filter((e) => e.kind === "capture"), rend = a.endpoints.filter((e) => e.kind === "render");
        const builtIn = caps.some((e) => /Realtek|Microphone Array|Intel/i.test(e.name));
        const col = (title, list) => h("div", h("div.vgrp", { style: "border:0" }, title), ...list.map((e) => h("div.check", h("span.dot." + e.status), h("div", e.name), h("span.s", e.status === "ok" ? "Working" : "Off"))));
        devBody.replaceChildren(
          !N.isLinux && !builtIn && h("div.note", { style: "margin-bottom:10px" }, h("b", "No built-in microphone. "), "The laptop's mic array is a digital mic on Intel Smart Sound's DSP, and that DSP's driver fails to start (code 10), so Windows never creates the mic. That is a driver fault, not proof of a dead mic. “Fix the mic and DTS:X Ultra” installs Acer's matching drivers; if the mic is still missing after the restart, the mic or its ribbon cable is the next suspect."),
          h("div.split", col("Playback", rend), col("Recording", caps)),
          h("p.dim.small", { style: "margin-top:8px" }, N.isLinux ? "The clean mic above runs locally on the CPU via RNNoise at about 1% of one core." : a.broadcast ? "NVIDIA Broadcast is installed: it removes noise on the RTX GPU's Tensor cores." : "For noise removal on the GPU, NVIDIA Broadcast runs on the RTX 4050's Tensor cores. The clean mic above runs on the CPU at about 1% of one core."));
      }

      function loop() {
        if (dead) return;
        if (D.running) {
          mRaw.set(D.level(D.rawTap));
          mClean.set(D.level(D.cleanTap));
          mVoice.set(D.vad);
        } else (mRaw.set(0), mClean.set(0), mVoice.set(0));
        if (man) {
          const b = new Float32Array(man.fftSize);
          man.getFloatTimeDomainData(b);
          let s = 0, pk = 0;
          for (const v of b) (s += v * v), (pk = Math.max(pk, Math.abs(v)));
          const db = 10 * Math.log10(s / b.length + 1e-12);
          floor.push(db);
          if (floor.length > 300) floor.shift();
          if (pk > 0.99) clipped++;
          peakHold = Math.max(pk, peakHold * 0.97);
          mMic.set(Math.max(0, (db + 70) / 70), Math.max(0, (20 * Math.log10(peakHold + 1e-9) + 70) / 70));
          const [lv, nf, cl] = micInfo.querySelectorAll(".big");
          lv.replaceChildren(N.int(db), h("small", " dB"));
          const sorted = floor.slice().sort((x, y) => x - y);
          nf.replaceChildren(N.int(sorted[Math.floor(sorted.length * 0.1)] || db), h("small", " dB"));
          cl.textContent = clipped ? clipped + " times" : "none";
        }
        raf = requestAnimationFrame(loop);
      }

      N.api.audio().then((a) => {
        if (dead) return;
        status = a;
        paintDTS(a);
        paintDevices(a);
      }, (e) => (dtsBody.replaceChildren(h("p.empty", "Couldn't read the audio setup. " + (e.message || ""))), devBody.replaceChildren()));
      loadDevices().catch(() => (unlockBtn.hidden = false));
      const off = D.on(paintClean);
      loop();
      return { destroy: () => ((dead = true), cancelAnimationFrame(raf), closeMic(), tctx && tctx.close(), off()) };
    },
  };
})();
