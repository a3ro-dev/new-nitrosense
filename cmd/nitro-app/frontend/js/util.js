/* Small helpers shared by every screen: DOM, formatting, motion loop, toasts, confirm. */
(function () {
  const N = (window.N = { views: {} });

  /* ---- DOM ---- */
  N.$ = (s, r) => (r || document).querySelector(s);
  N.h = function (sel, attrs, ...kids) {
    const parts = sel.split(".");
    const el = document.createElement(parts[0] || "div");
    if (parts.length > 1) el.className = parts.slice(1).join(" ");
    if (attrs && (attrs.nodeType || typeof attrs !== "object" || Array.isArray(attrs))) {
      kids.unshift(attrs);
      attrs = null;
    }
    for (const k in attrs || {}) {
      const v = attrs[k];
      if (v == null || v === false) continue;
      if (k.startsWith("on")) el.addEventListener(k.slice(2), v);
      else if (k === "class") el.className += (el.className ? " " : "") + v;
      else if (k === "text") el.textContent = v;
      else if (k === "html") el.innerHTML = v;
      else if (k === "value" || k === "disabled" || k === "hidden") el[k] = v;
      else el.setAttribute(k, v === true ? "" : v);
    }
    const add = (kid) => {
      if (kid == null || kid === false) return;
      if (Array.isArray(kid)) kid.forEach(add);
      else el.append(kid.nodeType ? kid : document.createTextNode(String(kid)));
    };
    kids.forEach(add);
    return el;
  };
  const h = N.h;

  /* ---- icons (24px grid, 1.6 stroke) ---- */
  const P = {
    overview: '<rect width="7" height="7" x="3" y="3" rx="1.5"/><rect width="7" height="7" x="14" y="3" rx="1.5"/><rect width="7" height="7" x="14" y="14" rx="1.5"/><rect width="7" height="7" x="3" y="14" rx="1.5"/>',
    fans: '<path d="M10.83 16.38a6.08 6.08 0 0 1-8.62-7l5.41 1.45a6.08 6.08 0 0 1 7-8.62l-1.45 5.41a6.08 6.08 0 0 1 8.62 7l-5.41-1.45a6.08 6.08 0 0 1-7 8.62Z"/><path d="M12 12v.01"/>',
    perf: '<path d="m12 14 4-4"/><path d="M3.34 19a10 10 0 1 1 17.32 0"/>',
    gpu: '<rect width="16" height="16" x="4" y="4" rx="2.5"/><rect width="6" height="6" x="9" y="9" rx="1"/><path d="M15 2v2M15 20v2M2 15h2M2 9h2M20 15h2M20 9h2M9 2v2M9 20v2"/>',
    system: '<path d="M20 16V7a2 2 0 0 0-2-2H6a2 2 0 0 0-2 2v9m16 0H4m16 0 1.28 2.55a1 1 0 0 1-.9 1.45H3.62a1 1 0 0 1-.9-1.45L4 16"/>',
    diag: '<path d="M22 12h-2.48a2 2 0 0 0-1.93 1.46l-2.35 8.36a.25.25 0 0 1-.48 0L9.24 2.18a.25.25 0 0 0-.48 0l-2.35 8.36A2 2 0 0 1 4.49 12H2"/>',
    settings: '<path d="M10 5H3M12 19H3M14 3v4M16 17v4M21 12h-9M21 19h-5M21 5h-7M8 10v4M8 12H3"/>',
    copy: '<rect width="13" height="13" x="9" y="9" rx="2"/><path d="M5 15c-1.1 0-2-.9-2-2V5c0-1.1.9-2 2-2h8c1.1 0 2 .9 2 2"/>',
    check: '<path d="M20 6 9 17l-5-5"/>',
    play: '<path d="M7 5.5v13a.5.5 0 0 0 .76.43l10.4-6.5a.5.5 0 0 0 0-.86L7.76 5.07A.5.5 0 0 0 7 5.5Z"/>',
    x: '<path d="M18 6 6 18M6 6l12 12"/>',
  };
  N.icon = (name, size) =>
    h("span.ic", {
      "aria-hidden": "true",
      html: `<svg viewBox="0 0 24 24" width="${size || 20}" height="${size || 20}" fill="none" stroke="currentColor" stroke-width="1.6" stroke-linecap="round" stroke-linejoin="round">${P[name]}</svg>`,
    });
  /* Monochrome Nitro N, same path as assets/icon.svg. */
  N.logo = () =>
    h("span", {
      "aria-hidden": "true",
      html: '<svg viewBox="0 0 12 32" fill="currentColor"><path transform="translate(-3897.146 -5247.461)" d="M3909.149,5270.442l-5.459,9.02-.075-14.569-2.679-4.46-.113,8.966-3.628-3.521-.049-18.415,8.612,12.524,3.3-8.789Z"/></svg>',
    });

  /* ---- formatting ---- */
  const nf = {};
  N.nf = (d) => nf[d] || (nf[d] = new Intl.NumberFormat("en-US", { minimumFractionDigits: d, maximumFractionDigits: d }));
  N.fmt = (d) => (v) => N.nf(d).format(v);
  N.int = N.fmt(0);
  N.f1 = N.fmt(1);
  N.cap = (s) => (s ? s[0].toUpperCase() + s.slice(1) : s);
  N.mmss = (sec) => {
    sec = Math.max(0, Math.round(sec));
    return sec === 0 ? "now" : "−" + Math.floor(sec / 60) + ":" + String(sec % 60).padStart(2, "0");
  };
  N.mb = (mb) => (mb >= 1024 ? N.nf(1).format(mb / 1024) + " GB" : N.int(mb) + " MB");

  /* ---- reduced motion ---- */
  const rm = window.matchMedia("(prefers-reduced-motion: reduce)");
  N.reduced = rm.matches;
  rm.addEventListener("change", (e) => (N.reduced = e.matches));

  /* ---- one animation loop for charts, the core visual and number tweens ---- */
  const subs = new Set();
  let running = false;
  let last = 0;
  function frame(ts) {
    const dt = Math.min(0.1, (ts - last) / 1000 || 0);
    last = ts;
    subs.forEach((fn) => {
      if (fn(dt, ts) === false) subs.delete(fn);
    });
    if (subs.size) requestAnimationFrame(frame);
    else running = false;
  }
  N.raf = {
    add(fn) {
      subs.add(fn);
      if (!running) {
        running = true;
        last = performance.now();
        requestAnimationFrame(frame);
      }
    },
    del(fn) {
      subs.delete(fn);
    },
  };

  /* Tween a live number toward v. Skips the animation under reduced motion. */
  N.num = function (el, v, fmt) {
    if (v == null || Number.isNaN(v)) {
      el.textContent = "—";
      el._v = null;
      return;
    }
    el._fmt = fmt;
    el._to = v;
    if (el._v == null || N.reduced) {
      el._v = v;
      el.textContent = fmt(v);
      return;
    }
    if (el._tw) return;
    el._tw = (dt) => {
      const d = el._to - el._v;
      if (Math.abs(d) < Math.abs(el._to) * 0.0004 + 1e-6) {
        el._v = el._to;
        el.textContent = el._fmt(el._v);
        el._tw = null;
        return false;
      }
      el._v += d * (1 - Math.exp(-dt * 12));
      el.textContent = el._fmt(el._v);
    };
    N.raf.add(el._tw);
  };

  /* ---- toasts ---- */
  N.toast = function (msg, type, ms) {
    const box = N.$("#toasts");
    const t = h("div.toast", { role: type === "err" ? "alert" : "status" }, h("span.dot." + (type === "err" ? "fail" : type === "ok" ? "ok" : ""), {}), h("span", msg));
    box.append(t);
    while (box.children.length > 4) box.firstChild.remove();
    const close = () => {
      if (t.classList.contains("out")) return;
      t.classList.add("out");
      setTimeout(() => t.remove(), 200);
    };
    t.addEventListener("click", close);
    setTimeout(close, ms || (type === "err" ? 6000 : 3000));
  };
  N.err = (what, e) => N.toast(what + (e ? " " + (e.message || e) : ""), "err");

  /* ---- confirm ---- */
  N.confirm = function ({ title, body, ok, danger }) {
    return new Promise((resolve) => {
      const d = h("dialog.dlg", { "aria-labelledby": "dlg-t" });
      const done = (v) => {
        d.classList.remove("in");
        setTimeout(() => {
          d.close();
          d.remove();
          resolve(v);
        }, N.reduced ? 0 : 160);
      };
      const cancel = h("button.btn", { onclick: () => done(false) }, "Cancel");
      const yes = h("button.btn" + (danger ? ".danger.solid" : ".primary"), { onclick: () => done(true) }, ok || "Confirm");
      d.append(h("h3", { id: "dlg-t" }, title), h("p", body), h("div.acts", cancel, yes));
      d.addEventListener("cancel", (e) => {
        e.preventDefault();
        done(false);
      });
      document.body.append(d);
      d.showModal();
      requestAnimationFrame(() => d.classList.add("in"));
      (danger ? cancel : yes).focus();
    });
  };

  /* ---- segmented control (radiogroup with a sliding thumb) ---- */
  N.seg = function (items, value, onPick, opts) {
    opts = opts || {};
    const root = h("div.seg" + (opts.block ? ".block" : ""), { role: "radiogroup", "aria-label": opts.label || "" });
    const thumb = h("span.thumb");
    root.append(thumb);
    const btns = items.map((it) => {
      const b = h("button", { type: "button", role: "radio", "data-v": it.value, onclick: () => onPick(it.value) }, it.label);
      root.append(b);
      return b;
    });
    const api = {
      el: root,
      set(v) {
        value = v;
        let on = null;
        btns.forEach((b) => {
          const sel = b.dataset.v === v;
          b.setAttribute("aria-checked", sel);
          b.tabIndex = sel || (!v && b === btns[0]) ? 0 : -1;
          if (sel) on = b;
        });
        thumb.style.opacity = on ? 1 : 0;
        if (on) {
          const place = () => {
            thumb.style.width = on.offsetWidth + "px";
            thumb.style.transform = `translateX(${on.offsetLeft}px)`;
          };
          if (on.offsetWidth) place();
          else requestAnimationFrame(place);
        }
      },
      busy(b) {
        root.setAttribute("aria-busy", b);
      },
    };
    root.addEventListener("keydown", (e) => {
      const i = btns.findIndex((b) => b.dataset.v === value);
      const dir = e.key === "ArrowRight" || e.key === "ArrowDown" ? 1 : e.key === "ArrowLeft" || e.key === "ArrowUp" ? -1 : 0;
      if (!dir) return;
      e.preventDefault();
      const nb = btns[(i + dir + btns.length) % btns.length];
      nb.focus();
      onPick(nb.dataset.v);
    });
    new ResizeObserver(() => api.set(value)).observe(root);
    api.set(value);
    return api;
  };

  /* ---- range slider whose fill follows the value ---- */
  N.slider = function (min, max, step, value, oninput, onchange) {
    const r = h("input", { type: "range", min, max, step, value });
    const paint = () => r.style.setProperty("--p", ((r.value - min) / (max - min)) * 100 + "%");
    r.addEventListener("input", () => {
      paint();
      oninput && oninput(+r.value);
    });
    r.addEventListener("change", () => onchange && onchange(+r.value));
    r.set = (v) => {
      r.value = v;
      paint();
    };
    paint();
    return r;
  };

  /* ---- clipboard ---- */
  N.copy = async function (text) {
    const app = window.go && window.go.main && window.go.main.App;
    try {
      if (app && app.Copy) await app.Copy(text);
      else await navigator.clipboard.writeText(text);
      return true;
    } catch (e) {
      return false;
    }
  };

  /* ---- tiny pub/sub ---- */
  N.bus = {
    m: {},
    on(ev, fn) {
      (this.m[ev] = this.m[ev] || new Set()).add(fn);
      return () => this.m[ev].delete(fn);
    },
    emit(ev, d) {
      (this.m[ev] || []).forEach((fn) => fn(d));
    },
  };

  /* Theme colours the canvases need. Refreshed whenever the theme changes. */
  N.colors = { fg: "244,244,245", mute: "163,163,168" };
  N.readColors = () => {
    const cs = getComputedStyle(document.documentElement);
    N.colors.fg = cs.getPropertyValue("--fg-rgb").trim() || N.colors.fg;
    N.colors.mute = cs.getPropertyValue("--mute-rgb").trim() || N.colors.mute;
    N.bus.emit("theme");
  };
})();
