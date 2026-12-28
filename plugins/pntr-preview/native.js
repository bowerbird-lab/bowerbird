/** @param {any} ctx */
export async function mount(ctx) {
  ctx.setStatus("Loading artwork...");

  try {
    try {
      await ctx.viewport.setCurrentAsset();
      ctx.setStatus("");
      return {};
    } catch {
      const thumbBytes = await ctx.assets.readThumbBytes();
      if (thumbBytes && thumbBytes.byteLength > 0) {
        await ctx.viewport.setImage(thumbBytes);
        ctx.setStatus("");
        return {};
      }
    }
    ctx.setStatus("Unable to render preview.");
  } catch (err) {
    ctx.setStatus("Unable to render preview.");
    ctx.log("error", "pntr-preview native mount failed", String(err));
  }

  return {};
}
