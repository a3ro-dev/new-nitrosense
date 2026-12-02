/* Live architecture diagrams: the CPU die, the dGPU and the iGPU as SVG schematics whose blocks light with load.
   Schematics, not die shots: block sizes are not to scale. Specs come from Intel ARK and TechPowerUp. */
(function () {
  const N = window.N, h = N.h;
  const NS = "http://www.w3.org/2000/svg";
  const s = (tag, attrs, ...kids) => {
    const el = document.createElementNS(NS, tag);
    for (const k in attrs || {}) el.setAttribute(k, attrs[k]);
    kids.flat().forEach((c) => c != null && el.append(c.nodeType ? c : document.createTextNode(String(c))));
    return el;
  };
  const txt = (x, y, str, cls, anchor) => s("text", { x, y, class: cls || "al", "text-anchor": anchor || "start" }, str);
  /* a block whose fill rises with load: an outline, a fill rect scaled from the bottom, labels on top */
  function block(x, y, w, hh, opts) {
    opts = opts || {};
    const g = s("g", { class: "ab" + (opts.off ? " off" : "") });
    const fill = s("rect", { x, y, width: w, height: hh, rx: opts.r == null ? 6 : opts.r, class: "af" });
    g.append(s("rect", { x, y, width: w, height: hh, rx: opts.r == null ? 6 : opts.r, class: "ao" }), fill);
    if (opts.off) g.append(s("line", { x1: x + 4, y1: y + hh - 4, x2: x + w - 4, y2: y + 4, class: "ax" }));
    const set = (v) => {
      v = Math.max(0, Math.min(1, v || 0));
      fill.style.y = y + hh * (1 - v) + "px"; // CSS geometry, so it can ease
      fill.style.height = Math.max(0, hh * v) + "px";
    };
    set(0);
    return { g, set };
  }

  /* ---- specs we can't read from the machine, by model ---- */
  N.specs = {
    cpu: [
      {
        match: /i5-13420H/i,
        die: "Raptor Lake-H, Intel 7. Cut from the 6 P + 8 E die: 4 P-cores and 4 E-cores enabled.",
        pSlots: 6, eClusters: 2,
        p: { name: "Golden Cove", base: 2100, turbo: 4600, l1: "48 KB D + 32 KB I", l2: "1.25 MB" },
        e: { name: "Gracemont", base: 1500, turbo: 3400, l1: "32 KB D + 64 KB I", l2: "2 MB per 4 cores" },
        l3: "12 MB Smart Cache",
        power: "45 W base, 115 W max turbo, 35 W minimum",
        mem: "DDR5-5200 / DDR4-3200 / LPDDR5x-5200, 2 channels, up to 96 GB",
        igpu: "UHD Graphics, 48 of 96 EUs, up to 1.40 GHz",
        io: "PCIe Gen 5 from the CPU, Gen 3 from the chipset, 28 lanes; Thunderbolt 4",
        isa: "SSE4.2, AVX2, AES-NI, VT-x, VT-d; GNA 3.0; Thread Director",
        tj: "100 °C",
      },
    ],
    gpu: [
      {
        match: /RTX 4050 Laptop/i,
        chip: "AD107 (Ada Lovelace), TSMC 4N, 18.9 billion transistors, 159 mm²",
        gpcs: 3, smPerGpc: 8, sms: 20,
        sm: "128 CUDA cores, 4 Tensor cores (4th gen), 1 RT core (3rd gen), 128 KB L1",
        l2: "24 MB L2",
        mem: "6 GB GDDR6, 96-bit, 16 Gbps, 192 GB/s",
        mcs: 3,
        bus: "PCIe 4.0 x8",
        media: "NVENC 8th gen (AV1), NVDEC 5th gen",
        tgp: "35 to 115 W, set by the laptop (75 W max here)",
        totals: "2560 CUDA, 80 Tensor, 20 RT, 80 TMU, 48 ROP",
      },
    ],
    igpu: [
      {
        match: /UHD Graphics/i,
        name: "Intel UHD Graphics (Xe-LP)",
        slices: 6, euPer: 16, active: 3,
        clock: "up to 1.40 GHz",
        out: "eDP 1.4b, DP 1.4a, HDMI 2.1; up to 4 displays",
        media: "Quick Sync (AV1, HEVC, VP9 decode)",
        api: "DirectX 12.1, OpenGL 4.6, OpenCL 3.0",
      },
    ],
  };
  N.specFor = (kind, name) => (N.specs[kind] || []).find((x) => x.match.test(name || "")) || null;

  /* ---- CPU die ---- */
  N.archCPU = function (topo, spec) {
    const P = topo.cores.filter((c) => c.kind === "P"), E = topo.cores.filter((c) => c.kind === "E");
    const pSlots = Math.max(P.length, (spec && spec.pSlots) || 0);
    const eClusters = Math.max(Math.ceil(E.length / 4), (spec && spec.eClusters) || 0);
    const pw = 92, ew = 168, gap = 8, top = 26, ch = 150;
    const W = pSlots * (pw + gap) + eClusters * (ew + gap) - gap + 24;
    const svg = s("svg", { viewBox: `0 0 ${W} 360`, class: "arch", role: "img", "aria-label": "CPU die schematic with live load" });
    const cores = []; // {threads:[block], core:block, mhz:text, logical:[]}
    let x = 12;
    svg.append(txt(12, 16, "P-cores", "ah"), txt(12 + pSlots * (pw + gap), 16, "E-cores", "ah"));
    for (let i = 0; i < pSlots; i++, x += pw + gap) {
      const c = P[i];
      const b = block(x, top, pw, ch, { off: !c });
      svg.append(b.g);
      if (!c) {
        svg.append(txt(x + pw / 2, top + ch / 2 + 4, "off", "al dimt", "middle"));
        continue;
      }
      const label = txt(x + 8, top + 16, "P" + i, "an");
      const mhz = txt(x + 8, top + 31, "", "al");
      const th = c.logical.map((l, k) => {
        const tb = block(x + 8 + k * 20, top + 42, 14, 70, { r: 3 });
        svg.append(tb.g);
        return tb;
      });
      svg.append(label, mhz, s("rect", { x: x + 6, y: top + ch - 26, width: pw - 12, height: 18, rx: 4, class: "ac" }), txt(x + pw / 2, top + ch - 13, "L2 " + ((spec && spec.p.l2) || ""), "al", "middle"));
      cores.push({ core: b, th, mhz, logical: c.logical });
    }
    for (let k = 0; k < eClusters; k++, x += ew + gap) {
      const members = E.slice(k * 4, k * 4 + 4);
      const cb = block(x, top, ew, ch, { off: !members.length });
      svg.append(cb.g);
      if (!members.length) {
        svg.append(txt(x + ew / 2, top + ch / 2 + 4, "off", "al dimt", "middle"));
        continue;
      }
      members.forEach((c, j) => {
        const cx = x + 8 + (j % 2) * ((ew - 24) / 2 + 8), cy = top + 8 + Math.floor(j / 2) * 54;
        const b = block(cx, cy, (ew - 24) / 2, 48);
        const mhz = txt(cx + 6, cy + 30, "", "al");
        svg.append(b.g, txt(cx + 6, cy + 15, "E" + (topo.cores.indexOf(c) - P.length), "an"), mhz);
        cores.push({ core: b, th: [], mhz, logical: c.logical });
      });
      svg.append(s("rect", { x: x + 6, y: top + ch - 26, width: ew - 12, height: 18, rx: 4, class: "ac" }), txt(x + ew / 2, top + ch - 13, "L2 2 MB shared", "al", "middle"));
    }
    /* ring + L3 */
    const ry = top + ch + 14;
    svg.append(s("rect", { x: 12, y: ry, width: W - 24, height: 30, rx: 8, class: "ac" }),
      txt(W / 2, ry + 19, ((spec && spec.l3) || "L3") + " · ring bus", "al", "middle"));
    /* uncore */
    const uy = ry + 44, uw = (W - 24 - 3 * gap) / 4;
    const gpu = block(12, uy, uw * 1.5, 110);
    const ux = 12 + uw * 1.5 + gap, uw2 = (W - 24 - uw * 1.5 - 3 * gap) / 3;
    svg.append(gpu.g, txt(20, uy + 18, "Graphics", "an"), txt(20, uy + 34, (spec && spec.igpu) || "integrated GPU", "al"));
    const igText = txt(20, uy + 52, "", "al");
    svg.append(igText);
    [["Memory", "DDR5-5200", "2 channels"], ["I/O", "PCIe 5.0 · TB4", "PCH link"], ["Media + display", "Quick Sync", "eDP, HDMI 2.1"]].forEach((u, i) => {
      const bx = ux + i * (uw2 + gap);
      svg.append(s("rect", { x: bx, y: uy, width: uw2, height: 110, rx: 6, class: "ao" }), txt(bx + 8, uy + 18, u[0], "an"), txt(bx + 8, uy + 34, u[1], "al"), txt(bx + 8, uy + 50, u[2], "al"));
    });

    return {
      el: svg,
      update(live, igpu) {
        if (live) {
          cores.forEach((c) => {
            const u = c.logical.map((l) => live.util[l] || 0), m = Math.max(...c.logical.map((l) => live.mhz[l] || 0));
            c.core.set(Math.max(...u) / 100);
            c.th.forEach((t, i) => t.set(u[i] / 100));
            c.mhz.textContent = m ? (m / 1000).toFixed(2) + " GHz" : "";
          });
        }
        if (igpu) {
          gpu.set(igpu.util / 100);
          igText.textContent = `${Math.round(igpu.util)}% busy · ${N.mb(igpu.shared_mb)} shared memory`;
        }
      },
    };
  };

  /* ---- dGPU (GPCs of SMs, L2, memory controllers) ---- */
  N.archDGPU = function (spec) {
    const W = 980, gpcW = (W - 24 - (spec.gpcs - 1) * 10) / spec.gpcs;
    const svg = s("svg", { viewBox: `0 0 ${W} 330`, class: "arch", role: "img", "aria-label": "dGPU schematic with live load" });
    const sms = [];
    let n = 0;
    for (let g = 0; g < spec.gpcs; g++) {
      const gx = 12 + g * (gpcW + 10);
      svg.append(s("rect", { x: gx, y: 22, width: gpcW, height: 150, rx: 8, class: "ao" }), txt(gx + 8, 16, "GPC " + g, "ah"));
      const cw = (gpcW - 16 - 3 * 6) / 4;
      for (let k = 0; k < spec.smPerGpc; k++, n++) {
        const off = n >= spec.sms;
        const b = block(gx + 8 + (k % 4) * (cw + 6), 30 + Math.floor(k / 4) * 68, cw, 62, { off });
        svg.append(b.g, txt(gx + 14 + (k % 4) * (cw + 6), 46 + Math.floor(k / 4) * 68, off ? "off" : "SM", off ? "al dimt" : "an"));
        if (!off) sms.push(b);
      }
    }
    svg.append(s("rect", { x: 12, y: 184, width: W - 24, height: 30, rx: 8, class: "ac" }), txt(W / 2, 203, spec.l2, "al", "middle"));
    const mcw = (W - 24 - (spec.mcs - 1) * 10 - 240) / spec.mcs, mcs = [];
    for (let i = 0; i < spec.mcs; i++) {
      const x = 12 + i * (mcw + 10);
      const b = block(x, 226, mcw, 52);
      svg.append(b.g, txt(x + 8, 244, "Memory controller", "an"), txt(x + 8, 260, "32-bit GDDR6 · 2 GB", "al"));
      mcs.push(b);
    }
    const hx = W - 12 - 230;
    svg.append(s("rect", { x: hx, y: 226, width: 230, height: 52, rx: 6, class: "ao" }), txt(hx + 8, 244, "Host + media", "an"), txt(hx + 8, 260, spec.bus + " · NVENC · NVDEC", "al"));
    const status = txt(12, 300, "", "al");
    const status2 = txt(12, 318, "", "al dimt");
    svg.append(status, status2);
    return {
      el: svg,
      update(g, awake) {
        const u = awake && g ? (g.util_pct || 0) / 100 : 0;
        sms.forEach((b) => b.set(u));
        const vr = awake && g && g.vram_total_mb ? g.vram_used_mb / g.vram_total_mb : 0;
        mcs.forEach((b) => b.set(vr));
        status.textContent = awake && g
          ? `${N.int(g.util_pct)}% busy · ${N.int(g.core_mhz)} MHz core · ${N.int(g.mem_mhz)} MHz memory · ${N.int(g.temp_c)} °C · ${N.f1(g.power_w)} W`
          : "Asleep: no SM is powered. It wakes when an app asks for it.";
        status2.textContent = "Load is lit across every SM: the driver reports one number for the whole chip. Which 4 of the 24 SMs are fused off differs per chip.";
      },
    };
  };

  /* ---- iGPU (Xe-LP subslices of EUs) ---- */
  N.archIGPU = function (spec) {
    const W = 980, sw = (W - 24 - (spec.slices - 1) * 10) / spec.slices;
    const svg = s("svg", { viewBox: `0 0 ${W} 200`, class: "arch", role: "img", "aria-label": "Integrated GPU schematic with live load" });
    const eus = [];
    for (let i = 0; i < spec.slices; i++) {
      const x = 12 + i * (sw + 10), off = i >= spec.active;
      svg.append(s("rect", { x, y: 22, width: sw, height: 104, rx: 8, class: "ao" + (off ? " offo" : "") }), txt(x + 4, 16, off ? "Subslice " + i + " · off" : "Subslice " + i, "ah"));
      const ew = (sw - 16 - 7 * 3) / 8;
      for (let k = 0; k < spec.euPer; k++) {
        const b = block(x + 8 + (k % 8) * (ew + 3), 32 + Math.floor(k / 8) * 46, ew, 40, { r: 3, off });
        svg.append(b.g);
        if (!off) eus.push(b);
      }
    }
    svg.append(s("rect", { x: 12, y: 138, width: W - 24, height: 26, rx: 7, class: "ac" }), txt(W / 2, 155, "Shares the CPU's L3 and system memory · " + spec.media, "al", "middle"));
    const status = txt(12, 188, "", "al");
    svg.append(status);
    return {
      el: svg,
      update(load) {
        eus.forEach((b) => b.set(load ? load.util / 100 : 0));
        status.textContent = load
          ? `${Math.round(load.util)}% busy (3D ${Math.round(load.engines["3D"] || 0)}%, video ${Math.round((load.engines.VideoDecode || 0) + (load.engines.VideoProcessing || 0))}%) · ${N.mb(load.shared_mb)} of system memory in use`
          : "";
      },
    };
  };

  N.specList = (rows) => h("dl.mini.specs", rows.filter((r) => r[1]).flatMap((r) => [h("dt", r[0]), h("dd", r[1])]));
})();
