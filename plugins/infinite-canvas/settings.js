export default function mount(ctx) {
  ctx.ui.render({ type: "canvasSettings" });
  return {
    onUnmount() {
      ctx.ui.clear();
    },
  };
}
