# Depth Parallax

An opt-in native WASM preview plugin for Bowerbird that runs FastDepth monocular depth inference and interactive 3D parallax rendering directly on the GPU via WGSL compute and fragment shaders.

Open an image in Bowerbird, open the inspector **More (`...`)** menu, and select **3D 视差景深预览**. Move the pointer to drive parallax and depth-of-field focus pull, or switch between `image`, `foreground`, `flat`, `background`, and depth-map views in the inspector sidebar.

## Upstream Attribution & Licenses

- **Parallax & depth post-processing shaders**: adapted from [`made-in-common/img-auto-parallax`](https://github.com/made-in-common/img-auto-parallax) (`reduce-range`, `normalize-depth`, `upsample-depth`, `close-depth`, `sharpen-depth`, `fill-background`, `focus`, `parallax`, zoom calculation, and motion easing). Licensed under the MIT License — see [LICENSE-img-auto-parallax.txt](./LICENSE-img-auto-parallax.txt).
- **Bundled depth model (`FastDepth`)**: exported verbatim to float16 (`src/models/fastdepth.f16.bin`, 2.7 MB) from `fastdepth-320x256.onnx` in [`made-in-common/img-auto-parallax`](https://github.com/made-in-common/img-auto-parallax), originally from [`dwofk/fast-depth`](https://github.com/dwofk/fast-depth) by Diana Wofk, Fangchang Ma, Tien-Ju Yang, Sertac Karaman, and Vivienne Sze. Licensed under the MIT License — see [models/LICENSE-fastdepth.txt](./models/LICENSE-fastdepth.txt) and [models/NOTICE.md](./models/NOTICE.md).
- **Plugin code**: MIT License.
