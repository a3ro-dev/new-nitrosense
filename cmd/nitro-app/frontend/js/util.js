/* Helpers every screen shares: DOM, icons, formatting, toasts, dialogs, segmented control. */
(function () {
  const N = (window.N = { views: {} });
  /* Files shipped beside the page (media, vendor, worklets); the browser preview serves them from elsewhere. */
  N.asset = (p) => (window.NITRO_BASE || "") + p;

  /* ---- DOM ---- */
  /* replaceChildren that takes nested arrays and skips null/false, like h() does. */
  const rc = Element.prototype.replaceChildren;
  Element.prototype.replaceChildren = function (...kids) {
    return rc.apply(this, kids.flat(Infinity).filter((k) => k != null && k !== false));
  };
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
    overview: '<rect width="7" height="9" x="3" y="3" rx="1.5"/><rect width="7" height="5" x="14" y="3" rx="1.5"/><rect width="7" height="9" x="14" y="12" rx="1.5"/><rect width="7" height="5" x="3" y="16" rx="1.5"/>',
    thermo: '<path d="M14 14.8V5a2 2 0 0 0-4 0v9.8a4 4 0 1 0 4 0Z"/>',
    fans: '<path d="M10.83 16.38a6.08 6.08 0 0 1-8.62-7l5.41 1.45a6.08 6.08 0 0 1 7-8.62l-1.45 5.41a6.08 6.08 0 0 1 8.62 7l-5.41-1.45a6.08 6.08 0 0 1-7 8.62Z"/><path d="M12 12v.01"/>',
    gpu: '<rect width="16" height="16" x="4" y="4" rx="2.5"/><rect width="6" height="6" x="9" y="9" rx="1"/><path d="M15 2v2M15 20v2M2 15h2M2 9h2M20 15h2M20 9h2M9 2v2M9 20v2"/>',
    power: '<rect width="16" height="10" x="2" y="7" rx="2"/><path d="M22 11v2M6 11v2M10 11v2"/>',
    activity: '<path d="M22 12h-4l-3 9L9 3l-3 9H2"/>',
    system: '<path d="M20 16V7a2 2 0 0 0-2-2H6a2 2 0 0 0-2 2v9m16 0H4m16 0 1.28 2.55a1 1 0 0 1-.9 1.45H3.62a1 1 0 0 1-.9-1.45L4 16"/>',
    settings: '<path d="M10 5H3M12 19H3M14 3v4M16 17v4M21 12h-9M21 19h-5M21 5h-7M8 10v4M8 12H3"/>',
    copy: '<rect width="13" height="13" x="9" y="9" rx="2"/><path d="M5 15c-1.1 0-2-.9-2-2V5c0-1.1.9-2 2-2h8c1.1 0 2 .9 2 2"/>',
    check: '<path d="M20 6 9 17l-5-5"/>',
    play: '<path d="M7 5.5v13a.5.5 0 0 0 .76.43l10.4-6.5a.5.5 0 0 0 0-.86L7.76 5.07A.5.5 0 0 0 7 5.5Z"/>',
    reset: '<path d="M3 12a9 9 0 1 0 3-6.7L3 8"/><path d="M3 3v5h5"/>',
    cpu: '<rect width="12" height="12" x="6" y="6" rx="1.5"/><path d="M10 10h4v4h-4zM9 2v3M15 2v3M9 19v3M15 19v3M2 9h3M2 15h3M19 9h3M19 15h3"/>',
    display: '<rect width="20" height="13" x="2" y="3" rx="2"/><path d="M8 21h8M12 16v5"/>',
    audio: '<path d="M11 5 6 9H3v6h3l5 4V5Z"/><path d="M15.5 8.5a5 5 0 0 1 0 7M18.5 5.5a9 9 0 0 1 0 13"/>',
    ports: '<path d="M7 4h10v6a5 5 0 0 1-10 0V4Z"/><path d="M10 4V1.5M14 4V1.5M12 15v7"/>',
  };
  N.icon = (name, size) =>
    h("span.ic", {
      "aria-hidden": "true",
      html: `<svg viewBox="0 0 24 24" width="${size || 18}" height="${size || 18}" fill="none" stroke="currentColor" stroke-width="1.6" stroke-linecap="round" stroke-linejoin="round">${P[name]}</svg>`,
    });
  N.logo = () =>
    h("span", {
      "aria-hidden": "true",
      html: '<svg viewBox="0 0 12 32" fill="currentColor"><path transform="translate(-3897.146 -5247.461)" d="M3909.149,5270.442l-5.459,9.02-.075-14.569-2.679-4.46-.113,8.966-3.628-3.521-.049-18.415,8.612,12.524,3.3-8.789Z"/></svg>',
    });

  /* ---- formatting ---- */
  const nf = {};
  N.nf = (d) => nf[d] || (nf[d] = new Intl.NumberFormat("en-US", { minimumFractionDigits: d, maximumFractionDigits: d }));
  N.int = (v) => N.nf(0).format(v);
  N.f1 = (v) => N.nf(1).format(v);
  N.cap = (s) => (s ? s[0].toUpperCase() + s.slice(1) : s);
  N.mb = (mb) => (mb >= 1024 ? N.nf(1).format(mb / 1024) + " GB" : N.int(mb) + " MB");
  N.clock = (t) => new Date(t).toLocaleTimeString([], { hour: "2-digit", minute: "2-digit", second: "2-digit" });
  N.ago = (ms) => {
    const s = Math.round(ms / 1000);
    if (s < 5) return "just now";
    if (s < 60) return s + " s ago";
    if (s < 3600) return Math.floor(s / 60) + " min ago";
    return Math.floor(s / 3600) + " h " + (Math.floor(s / 60) % 60) + " min ago";
  };
  N.dur = (min) => (min < 60 ? min + " min" : Math.floor(min / 60) + " h " + (min % 60 ? (min % 60) + " min" : "").trim());
  N.num = (v, d, unit) => (v == null || Number.isNaN(v) ? "—" : N.nf(d || 0).format(v) + (unit || ""));

  const rm = window.matchMedia("(prefers-reduced-motion: reduce)");
  N.reduced = rm.matches;
  rm.addEventListener("change", (e) => (N.reduced = e.matches));

  /* ---- toasts ---- */
  N.toast = function (msg, type, ms) {
    const box = N.$("#toasts");
    const t = h("div.toast", { role: type === "err" ? "alert" : "status" }, h("span.dot." + (type === "err" ? "crit" : type === "ok" ? "ok" : type === "warn" ? "warn" : "idle")), h("span", msg));
    box.append(t);
    while (box.children.length > 3) box.firstChild.remove();
    const close = () => {
      if (t.classList.contains("out")) return;
      t.classList.add("out");
      setTimeout(() => t.remove(), 160);
    };
    t.addEventListener("click", close);
    setTimeout(close, ms || (type === "err" ? 6000 : 2800));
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
        }, N.reduced ? 0 : 140);
      };
      const cancel = h("button.btn", { onclick: () => done(false) }, "Cancel");
      const yes = h("button.btn" + (danger ? ".danger" : ".primary"), { onclick: () => done(true) }, ok || "Confirm");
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

  /* ---- segmented control: a radiogroup with a sliding thumb ---- */
  N.seg = function (items, value, onPick, opts) {
    opts = opts || {};
    const root = h("div.seg" + (opts.small ? ".sm" : ""), { role: "radiogroup", "aria-label": opts.label || "" });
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
        if (on && on.offsetWidth) {
          thumb.style.width = on.offsetWidth + "px";
          thumb.style.transform = `translateX(${on.offsetLeft}px)`;
        }
      },
      disable(d) {
        btns.forEach((b) => (b.disabled = d));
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
    const paint = () => r.style.setProperty("--p", ((r.value - r.min) / (r.max - r.min || 1)) * 100 + "%");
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

  N.switch = function (label, on, onChange) {
    const b = h("button.switch", { type: "button", role: "switch", "aria-label": label, "aria-checked": String(!!on) });
    b.addEventListener("click", () => onChange(b.getAttribute("aria-checked") !== "true"));
    b.set = (v) => b.setAttribute("aria-checked", String(!!v));
    return b;
  };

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

  /* Theme colours the canvases need, refreshed when the theme changes. */
  N.colors = {};
  N.readColors = () => {
    const cs = getComputedStyle(document.documentElement);
    for (const k of ["fg", "fg2", "fg3", "line", "ok", "warn", "crit", "panel"]) N.colors[k] = cs.getPropertyValue("--c-" + k).trim() || "#888";
    N.bus.emit("theme");
  };
})();
