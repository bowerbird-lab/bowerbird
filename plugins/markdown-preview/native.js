/** @param {any} ctx */
export async function mount(ctx) {
  const item = ctx.item || {};
  const ext = String(item.extension || "").replace(/^\./, "").toLowerCase();
  ctx.setStatus("Loading document...");
  try {
    let text = "";
    if (ext === "prompt" && typeof item.prompt === "string" && item.prompt.trim() !== "") {
      text = item.prompt;
    } else {
      text = await ctx.assets.readText(16 * 1024 * 1024);
    }
    ctx.setStatus("");
    ctx.ui.renderStage({
      type: "scroll",
      testId: "preview-document",
      padding: 28,
      align: "center",
      children: [
        {
          type: "box",
          maxWidth: 820,
          gap: 8,
          children: [
            {
              type: "text",
              text: String(text || ""),
              fontSize: 13,
              selectable: true,
              wrap: true,
            },
          ],
        },
      ],
    });
  } catch (err) {
    ctx.setStatus(String(err || "Unable to load document."));
  }
  return {
    onUnmount() {
      ctx.ui.clearStage();
    },
  };
}
