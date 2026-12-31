# Bundled model

## FastDepth (`src/models/fastdepth.f16.bin`)

By Diana Wofk, Fangchang Ma, Tien-Ju Yang, Sertac Karaman and Vivienne Sze (MIT).
MIT License, see [`LICENSE-fastdepth.txt`](./LICENSE-fastdepth.txt).

- Source: https://github.com/dwofk/fast-depth
- Exported verbatim from `fastdepth-320x256.onnx` in https://github.com/made-in-common/img-auto-parallax
  (SHA-256: `dfc532a08f0ee34283d890d845e3824973f17240ad1d7eb617d9959ec8dc23c9`),
  packing the 1,352,225 float32 weights and biases into little-endian float16 (`FD16` format, 2,704,470 bytes).
