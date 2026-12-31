/** @param {any} ctx */
export function mount(ctx) {
  const item = ctx.item || {};
  if (!item.filePath) {
    ctx.setStatus("Audio file unavailable.");
    return {};
  }
  const ext = String(item.extension || "").replace(/^\./, "").toUpperCase();
  ctx.ui.renderStage({
    type: "audio",
    testId: "preview-audio",
    src: item.filePath,
    title: item.name || item.filename || "Audio",
    subtext: ext ? `${ext} Audio` : "Audio preview",
    playLabel: "Play",
    pauseLabel: "Pause",
  });
  ctx.setStatus("");
  return {
    onUnmount() {
      ctx.ui.clearStage();
    },
  };
}
