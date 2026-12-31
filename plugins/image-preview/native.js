/** @param {any} ctx */
export function mount(ctx) {
  const item = ctx.item || {};
  const filePath = item.filePath || "";
  const thumbPath = item.thumbPath || "";
  if (!filePath && !thumbPath) {
    ctx.setStatus("Image file unavailable.");
    return {};
  }
  ctx.viewport.setFile(filePath, thumbPath, Number(item.width || 0), Number(item.height || 0));
  ctx.setStatus("");
  return {
    onUnmount() {
      ctx.viewport.clear();
    },
  };
}
