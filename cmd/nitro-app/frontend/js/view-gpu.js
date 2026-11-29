/* GPU: state, power, clocks, memory, throttling, processes, graphics mode. */
(function () {
  const N = window.N, h = N.h;

  N.views.gpu = {
    title: "GPU",
    sub: "The dedicated graphics card.",
    mount(root) {
      let g = null;
      let dead = false;
      let pendingMode = null;
      const sk = (w) => h("span.sk", { style: `width:${w}px;height:1em` });

      /* --- header card --- */
      const name = h("div.gpu-name", sk(220));
      const sub = h("div.sub", sk(140));
      const state = h("span.pill", h("span.dot"), h("span.st", "—"));
      const stat = (label, unit) => {
        const v = h("span.num", sk(50));
        return { v, el: h("div.stat", h("div.val.md", v, unit && h("span.unit", unit)), h("div.sub", label)) };
      };
      const sTemp = stat("Temperature", "°C"), sUtil = stat("Utilisation", "%"), sP = stat("P-state"), sCore = stat("Core clock", "MHz"), sMem = stat("Memory clock", "MHz");
      const head = h("section.card.gpu-head", { "aria-label": "GPU status" }, h("div.gpu-id", h("div", name, sub), state), h("div.stats", sTemp.el, sUtil.el, sCore.el, sMem.el, sP.el));

      /* --- power --- */
      const drawV = h("span.val.num", sk(60));
      const limitV = h("span.num", "—");
      const pbar = h("div.bar.tall", h("i"), h("b"));
      let limitDraft = null;
      const lim = N.slider(0, 100, 1, 0, (v) => { limitDraft = v; limitV.textContent = v + " W"; markLimit(v); }, async (v) => {
        try {
          await N.api.setGPUPowerLimit(v);
          N.toast(`Power limit set to ${v} W`, "ok");
        } catch (e) {
          N.err("Couldn't set the power limit.", e);
          limitDraft = null;
          paint();
        }
        limitDraft = null;
      });
      lim.setAttribute("aria-label", "Power limit");
      const limRange = h("div.slider-row.dim", h("span.num", "—"), h("span.num", "—"));
      const power = h("section.card", { "aria-label": "Power" },
        h("div.card-head", h("h2", "Power")),
        h("div.m-val", drawV, h("span.unit", "W"), h("span.sub.of", " drawn")),
        pbar,
        h("div.slider-row", h("span.sub", "Power limit"), limitV),
        lim, limRange);
      function markLimit(v) {
        if (!g) return;
        pbar.lastChild.style.left = (v / (g.max_limit_w || 1)) * 100 + "%";
      }

      /* --- clocks --- */
      const cMin = h("input.field", { type: "number", min: "0", step: "15", placeholder: "Min", "aria-label": "Minimum clock in MHz", inputmode: "numeric" });
      const cMax = h("input.field", { type: "number", min: "0", step: "15", placeholder: "Max", "aria-label": "Maximum clock in MHz", inputmode: "numeric" });
      const cErr = h("div.err", { role: "alert" });
      const lock = h("button.btn.primary", { type: "button", onclick: doLock }, "Lock");
      const reset = h("button.btn", { type: "button", onclick: doReset }, "Reset");
      async function doLock() {
        const a = Number(cMin.value), b = Number(cMax.value);
        if (!cMin.value || !cMax.value || !(a >= 0) || !(b > 0)) return (cErr.textContent = "Enter a minimum and a maximum in MHz.");
        if (a >= b) return (cErr.textContent = "The minimum has to be lower than the maximum.");
        cErr.textContent = "";
        try {
          await N.api.lockGPUClocks(a, b);
          N.toast(`Clocks locked at ${N.int(a)}–${N.int(b)} MHz`, "ok");
        } catch (e) {
          N.err("Couldn't lock the clocks.", e);
        }
      }
      async function doReset() {
        try {
          await N.api.resetGPUClocks();
          cMin.value = cMax.value = "";
          cErr.textContent = "";
          N.toast("Clocks back to normal", "ok");
        } catch (e) {
          N.err("Couldn't reset the clocks.", e);
        }
      }
      [cMin, cMax].forEach((i) => i.addEventListener("input", () => (cErr.textContent = "")));
      const clocks = h("section.card", { "aria-label": "Clocks" },
        h("div.card-head", h("h2", "Clock lock")),
        h("p.sub.lead", "Hold the core clock inside a range. Reset hands control back to the driver."),
        h("div.pair", h("div", h("label.lbl", "Min (MHz)"), cMin), h("div", h("label.lbl", "Max (MHz)"), cMax)),
        cErr,
        h("div.btns", lock, reset));

      /* --- memory + throttling --- */
      const vramV = h("span.val.num", sk(70));
      const vbar = h("div.bar.tall", h("i"));
      const vtxt = h("div.sub.num", " ");
      const thr = h("div.chips");
      const mem = h("section.card", { "aria-label": "Memory" },
        h("div.card-head", h("h2", "Video memory")),
        h("div.m-val", vramV),
        vbar, vtxt,
        h("div.hr"),
        h("div.card-head", h("h2", "Throttling")),
        thr);

      /* --- processes --- */
      const procBody = h("div.procs");
      const procs = h("section.card", { "aria-label": "Processes" }, h("div.card-head", h("h2", "Using the dGPU")), procBody);
      async function kill(p) {
        const ok = await N.confirm({ title: `End ${p.name}?`, body: "It closes right away. Unsaved work in it is lost.", ok: "End process", danger: true });
        if (!ok) return;
        try {
          await N.api.killGPUProcess(p.pid);
          N.toast(`Ended ${p.name}`, "ok");
          refresh();
        } catch (e) {
          N.err(`Couldn't end ${p.name}.`, e);
        }
      }

      /* --- graphics mode --- */
      const modeNote = h("p.sub.lead", " ");
      const modeSeg = N.seg([{ value: "hybrid", label: "Hybrid" }, { value: "discrete", label: "Discrete" }], null, async (v) => {
        if (!g || v === (pendingMode || g.gpu_mode)) return;
        const ok = await N.confirm({
          title: `Switch to ${v} graphics?`,
          body: "This needs a restart. Nothing changes until you reboot.",
          ok: "Switch mode",
        });
        if (!ok) return;
        try {
          await N.api.setGPUMode(v);
          pendingMode = v;
          paintMode();
          N.toast("Restart to finish switching to " + v + ".", "ok", 5000);
        } catch (e) {
          N.err("Couldn't switch the graphics mode.", e);
        }
      }, { label: "Graphics mode" });
      function paintMode() {
        if (!g) return;
        if (!g.gpu_mode) {
          modeSeg.set(null);
          modeNote.textContent = "This model doesn't expose a graphics mode switch.";
          return;
        }
        modeSeg.set(pendingMode || g.gpu_mode);
        modeNote.textContent = pendingMode && pendingMode !== g.gpu_mode
          ? `Restart to switch to ${pendingMode}. Right now it's ${g.gpu_mode}.`
          : g.gpu_mode === "hybrid" ? "The dGPU sleeps until an app needs it. Best for battery." : "The dGPU drives the display all the time. Fastest, uses more power.";
      }
      const gmode = h("section.card", { "aria-label": "Graphics mode" },
        h("div.card-head", h("h2", "Graphics mode")),
        h("div.gm", modeSeg.el, modeNote));

      const page = h("div.gpu", head, h("div.grid.two", power, clocks), h("div.grid.two.b", mem, procs), gmode);
      root.append(page);

      function paint() {
        if (!g) return;
        const awake = g.awake;
        page.classList.toggle("asleep", !awake);
        name.textContent = g.name || "GPU";
        sub.textContent = g.driver ? "Driver " + g.driver : "";
        state.querySelector(".dot").className = "dot " + (awake ? "ok" : "");
        state.querySelector(".st").textContent = awake ? "Awake" : "Asleep";
        const show = (el, v, f, unit) => {
          if (!awake) return (el.v.textContent = "—");
          N.num(el.v, v, f);
        };
        show(sTemp, g.temp_c, N.f1);
        show(sUtil, g.util_pct, N.int);
        show(sCore, g.core_mhz, N.int);
        show(sMem, g.mem_mhz, N.int);
        sP.v.textContent = awake ? g.pstate || "—" : "—";
        if (awake) N.num(drawV, g.power_w, N.f1); else drawV.textContent = "—";
        pbar.firstChild.style.transform = `scaleX(${awake ? Math.min(1, g.power_w / (g.max_limit_w || 1)) : 0})`;
        const lo = g.min_limit_w, hi = g.max_limit_w;
        lim.min = lo; lim.max = hi;
        if (limitDraft == null) {
          lim.value = g.power_limit_w;
          lim.style.setProperty("--p", ((g.power_limit_w - lo) / (hi - lo || 1)) * 100 + "%");
          limitV.textContent = N.int(g.power_limit_w) + " W";
          markLimit(g.power_limit_w);
        }
        limRange.firstChild.textContent = N.int(lo) + " W";
        limRange.lastChild.textContent = N.int(hi) + " W";
        lock.disabled = reset.disabled = cMin.disabled = cMax.disabled = !awake;
        lim.disabled = !awake || !(hi > lo);

        vramV.textContent = N.mb(g.vram_used_mb);
        vbar.firstChild.style.transform = `scaleX(${g.vram_total_mb ? Math.min(1, g.vram_used_mb / g.vram_total_mb) : 0})`;
        vtxt.textContent = `${N.mb(g.vram_used_mb)} of ${N.mb(g.vram_total_mb)}`;
        const reasons = g.throttle_reasons || [];
        thr.replaceChildren(...(reasons.length ? reasons.map((r) => h("span.chip", r)) : [h("span.sub", awake ? "Not throttled." : "Nothing to report while asleep.")]));

        const ps = g.processes || [];
        if (!ps.length) procBody.replaceChildren(h("p.empty", awake ? "Nothing is using the dGPU." : "Nothing is using the dGPU. That's why it's asleep."));
        else
          procBody.replaceChildren(
            ...ps.map((p) =>
              h("div.proc", h("div", h("div.pname", p.name), h("div.sub.num", `PID ${p.pid} · ${N.mb(p.vram_mb)}`)),
                h("button.btn.sm.danger", { type: "button", onclick: () => kill(p) }, "End"))
            )
          );
        paintMode();
      }

      let failed = false;
      async function refresh() {
        try {
          g = await N.api.gpu();
          failed = false;
          if (!dead) paint();
        } catch (e) {
          if (!failed) N.err("Couldn't read the GPU.", e);
          failed = true;
        }
      }
      refresh();
      const iv = setInterval(refresh, 2000);
      return { destroy() { dead = true; clearInterval(iv); } };
    },
  };
})();
