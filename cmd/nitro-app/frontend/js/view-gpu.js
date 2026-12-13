/* GPU: is the dGPU awake, what keeps it awake, power over time, and the controls. */
(function () {
  const N = window.N, h = N.h, S = N.store;

  N.views.gpu = {
    mount(root) {
      let pendingMode = null;

      /* state */
      const name = h("div", { style: "font-weight:600;font-size:15px;letter-spacing:-0.01em" }, "Discrete GPU");
      const drv = h("div.dim.small");
      const pill = h("span.pill", h("span.dot.idle"), h("span", "—"));
      const cell = (label) => {
        const v = h("div.big", "—");
        return { v, el: h("div.s", h("div.l", label), v) };
      };
      const cT = cell("Temperature"), cU = cell("Utilisation"), cC = cell("Core clock"), cM = cell("Memory clock"), cP = cell("P-state"), cV = cell("Video memory");
      const vbar = h("i");
      const thr = h("div", { style: "display:flex;gap:6px;flex-wrap:wrap;margin-top:12px" });
      const stateP = h("section.panel", { "aria-label": "GPU state" },
        h("div.hd", h("h2", "Graphics card"), h("div.grow"), pill), name, drv, h("div.rule"),
        h("div.stat3", { style: "grid-template-columns:repeat(2,1fr);row-gap:14px" }, cT.el, cU.el, cC.el, cM.el, cP.el, cV.el),
        h("div.bar", { style: "margin-top:12px" }, vbar), thr);

      /* power chart */
      const sleptEl = h("span.sub");
      const pw = h("section.panel", { "aria-label": "Power" }, h("div.hd", h("h2", "Power draw"), sleptEl));
      const chartsBox = h("div", { style: "display:flex;flex-direction:column;flex:1" });
      const sleepNote = h("p.lead", { hidden: true });
      pw.append(sleepNote, chartsBox);
      const bands = (data) => {
        const out = [];
        let a = null;
        data.forEach((d) => {
          if (!d.awake && a == null) a = d.t;
          if (d.awake && a != null) (out.push({ t0: a, t1: d.t, label: "Asleep" }), (a = null));
        });
        if (a != null) out.push({ t0: a, t1: Date.now(), label: "Asleep" });
        return out;
      };
      N.Chart(chartsBox, {
        height: 190, unit: "W", data: () => S.gpu, fill: true, bands, empty: "Asleep",
        domain: () => [0, Math.ceil(((S.gpuStatus && (S.gpuStatus.power_limit_w || S.gpuStatus.max_limit_w)) || 115) / 10) * 10],
        series: [{ label: "Power", get: (s) => (s.awake ? s.power_w : null), fmt: (v) => N.f1(v) }],
      });
      chartsBox.append(h("div.hd", { style: "margin:14px 0 6px" }, h("h2", "Utilisation")));
      N.Chart(chartsBox, {
        height: 120, unit: "%", data: () => S.gpu, bands, empty: "Asleep", domain: [0, 100], ticks: [0, 50, 100],
        series: [{ label: "GPU", get: (s) => (s.awake ? s.util_pct : null) }],
        legend: false,
      });

      /* what keeps it awake */
      const procBody = h("div");
      const procs = h("section.panel", { "aria-label": "Processes" }, h("div.hd", h("h2", "What keeps it awake")), procBody);
      async function kill(p) {
        if (!(await N.confirm({ title: `End ${p.name}?`, body: "It closes right away. Unsaved work in it is lost.", ok: "End process", danger: true }))) return;
        try {
          await N.api.killGPUProcess(p.pid);
          N.toast(`Ended ${p.name}`, "ok");
        } catch (e) {
          N.err(`Couldn't end ${p.name}.`, e);
        }
      }

      /* controls */
      const limV = h("span.num", "—");
      const lim = N.slider(0, 100, 1, 0, (v) => (limV.textContent = v + " W"), async (v) => {
        try {
          await N.api.setGPUPowerLimit(v);
          N.toast(`Power limit set to ${v} W`, "ok");
        } catch (e) {
          N.err("Couldn't set the power limit.", e);
        }
      });
      lim.setAttribute("aria-label", "Power limit");
      const limR = h("div.row", { style: "border:0;padding:0" }, h("span.dim.small", "—"), h("div.grow", { style: "flex:1" }), h("span.dim.small", "—"));
      const cMin = h("input.field", { type: "number", min: "0", step: "15", placeholder: "Min MHz", "aria-label": "Minimum clock in MHz", inputmode: "numeric" });
      const cMax = h("input.field", { type: "number", min: "0", step: "15", placeholder: "Max MHz", "aria-label": "Maximum clock in MHz", inputmode: "numeric" });
      const cErr = h("div.small.crit", { role: "alert" });
      const lock = h("button.btn.sm", { type: "button", onclick: doLock }, "Lock");
      const unlock = h("button.btn.sm.ghost", { type: "button", onclick: doReset }, "Reset");
      async function doLock() {
        const a = Number(cMin.value), b = Number(cMax.value);
        if (!cMin.value || !cMax.value || !(a >= 0) || !(b > 0)) return (cErr.textContent = "Enter a minimum and a maximum in MHz.");
        if (a >= b) return (cErr.textContent = "The minimum has to be lower than the maximum.");
        cErr.textContent = "";
        try {
          await N.api.lockGPUClocks(a, b);
          N.toast(`Clocks locked at ${N.int(a)} to ${N.int(b)} MHz`, "ok");
        } catch (e) {
          N.err("Couldn't lock the clocks.", e);
        }
      }
      async function doReset() {
        try {
          await N.api.resetGPUClocks();
          cMin.value = cMax.value = cErr.textContent = "";
          N.toast("Clocks back to normal", "ok");
        } catch (e) {
          N.err("Couldn't reset the clocks.", e);
        }
      }
      const modeSeg = N.seg([{ value: "hybrid", label: "Hybrid" }, { value: "discrete", label: "Discrete" }], null, async (v) => {
        const g = S.gpuStatus;
        if (!g || v === (pendingMode || g.gpu_mode)) return;
        if (!(await N.confirm({ title: `Switch to ${v} graphics?`, body: "This needs a restart. Nothing changes until you reboot.", ok: "Switch" }))) return;
        try {
          await N.api.setGPUMode(v);
          pendingMode = v;
          paint();
          N.toast("Restart to finish switching to " + v + ".", "ok", 5000);
        } catch (e) {
          N.err("Couldn't switch the graphics mode.", e);
        }
      }, { label: "Graphics mode" });
      const modeNote = h("p.dim.small", { style: "margin-top:6px" });
      const modeBox = h("div", { hidden: true }, h("div.rule"), h("div.hd", h("h2", "Graphics mode")), modeSeg.el, modeNote);

      const ctlBody = h("div",
        h("div.hd", h("h2", "Power limit"), h("div.grow"), limV), lim, limR,
        h("div.rule"), h("div.hd", h("h2", "Clock lock"), h("span.sub", "Hold the core clock inside a range")),
        h("div.split", cMin, cMax), cErr, h("div", { style: "display:flex;gap:8px;margin-top:10px" }, lock, unlock));
      const ctlNote = h("p.lead", "Power limit and clock lock work while the dGPU is awake.");
      const ctl = h("section.panel", { "aria-label": "GPU controls" }, h("div.hd", h("h2", "Controls")), ctlNote, ctlBody, modeBox);
      [cMin, cMax].forEach((i) => i.addEventListener("input", () => (cErr.textContent = "")));

      /* architecture: the dGPU's SMs lit by its load, and the iGPU's EUs by Windows' engine counters */
      const dName = (S.gpuStatus && S.gpuStatus.name) || "NVIDIA GeForce RTX 4050 Laptop GPU";
      const dSpec = N.specFor("gpu", dName);
      const dArch = dSpec && N.archDGPU(dSpec);
      const dArchP = dSpec && h("section.panel.c12", { "aria-label": "dGPU architecture" },
        h("div.hd", h("h2", "dGPU architecture"), h("span.sub", dSpec.chip)), dArch.el,
        h("div.split", { style: "margin-top:12px" }, N.specList([["Each SM", dSpec.sm], ["Whole chip", dSpec.totals], ["Memory", dSpec.mem]]),
          N.specList([["Bus", dSpec.bus], ["Media", dSpec.media], ["Power (TGP)", dSpec.tgp]])),
        h("p.cap", "Schematic from the AD107's published layout; not a die shot, not to scale."));
      const iBody = h("div", h("span.sk", { style: "width:100%;height:140px" }));
      const iP = h("section.panel.c12", { "aria-label": "Integrated GPU" }, h("div.hd", h("h2", "Integrated GPU"), h("span.sub", "drives the built-in screen; the dGPU renders games and hands frames to it")), iBody);
      let iArch = null, iTimer = 0, dead = false;
      async function iSample() {
        if (dead || document.hidden) return;
        try {
          const list = await N.api.gpuLive();
          const ig = (list || []).find((g) => /Intel/i.test(g.name));
          if (!ig || dead) return;
          if (!iArch) {
            const sp = N.specFor("igpu", ig.name);
            if (!sp) return iBody.replaceChildren(h("p.lead", N.isLinux ? `${ig.name}: ${N.int(ig.util)}% active frequency.` : `${ig.name}: ${N.int(ig.util)}% busy${ig.shared_mb ? `, ${N.mb(ig.shared_mb)} of shared memory` : ""}.`));
            iArch = N.archIGPU(sp);
            iBody.replaceChildren(iArch.el, h("div.split", { style: "margin-top:12px" }, N.specList([["Name", sp.name], ["Clock", sp.clock], ["Outputs", sp.out]]), N.specList([["Media", sp.media], ["APIs", sp.api]])),
              h("p.cap", N.isLinux ? `${sp.active * sp.euPer} of ${sp.slices * sp.euPer} execution units are enabled on this model. Load is estimated from active GT frequency.` : `${sp.active * sp.euPer} of ${sp.slices * sp.euPer} execution units are enabled on this model. Load is Windows' per-engine counter, as in Task Manager.`));
          }
          iArch.update(ig);
        } catch (e) {
          if (!iArch) iBody.replaceChildren(h("p.empty", "Couldn't read the GPU counters. " + (e.message || "")));
        }
      }
      iSample();
      iTimer = setInterval(iSample, 2000);

      root.append(N.page("Graphics", N.rangeSeg()), h("div.grid", h("div.c4.stack", stateP, procs), h("div.c8.stack", pw, ctl), dArchP, iP));

      function paint() {
        const g = S.gpuStatus, last = S.gpu[S.gpu.length - 1];
        const awake = last ? last.awake : g ? g.awake : null;
        pill.lastChild.textContent = awake == null ? "Checking" : awake ? "Awake" : "Asleep";
        pill.firstChild.className = "dot " + (awake ? "ok" : "idle");
        if (g) {
          name.textContent = g.name || "GPU";
          drv.textContent = g.driver ? "Driver " + g.driver : "";
        }
        const live = awake && g && g.awake;
        const show = (c, v, f, unit) => c.v.replaceChildren(live && v != null ? [f(v), unit && h("small", " " + unit)] : "—");
        show(cT, g && g.temp_c, N.int, "°C");
        show(cU, g && g.util_pct, N.int, "%");
        show(cC, g && g.core_mhz, N.int, "MHz");
        show(cM, g && g.mem_mhz, N.int, "MHz");
        cP.v.textContent = live && g.pstate ? g.pstate : "—";
        cV.v.replaceChildren(live ? [N.mb(g.vram_used_mb), h("small", " of " + N.mb(g.vram_total_mb))] : "—");
        vbar.style.transform = `scaleX(${live && g.vram_total_mb ? Math.min(1, g.vram_used_mb / g.vram_total_mb) : 0})`;
        const reasons = (live && g.throttle_reasons) || [];
        thr.replaceChildren(...reasons.map((r) => h("span.chip", r.replace(/_/g, " "))));

        const data = S.window(S.gpu), n = data.length, slept = data.filter((d) => !d.awake).length;
        const span = S.range === 60000 ? "minute" : S.range === 300000 ? "5 minutes" : "30 minutes";
        const allAsleep = n > 3 && slept === n;
        chartsBox.hidden = allAsleep;
        sleepNote.hidden = !allAsleep;
        sleepNote.textContent = `The dGPU slept through the last ${span}, so it drew nothing. The chart comes back when it wakes.`;
        sleptEl.textContent = allAsleep ? "" : n > 3 ? `Asleep ${Math.round((slept / n) * 100)}% of the last ${S.range === 60000 ? "minute" : S.range === 300000 ? "5 minutes" : "30 minutes"}` : "";

        if (dArch) dArch.update(g, !!(awake && g && g.awake));
        const ps = (g && g.processes) || [];
        if (!awake) procBody.replaceChildren(h("p.lead", "The dGPU is asleep, so nothing is using it. That's the lowest-power state."));
        else if (!ps.length) procBody.replaceChildren(h("p.lead", "It's awake but no process shows up. Something may be using it for display or video."));
        else procBody.replaceChildren(...ps.map((p) => h("div.proc", h("div.t", h("b", p.name), h("div", `PID ${p.pid} · ${N.mb(p.vram_mb)}`)), h("button.btn.sm.danger", { type: "button", onclick: () => kill(p) }, "End"))));

        if (g) {
          const lo = g.min_limit_w || 0, hi = g.max_limit_w || 100;
          if (document.activeElement !== lim) {
            lim.min = lo; lim.max = hi;
            lim.set(g.power_limit_w || lo);
            limV.textContent = g.power_limit_w ? N.int(g.power_limit_w) + " W" : "—";
          }
          limR.firstChild.textContent = N.int(lo) + " W";
          limR.lastChild.textContent = N.int(hi) + " W";
          lim.disabled = !live || !(hi > lo);
          ctlBody.hidden = !live;
          ctlNote.hidden = !!live;
          [cMin, cMax, lock, unlock].forEach((e) => (e.disabled = !live));
          modeBox.hidden = !g.gpu_mode;
          if (g.gpu_mode) {
            modeSeg.set(pendingMode || g.gpu_mode);
            modeNote.textContent = pendingMode && pendingMode !== g.gpu_mode ? `Restart to switch to ${pendingMode}.` : g.gpu_mode === "hybrid" ? "The dGPU sleeps until an app needs it. Best for battery." : "The dGPU drives the display all the time. Fastest, uses more power.";
          }
        }
      }
      const off = S.on((w) => (w === "gpu" || w === "range") && paint());
      paint();
      return { destroy: () => { dead = true; clearInterval(iTimer); off(); } };
    },
  };
})();
