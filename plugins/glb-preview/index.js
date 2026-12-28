/** @param {any} ctx */
export async function thumbnail(ctx) {
  if (!ctx || !ctx.filePath) {
    return null;
  }
  const scene3d = /** @type {any} */ (host).scene3d;
  if (!scene3d || typeof scene3d.renderThumbnail !== "function") {
    return null;
  }
  return scene3d.renderThumbnail(ctx.filePath, {
    width: 480,
    height: 480,
    yaw: 0.65,
    pitch: 0.35,
    distance: 2.35,
    grid: false,
    background: "#262930",
  });
}
