import * as THREE from "three";
import {EffectComposer} from "three/addons/postprocessing/EffectComposer.js";
import {RenderPass} from "three/addons/postprocessing/RenderPass.js";
import {UnrealBloomPass} from "three/addons/postprocessing/UnrealBloomPass.js";
import {OutputPass} from "three/addons/postprocessing/OutputPass.js";
import {RoomEnvironment} from "three/addons/environments/RoomEnvironment.js";

const $ = (s) => document.querySelector(s);
const rm = matchMedia("(prefers-reduced-motion:reduce)").matches;
const BG = 0x080405;

/* scroll reveals and count-ups (kept here so one script owns the page) */
const io = new IntersectionObserver((es) => es.forEach((e) => {
  if (!e.isIntersecting) return;
  e.target.classList.add("in");
  e.target.querySelectorAll("[data-n]").forEach((c) => {
    const to = +c.dataset.n, t0 = performance.now();
    (function f(t) { const p = Math.min(1, (t - t0) / 1400); c.textContent = Math.round(to * (1 - Math.pow(1 - p, 4))); if (p < 1) requestAnimationFrame(f); })(t0);
  });
  io.unobserve(e.target);
}), { threshold: 0.15 });
document.querySelectorAll(".rv").forEach((e) => io.observe(e));

