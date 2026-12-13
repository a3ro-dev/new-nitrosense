/* Display: what the panel is and runs at, a refresh-rate switch, a measured frame rate, and full-screen tests
   (dead pixels, motion, banding, backlight bleed). */
(function () {
  const N = window.N, h = N.h;

  /* Count frames the compositor actually shows: requestAnimationFrame ticks once per refresh. */
  function measure(ms) {
    return new Promise((resolve) => {
      const ts = [];
      const step = (t) => {
        ts.push(t);
        if (t - ts[0] < ms) requestAnimationFrame(step);
        else {
          const d = ts.slice(1).map((x, i) => x - ts[i]);
          const mean = d.reduce((a, b) => a + b, 0) / d.length;
          const sd = Math.sqrt(d.reduce((a, b) => a + (b - mean) ** 2, 0) / d.length);
          resolve({ fps: 1000 / mean, jitter: sd, late: d.filter((x) => x > mean * 1.5).length, frames: d.length });
        }
      };
      requestAnimationFrame(step);
    });
  }

  /* A full-window test surface. Click or the arrow keys step through it; Esc closes. */
  function fullTest(steps, render) {
    const el = h("div.fulltest", { tabindex: "0" });
    const hint = h("div.fullhint", "Click or press → for the next screen, Esc to close");
    el.append(hint);
    let i = 0, raf = 0;
    const draw = () => {
      cancelAnimationFrame(raf);
      el.replaceChildren(hint);
      render(el, steps[i], (fn) => (raf = requestAnimationFrame(fn)));
      hint.textContent = `${steps[i].name} · ${i + 1} of ${steps.length} · click or → for next, Esc to close`;
    };
    const close = () => {
      cancelAnimationFrame(raf);
      if (document.fullscreenElement) document.exitFullscreen().catch(() => {});
      el.remove();
    };
    el.addEventListener("click", () => ((i = (i + 1) % steps.length), draw()));
    el.addEventListener("keydown", (e) => {
      if (e.key === "Escape") close();
      if (e.key === "ArrowRight" || e.key === " ") (i = (i + 1) % steps.length), draw();
      if (e.key === "ArrowLeft") (i = (i - 1 + steps.length) % steps.length), draw();
    });
    document.addEventListener("fullscreenchange", function f() {
      if (!document.fullscreenElement && el.isConnected) (document.removeEventListener("fullscreenchange", f), close());
    });
    document.body.append(el);
    el.requestFullscreen && el.requestFullscreen().catch(() => {}); // the window itself still covers the app if this fails
    el.focus();
    draw();
  }

  const PIXELS = ["#000", "#fff", "#f00", "#0f0", "#00f", "#808080"].map((c, i) => ({ name: ["Black: look for lit dots", "White: look for dark dots", "Red", "Green", "Blue", "Grey: look for blotches"][i], c }));
  const BANDS = [
    { name: "Grey ramp: steps should be invisible", g: "linear-gradient(90deg,#000,#fff)" },
    { name: "Colour ramps", g: "linear-gradient(180deg,transparent,#000),linear-gradient(90deg,#f00,#ff0,#0f0,#0ff,#00f,#f0f,#f00)" },
    { name: "Dark ramp: shadow detail", g: "linear-gradient(90deg,#000,#262626)" },
  ];
  const BLEED = [{ name: "Black in a dark room: bright edges are backlight bleed", c: "#000" }, { name: "5% grey: clouding shows as patches", c: "#0d0d0d" }];

  N.views.display = {
    mount(root) {
      let dead = false, displays = [], panels = [];
      const body = h("div", h("span.sk", { style: "width:100%;height:150px" }));
      const scr = h("section.panel.c7", { "aria-label": "Screen" }, h("div.hd", h("h2", "Screen")), body);

      const hzBox = h("div", h("span.sk", { style: "width:200px;height:30px" }));
      const hzNote = h("p.dim.small", { style: "margin-top:8px" }, N.isLinux ? "Lower refresh rates save battery." : "Lower refresh rates save battery. Windows keeps the choice.");
      const rate = h("section.panel.c5", { "aria-label": "Refresh rate" }, h("div.hd", h("h2", "Refresh rate")), hzBox, hzNote);

      const mOut = h("div.stat3", h("div.s", h("div.l", "Measured"), h("div.big", "—")), h("div.s", h("div.l", "Frame-time jitter"), h("div.big", "—")), h("div.s", h("div.l", "Late frames"), h("div.big", "—")));
      const mNote = h("p.dim.small", { style: "margin-top:8px" }, "Counts the frames this window is shown for 3 seconds. Keep the mouse still while it runs.");
      const mBtn = h("button.btn.sm", { type: "button", onclick: runMeasure }, N.icon("play", 12), "Measure");
      const meas = h("section.panel.c6", { "aria-label": "Frame rate" }, h("div.hd", h("h2", "Frame rate check"), h("div.grow"), mBtn), mOut, mNote);

      const tests = h("section.panel.c6", { "aria-label": "Screen tests" }, h("div.hd", h("h2", "Screen tests"), h("span.sub", "full screen")),
        h("div.row", h("div.t", h("b", "Dead and stuck pixels"), h("span", "Solid colours, one after another")), h("button.btn.sm", { type: "button", onclick: () => fullTest(PIXELS, (el, st) => (el.style.background = st.c)) }, "Start")),
        h("div.row", h("div.t", h("b", "Motion clarity"), h("span", "Bars moving at your refresh rate; ghosting shows as trails")), h("button.btn.sm", { type: "button", onclick: motionTest }, "Start")),
        h("div.row", h("div.t", h("b", "Banding"), h("span", "Smooth ramps that should show no steps")), h("button.btn.sm", { type: "button", onclick: () => fullTest(BANDS, (el, st) => (el.style.background = st.g)) }, "Start")),
        h("div.row", h("div.t", h("b", "Backlight bleed"), h("span", "Dark screens; best in a dark room")), h("button.btn.sm", { type: "button", onclick: () => fullTest(BLEED, (el, st) => (el.style.background = st.c)) }, "Start")));

      const modesBody = h("div");
      const modes = h("section.panel.c12", { "aria-label": "All modes" }, h("div.hd", h("h2", "Every mode the driver offers")), modesBody);

      root.append(N.page("Display"), h("div.grid", scr, rate, meas, tests, modes));

      function motionTest() {
        const steps = [{ name: "Moving bars", speed: 960 }, { name: "Slow bars", speed: 480 }, { name: "Fast bars", speed: 1920 }];
        fullTest(steps, (el, st, loop) => {
          el.style.background = "#111";
          const bars = [0.25, 0.5, 0.75].map((y) => h("div.mbar", { style: `top:${y * 100}%` }, h("span")));
          const fps = h("div.mfps");
          el.append(...bars, fps);
          let last = performance.now(), x = 0, n = 0, t0 = last;
          const go = (t) => {
            x = (x + (st.speed * (t - last)) / 1000) % (el.clientWidth + 120);
            last = t;
            n++;
            if (t - t0 > 500) (fps.textContent = `${Math.round((n * 1000) / (t - t0))} fps · ${st.speed} px/s`), (n = 0), (t0 = t);
            bars.forEach((b) => (b.style.transform = `translateX(${x - 120}px)`));
            loop(go);
          };
          loop(go);
        });
      }

      async function runMeasure() {
        mBtn.disabled = true;
        mBtn.replaceChildren("Measuring…");
        const r = await measure(3000);
        if (dead) return;
        const d = displays.find((x) => x.primary) || displays[0];
        const [m, j, l] = mOut.querySelectorAll(".big");
        m.replaceChildren(N.f1(r.fps), h("small", " fps"));
        j.replaceChildren(N.f1(r.jitter), h("small", " ms"));
        l.replaceChildren(N.int(r.late), h("small", ` of ${r.frames}`));
        const hz = d && d.current.hz;
        mNote.textContent = !hz ? "" : Math.abs(r.fps - hz) <= hz * 0.03
          ? `Matches the ${hz} Hz mode: every refresh reached the screen.`
          : r.fps < hz * 0.97 ? `Below the ${hz} Hz mode. Something is dropping frames (a busy GPU, a battery saver cap, or the window on another screen).` : `Above ${hz} Hz, which usually means variable refresh is on.`;
        mBtn.disabled = false;
        mBtn.replaceChildren(N.icon("play", 12), "Measure again");
      }

      function paint() {
        const d = displays.find((x) => x.primary) || displays[0];
        if (!d) return;
        const p = panels[0] || {};
        const diag = p.width_cm ? Math.sqrt(p.width_cm ** 2 + p.height_cm ** 2) / 2.54 : 0;
        const rows = [
          ["Panel", [p.name, p.year && `made ${p.year}`].filter(Boolean).join(", ")],
          ["Size", p.width_cm ? `${p.width_cm} × ${p.height_cm} cm, about ${N.f1(diag)} in (EDID rounds to whole centimetres)` : ""],
          ["Resolution", `${d.current.w} × ${d.current.h} at ${d.current.hz} Hz, ${d.bits}-bit colour`],
          ["Fastest", `${d.max_hz} Hz`],
          ["Connected by", p.connection === "internal" ? "Internal (eDP)" : p.connection],
          ["Driven by", d.adapter],
          ["Brightness", p.brightness >= 0 ? p.brightness + "%" : N.isLinux ? "not adjustable" : "not adjustable from Windows"],
          ["Other screens", displays.length > 1 ? displays.filter((x) => x !== d).map((x) => `${x.monitor} ${x.current.w}×${x.current.h} @ ${x.current.hz} Hz`).join("; ") : "none"],
        ];
        body.replaceChildren(N.specList(rows));
        const hzs = [...new Set(d.modes.filter((m) => m.w === d.current.w && m.h === d.current.h).map((m) => m.hz))].sort((a, b) => b - a);
        const seg = N.seg(hzs.map((x) => ({ value: String(x), label: x + " Hz" })), String(d.current.hz), async (v) => {
          seg.set(v);
          try {
            await N.api.setRefreshRate(d.device, +v);
            d.current.hz = +v;
            N.toast(`${v} Hz`, "ok");
            paint();
          } catch (e) {
            seg.set(String(d.current.hz));
            N.err("Couldn't change the refresh rate.", e);
          }
        }, { label: "Refresh rate" });
        hzBox.replaceChildren(seg.el);
        const res = [...new Map(d.modes.map((m) => [m.w + "x" + m.h, m])).values()];
        modesBody.replaceChildren(h("div", { style: "display:grid;grid-template-columns:repeat(auto-fill,minmax(270px,1fr));gap:2px 24px" },
          res.map((r) => h("div.row", { style: "padding:6px 0" }, h("div.t", h("b", `${r.w} × ${r.h}`)), h("span.dim.small", d.modes.filter((m) => m.w === r.w && m.h === r.h).map((m) => m.hz).join(" · ") + " Hz")))));
      }

      Promise.all([N.api.displays(), N.api.panels().catch(() => [])]).then(([ds, ps]) => {
        if (dead) return;
        displays = ds || [];
        panels = ps || [];
        paint();
      }, (e) => body.replaceChildren(h("p.empty", "Couldn't read the displays. " + (e.message || ""))));
      return { destroy: () => (dead = true) };
    },
  };
})();
