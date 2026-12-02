`rnnoise.wasm` is `dist/rnnoise.wasm` from the npm package `@jitsi/rnnoise-wasm` 0.2.1, unmodified
(sha256 `677147b9248aedc0a00de79dc090d1ecead37c08c8bb773a790da16109d2c487`). It is Xiph's RNNoise
(BSD-3-Clause, Jean-Marc Valin) built with Emscripten by Jitsi (Apache-2.0, see `LICENSE`).

The app does not use the package's JavaScript loader; `js/denoise-worklet.js` instantiates the module itself.
Its wasm imports are `a.a` (emscripten_resize_heap) and `a.b` (emscripten_memcpy_big); its exports are
`c` memory, `d` ctors, `e` rnnoise_init, `f` rnnoise_create, `g` malloc, `h` rnnoise_destroy, `i` free,
`j` rnnoise_process_frame(state, out, in) -> voice probability. Frames are 480 samples at 48 kHz, in 16-bit range.
