/** @param {any} ctx */
export function mount(ctx) {
  const item = ctx.item || {};
  if (!item.filePath) {
    ctx.setStatus("Video file unavailable.");
    return {};
  }
  ctx.ui.renderStage({
    type: "video",
    testId: "preview-video",
    src: item.filePath,
    controls: true,
  });
  ctx.setStatus("");
  return {
    onUnmount() {
      ctx.ui.clearStage();
    },
  };
}
