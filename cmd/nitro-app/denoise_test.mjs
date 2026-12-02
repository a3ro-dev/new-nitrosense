// Checks the clean-mic worklet against the real RNNoise model: noise drops, a voice-like tone passes.
// Run: node cmd/nitro-app/denoise_test.mjs   (not embedded: it lives outside frontend/)
import fs from "fs";
import assert from "assert";

const here = new URL(".", import.meta.url);
let Proc;
globalThis.AudioWorkletProcessor = class { constructor() { this.port = { postMessage() {}, onmessage: null }; } };
globalThis.registerProcessor = (_, c) => (Proc = c);
await import(new URL("frontend/js/denoise-worklet.js", here));
const mod = await WebAssembly.compile(fs.readFileSync(new URL("frontend/vendor/rnnoise/rnnoise.wasm", here)));
const p = new Proc({ processorOptions: { module: mod } });

let seed = 1;
const rnd = () => ((seed = (seed * 1103515245 + 12345) % 2147483648) / 2147483648) * 2 - 1;
function run(voice) {
  let inE = 0, outE = 0;
  for (let b = 0; b < 375; b++) { // one second of 128-sample blocks at 48 kHz
    const inp = new Float32Array(128), out = [new Float32Array(128), new Float32Array(128)];
    for (let i = 0; i < 128; i++) {
      const t = (b * 128 + i) / 48000;
      inp[i] = 0.05 * rnd() + (voice ? 0.3 * Math.sin(2 * Math.PI * 220 * t) * (0.6 + 0.4 * Math.sin(2 * Math.PI * 3 * t)) : 0);
    }
    p.process([[inp]], [out]);
    for (let i = 0; i < 128 && b > 20; i++) {
      assert(Number.isFinite(out[0][i]), "output must stay finite");
      inE += inp[i] ** 2;
      outE += out[0][i] ** 2;
    }
  }
  return 10 * Math.log10(outE / inE); // dB change
}

p.strength = 1;
for (let i = 0; i < 4; i++) run(false); // RNNoise takes a few seconds to learn the noise
const noise = run(false), tone = run(true);
p.strength = 0.85;
const mixed = run(false);
assert(noise < -10, `noise should drop by more than 10 dB, got ${noise.toFixed(1)}`);
assert(tone > -3, `a voice-like tone should pass within 3 dB, got ${tone.toFixed(1)}`);
assert(mixed < -12 && mixed > -20, `at 85% the dry mix should leave about -16 dB of noise, got ${mixed.toFixed(1)}`);
console.log(`ok: noise ${noise.toFixed(1)} dB, tone ${tone.toFixed(1)} dB, noise at 85% ${mixed.toFixed(1)} dB`);