try {
  const cv = $("#gl");
  const R = new THREE.WebGLRenderer({ canvas: cv, antialias: true, powerPreference: "high-performance" });
  R.setPixelRatio(Math.min(devicePixelRatio, 1.75));
  R.setClearColor(BG, 1);
  R.toneMapping = THREE.ACESFilmicToneMapping;
  R.toneMappingExposure = 1.05;
  const S = new THREE.Scene();
  S.background = new THREE.Color(BG);
  const C = new THREE.PerspectiveCamera(45, 1, 0.1, 160);
  S.environment = new THREE.PMREMGenerator(R).fromScene(new RoomEnvironment(), 0.04).texture;
  S.add(new THREE.AmbientLight(0x3a0a08, 0.8));
  const rl1 = new THREE.PointLight(0xff2a1a, 30, 26, 1.8); rl1.position.set(0, 0.2, 4); S.add(rl1);
  const rl2 = new THREE.PointLight(0xff3a28, 22, 24, 1.8); rl2.position.set(0, 0.4, -3); S.add(rl2);

  /* ---- the N: path from NitroSense's own mark, extruded, chrome, with the wallpaper's wire mesh and nodes ---- */
  const raw = [[3909.149, 5270.442], [3903.690, 5279.462], [3903.615, 5264.893], [3900.936, 5260.433], [3900.823, 5269.399], [3897.195, 5265.878], [3897.146, 5247.463], [3905.758, 5259.987], [3909.058, 5251.198]];
  const pts = raw.map(([x, y]) => new THREE.Vector2(x - 3903, -(y - 5263)));
  const shape = new THREE.Shape(pts);
  const depth = 2.6, bev = 0.3;
  const lg = new THREE.ExtrudeGeometry(shape, { depth, bevelEnabled: true, bevelSize: bev, bevelThickness: bev, bevelSegments: 3 });
  lg.translate(0, 0, -depth / 2);
  const chrome = new THREE.MeshStandardMaterial({ color: 0xe8e0de, metalness: 1, roughness: 0.14, envMapIntensity: 1.3, emissive: 0x300403, emissiveIntensity: 0.6 });
  const logo = new THREE.Group(), body = new THREE.Group();
  logo.add(body);
  body.add(new THREE.Mesh(lg, chrome));
  body.add(new THREE.LineSegments(new THREE.EdgesGeometry(lg, 25), new THREE.LineBasicMaterial({ color: 0xff3322 })));
  const zf = depth / 2 + bev + 0.02;
  const wire = new THREE.LineSegments(new THREE.WireframeGeometry(new THREE.ShapeGeometry(shape)), new THREE.LineBasicMaterial({ color: 0xff7a66, transparent: true, opacity: 0.85 }));
  wire.position.z = zf; body.add(wire);
  const nodeM = new THREE.MeshBasicMaterial({ color: 0xff5a44 });
  pts.forEach((p) => { const n = new THREE.Mesh(new THREE.SphereGeometry(0.28, 12, 12), nodeM); n.position.set(p.x, p.y, zf); body.add(n); });
  body.scale.setScalar(0.15);
  body.updateMatrixWorld(true);
  body.position.sub(new THREE.Box3().setFromObject(body).getCenter(new THREE.Vector3()));
  logo.position.set(0, 0.35, 0); S.add(logo);
  const logo2 = logo.clone(); logo2.position.set(0, 0.6, -58); S.add(logo2); // the finale, at the end of the corridor

  /* ---- the city: instanced bars rising from the floor and hanging from the ceiling, edge-lit in a shader ---- */
  const NB = 1500, bars = [];
  let seed = 11; const rnd = () => (seed = (seed * 16807) % 2147483647) / 2147483647;
  for (let i = 0; i < NB; i++) {
    const floor = i % 2 === 0, big = rnd() < 0.035;
    let x = (rnd() - 0.5) * 46; const z = -72 + rnd() * 80;
    if (Math.abs(x) < 4.2 + (big ? 2 : 0)) x += Math.sign(x || 1) * (4.5 + rnd() * 3);
    const w = big ? 1.8 + rnd() * 2.2 : 0.35 + rnd() * 0.9, h0 = big ? 1.2 + rnd() * 1.6 : 0.5 + Math.pow(rnd(), 2.4) * 6.2;
    bars.push({ x, z, w, h0, sg: floor ? 1 : -1, ph: rnd() * 6.28, sp: 0.4 + rnd() * 0.9, g: 0, lift: 0 });
  }
  const bg = new THREE.BoxGeometry(1, 1, 1);
  const aGlow = new THREE.InstancedBufferAttribute(new Float32Array(NB), 1); aGlow.setUsage(THREE.DynamicDrawUsage);
  bg.setAttribute("aGlow", aGlow);
  bg.setAttribute("aSide", new THREE.InstancedBufferAttribute(new Float32Array(bars.map((b) => b.sg)), 1));
  const bm = new THREE.ShaderMaterial({
    uniforms: { uFog: { value: new THREE.Color(BG) }, uFogD: { value: 0.034 } },
    vertexShader: `attribute float aGlow; attribute float aSide;
      varying vec3 vL; varying vec3 vS; varying vec3 vN; varying float vG; varying float vDepth; varying float vSide;
      void main(){
        vL = position; vN = normal;
        vS = vec3(length(instanceMatrix[0].xyz), length(instanceMatrix[1].xyz), length(instanceMatrix[2].xyz));
        vG = aGlow; vSide = aSide;
        vec4 mv = viewMatrix * modelMatrix * instanceMatrix * vec4(position, 1.0);
        vDepth = -mv.z; gl_Position = projectionMatrix * mv;
      }`,
    fragmentShader: `uniform vec3 uFog; uniform float uFogD;
      varying vec3 vL; varying vec3 vS; varying vec3 vN; varying float vG; varying float vDepth; varying float vSide;
      void main(){
        vec3 a = abs(vN); vec3 d = (0.5 - abs(vL)) * vS; float e = 1e3;
        if (a.x < 0.5) e = min(e, d.x);
        if (a.y < 0.5) e = min(e, d.y);
        if (a.z < 0.5) e = min(e, d.z);
        float edge = 1.0 - smoothstep(0.0, 0.045, e);
        float top = step(0.5, vN.y * vSide);
        float n = fract(sin(dot(floor(vL.xy * vS.xy * 9.0 + vL.z * vS.z * 9.0), vec2(12.9898, 78.233))) * 43758.5453);
        vec3 col = vec3(0.018, 0.008, 0.008) * (0.8 + 0.4 * n) + vec3(0.02, 0.003, 0.003) * abs(vN.x);
        float near = smoothstep(1.5, 9.0, vDepth);
        col += near * top * vec3(0.2, 0.01, 0.006) * (0.5 + vG * 3.0);
        col += near * edge * vec3(0.55, 0.02, 0.012) * (0.45 + vG * 3.5);
        col += near * vG * vec3(0.2, 0.012, 0.008) * (1.0 - top);
        float f = 1.0 - exp(-vDepth * vDepth * uFogD * uFogD);
        gl_FragColor = vec4(mix(col, uFog, clamp(f, 0.0, 1.0)), 1.0);
      }`,
  });
  const city = new THREE.InstancedMesh(bg, bm, NB); city.frustumCulled = false; S.add(city);
  const dm = new THREE.Object3D(), FLOOR = -5;
  function placeBars(T, waves) {
    for (let i = 0; i < NB; i++) {
      const b = bars[i];
      let h = b.h0 * (1 + (rm ? 0 : 0.1) * Math.sin(T * b.sp + b.ph)) + b.lift, g = b.g;
      for (const w of waves) {
        const r = w.t * 15, dd = Math.hypot(b.x - w.x, b.z - w.z), k = Math.exp(-((dd - r) * (dd - r)) / 3.2) * (1 - w.t / 2.4);
        h += k * 3.2; g = Math.max(g, k);
      }
      b.lift *= 0.9; b.g *= 0.93;
      dm.position.set(b.x, FLOOR * b.sg + (b.sg * h) / 2, b.z); dm.scale.set(b.w, h, b.w); dm.updateMatrix();
      city.setMatrixAt(i, dm.matrix); aGlow.array[i] = g;
    }
    city.instanceMatrix.needsUpdate = true; aGlow.needsUpdate = true;
  }

  /* ---- floating wire panels and rising embers ---- */
  const panels = [], pe = new THREE.EdgesGeometry(new THREE.BoxGeometry(1, 1, 0.02)), plm = new THREE.LineBasicMaterial({ color: 0xff2a1f, transparent: true, opacity: 0.4 });
  for (let i = 0; i < 14; i++) {
    const m = new THREE.LineSegments(pe, plm), s = 2 + rnd() * 5;
    m.scale.set(s, s * (0.5 + rnd() * 0.5), 1);
    m.position.set((rnd() < 0.5 ? -1 : 1) * (5 + rnd() * 12), (rnd() - 0.5) * 7, -60 + rnd() * 66);
    m.rotation.set(rnd() * 2, rnd() * 2, rnd() * 2);
    m.userData = { r: (rnd() - 0.5) * 0.12, y: rnd() * 6 };
    S.add(m); panels.push(m);
  }
  const NE = 900, ep = new Float32Array(NE * 3), ev = new Float32Array(NE);
  for (let i = 0; i < NE; i++) { ep[i * 3] = (rnd() - 0.5) * 40; ep[i * 3 + 1] = -5 + rnd() * 10; ep[i * 3 + 2] = -66 + rnd() * 80; ev[i] = 0.15 + rnd() * 0.5; }
  const eg = new THREE.BufferGeometry(); eg.setAttribute("position", new THREE.BufferAttribute(ep, 3));
  S.add(new THREE.Points(eg, new THREE.PointsMaterial({ color: 0xff5a3c, size: 0.07, transparent: true, opacity: 0.85, blending: THREE.AdditiveBlending, depthWrite: false })));

  /* the red haze behind the N */
  const hc = document.createElement("canvas"); hc.width = hc.height = 256;
  const hx = hc.getContext("2d"), hg = hx.createRadialGradient(128, 128, 0, 128, 128, 128);
  hg.addColorStop(0, "rgba(255,40,24,.85)"); hg.addColorStop(0.45, "rgba(180,18,10,.28)"); hg.addColorStop(1, "rgba(0,0,0,0)");
  hx.fillStyle = hg; hx.fillRect(0, 0, 256, 256);
  const haze = new THREE.Sprite(new THREE.SpriteMaterial({ map: new THREE.CanvasTexture(hc), blending: THREE.AdditiveBlending, depthWrite: false, transparent: true, opacity: 0.7 }));
  haze.scale.set(26, 20, 1); haze.position.set(0, 0.3, -5); S.add(haze);
  const haze2 = haze.clone(); haze2.position.set(0, 0.6, -63); S.add(haze2);
  const key = new THREE.DirectionalLight(0xffe2dc, 2.2); key.position.set(-3, 4, 8); S.add(key);

  /* ---- post: bloom gives the red its glow ---- */
  const comp = new EffectComposer(R);
  comp.addPass(new RenderPass(S, C));
  const bloom = new UnrealBloomPass(new THREE.Vector2(1, 1), 0.55, 0.6, 0.35);
  comp.addPass(bloom); comp.addPass(new OutputPass());
  function size() { const w = innerWidth, h = innerHeight; R.setSize(w, h, false); comp.setSize(w, h); C.aspect = w / h; C.updateProjectionMatrix(); }
  addEventListener("resize", size); size();

  /* ---- camera flight, driven by scroll ---- */
  const V = (a) => new THREE.Vector3(...a);
  const pos = new THREE.CatmullRomCurve3([[0, 0.5, 13], [3.2, 0.8, 2.6], [0, -0.4, -12], [-2.2, 0.6, -30], [0, 1.2, -47], [0, 0.9, -52]].map(V));
  const look = new THREE.CatmullRomCurve3([[0, 0.35, 0], [-1, 0.2, -6], [0, 0, -24], [0.5, 0.4, -40], [0, 0.8, -56], [0, 0.6, -58]].map(V));
  let mx = 0, my = 0, sx = 0, sy = 0, sp = 0, yaw = 0, vyaw = 0, pitch = 0, pulse = 0, waves = [], nx = 2, ny = 2, drag = false;
  const ray = new THREE.Raycaster(), v = new THREE.Vector3(), pl = new THREE.Plane(new THREE.Vector3(0, 1, 0), -FLOOR);
  const hint = $("#hint"), skip = (e) => e.target.closest && e.target.closest("a,button,pre,.shots figure");
  addEventListener("pointermove", (e) => {
    mx = e.clientX / innerWidth - 0.5; my = e.clientY / innerHeight - 0.5; nx = mx * 2; ny = -my * 2;
    if (drag && !skip(e)) { vyaw += e.movementX * 0.0016; pitch = Math.max(-0.6, Math.min(0.6, pitch + e.movementY * 0.004)); }
  });
  addEventListener("pointerdown", (e) => {
    if (skip(e)) return;
    drag = true; pulse = 1; hint.style.opacity = 0;
    ray.setFromCamera(new THREE.Vector2(nx, ny), C);
    if (ray.ray.intersectPlane(pl, v)) waves.push({ x: v.x, z: v.z, t: 0 });
    if (waves.length > 4) waves.shift();
  });
  addEventListener("pointerup", () => (drag = false));
  addEventListener("pointercancel", () => (drag = false));
  addEventListener("scroll", () => { if (scrollY > 40) hint.style.opacity = 0; }, { passive: true });

  const clock = new THREE.Clock();
  function frame() {
    const dt = Math.min(0.05, clock.getDelta()), T = clock.elapsedTime, y = scrollY;
    const max = Math.max(1, document.body.scrollHeight - innerHeight), q = new URLSearchParams(location.search).get("p"), p = q != null ? +q : Math.min(1, y / max);
    sp += (p - sp) * (1 - Math.pow(0.001, dt)); sx += (mx - sx) * (1 - Math.pow(0.01, dt)); sy += (my - sy) * (1 - Math.pow(0.01, dt));
    pos.getPoint(sp, C.position); look.getPoint(sp, v);
    C.position.x += sx * 1.1; C.position.y -= sy * 0.7; if (innerWidth < 700) C.position.z += 4;
    C.lookAt(v.x + sx * 0.6, v.y - sy * 0.4, v.z); C.rotation.z += sx * -0.02;
    /* the N: idle sway, drag to spin, springs back */
    vyaw *= Math.pow(0.04, dt); yaw += vyaw;
    yaw *= Math.pow(0.35, dt * (drag ? 0 : 1)); pitch *= Math.pow(0.3, dt * (drag ? 0 : 1)); pulse *= Math.pow(0.02, dt);
    for (const L of [logo, logo2]) {
      const main = L === logo;
      L.rotation.y = yaw + (rm ? 0 : Math.sin(T * 0.5) * 0.22) + (main ? -sx * 0.35 : 0);
      L.rotation.x = pitch + (main ? sy * 0.2 : 0);
      L.position.y = (main ? 0.35 : 0.6) + (rm ? 0 : Math.sin(T * 0.8) * 0.08);
      L.scale.setScalar(1 + pulse * 0.14);
    }
    chrome.emissiveIntensity = 0.6 + pulse * 4 + (rm ? 0 : Math.sin(T * 2.2) * 0.2);
    rl1.intensity = 30 + pulse * 120; bloom.strength = (0.55 + pulse * 0.7) * (0.2 + 0.8 * Math.min(1, Math.max(0, (C.position.distanceTo(logo.position) - 3) / 8)));
    /* hover a bar: it lights and lifts */
    ray.setFromCamera(new THREE.Vector2(nx, ny), C);
    const hit = ray.intersectObject(city, false)[0];
    if (hit && hit.instanceId != null) { const b = bars[hit.instanceId]; b.g = 1; b.lift = Math.min(1.6, b.lift + 0.35); }
    for (const w of waves) w.t += dt;
    waves = waves.filter((w) => w.t < 2.4);
    placeBars(rm ? 0 : T, waves);
    for (const m of panels) { m.rotation.x += m.userData.r * dt; m.rotation.y += m.userData.r * 0.7 * dt; m.position.y += Math.sin(T * 0.3 + m.userData.y) * 0.002; }
    if (!rm) { const a = eg.attributes.position.array; for (let i = 0; i < NE; i++) { a[i * 3 + 1] += ev[i] * dt; if (a[i * 3 + 1] > 5.5) a[i * 3 + 1] = -5; } eg.attributes.position.needsUpdate = true; }
    $("#bar").style.width = p * 100 + "%";
    for (const hz of [haze, haze2]) { const d = C.position.distanceTo(hz.position); hz.material.opacity = 0.7 * Math.min(1, Math.max(0, (d - 7) / 12)); }
    comp.render(); requestAnimationFrame(frame);
  }
  frame();
} catch (err) {
  console.warn("3D unavailable, using the static backdrop", err);
  document.documentElement.classList.add("nogl");
}
