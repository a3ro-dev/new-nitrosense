/* RNNoise in an AudioWorklet: 10 ms frames (480 samples at 48 kHz) through Xiph's recurrent network.
   The compiled module arrives in processorOptions (see vendor/rnnoise/README.md for its imports and exports).
   strength 1 is the network's output alone; lower values mix the raw voice back in, which keeps consonants
   crisp when the network is too eager (the "muffled" sound). */
const FRAME = 480;

class RNNoise extends AudioWorkletProcessor {
  constructor(opts) {
    super();
    let mem = null;
    const heap = () => new Uint8Array(mem.buffer);
    const inst = new WebAssembly.Instance(opts.processorOptions.module, {
      a: {
        a: (size) => { // emscripten_resize_heap
          try {
            mem.grow((size - mem.buffer.byteLength + 65535) >>> 16);
            return 1;
          } catch (e) {
            return 0;
          }
        },
        b: (dest, src, num) => heap().copyWithin(dest, src, src + num), // emscripten_memcpy_big
      },
    });
    const x = inst.exports;
    mem = x.c;
    x.d();
    this.x = x;
    this.mem = mem;
    this.state = x.f(0);
    this.pin = x.g(FRAME * 4);
    this.pout = x.g(FRAME * 4);
    this.frame = new Float32Array(FRAME);
    this.fill = 0;
    this.ring = new Float32Array(FRAME * 8);
    this.r = 0;
    this.w = 0;
    this.primed = false;
    this.strength = 0.9;
    this.vad = 0;
    this.n = 0;
    this.port.onmessage = (e) => {
      if (e.data.strength != null) this.strength = Math.max(0, Math.min(1, e.data.strength));
      if (e.data.stop) this.stop = true;
    };
  }

  run() {
    const f32 = new Float32Array(this.mem.buffer); // the heap can grow, so take a fresh view each frame
    const fin = this.pin >> 2, fout = this.pout >> 2;
    for (let i = 0; i < FRAME; i++) f32[fin + i] = this.frame[i] * 32768;
    const v = this.x.j(this.state, this.pout, this.pin);
    this.vad = Math.max(v, this.vad * 0.9);
    const s = this.strength, len = this.ring.length;
    for (let i = 0; i < FRAME; i++) {
      const clean = f32[fout + i] / 32768;
      this.ring[this.w] = clean + (1 - s) * (this.frame[i] - clean);
      this.w = (this.w + 1) % len;
    }
  }

  process(inputs, outputs) {
    if (this.stop) {
      this.x.h(this.state);
      return false;
    }
    const inp = inputs[0] && inputs[0][0], out = outputs[0];
    const n = out[0].length, len = this.ring.length;
    for (let i = 0; i < n; i++) {
      this.frame[this.fill++] = inp ? inp[i] : 0;
      if (this.fill === FRAME) {
        this.run();
        this.fill = 0;
      }
    }
    const avail = (this.w - this.r + len) % len;
    if (!this.primed && avail >= FRAME) this.primed = true; // one frame of latency, then steady
    for (let i = 0; i < n; i++) {
      let y = 0;
      if (this.primed && this.r !== this.w) {
        y = this.ring[this.r];
        this.r = (this.r + 1) % len;
      }
      for (let c = 0; c < out.length; c++) out[c][i] = y;
    }
    if (++this.n % 20 === 0) this.port.postMessage({ vad: this.vad });
    return true;
  }
}

registerProcessor("rnnoise", RNNoise);
