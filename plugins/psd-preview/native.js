/** @param {any} ctx */
export async function mount(ctx) {
  ctx.setStatus("Loading PSD...");
  /** @type {any} */
  let doc = null;
  /** @type {any[]} */
  let layerState = [];

  function renderUI() {
    if (!doc) return;
    const rows = [];
    for (let i = layerState.length - 1; i >= 0; i--) {
      const layer = layerState[i];
      const pct = Math.round((layer.opacity / 255) * 100);
      rows.push({
        type: "toggle",
        actionId: "layer:" + layer.index,
        checked: layer.visible,
        text: layer.name || ("Layer " + (layer.index + 1)),
        subtext: layer.blendMode + " · " + pct + "% · " + layer.width + "×" + layer.height,
      });
    }

    /** @type {any[]} */
    const children = [
      {
        type: "row",
        align: "between",
        gap: 6,
        children: [
          { type: "text", text: "Layers", fontSize: 13, weight: "semibold" },
          { type: "badge", text: String(layerState.length) },
        ],
      },
      {
        type: "text",
        text: doc.width + "×" + doc.height + " · " + doc.colorMode + " " + doc.depth + "-bit",
        fontSize: 11,
        tone: "muted",
      },
      { type: "divider" },
    ];

    if (doc.hasPixelLayers && rows.length > 0) {
      children.push({
        type: "row",
        gap: 6,
        children: [
          { type: "button", actionId: "showAll", text: "Show All", variant: "secondary" },
          { type: "button", actionId: "reset", text: "Reset", variant: "ghost" },
        ],
      });
    }

    if (rows.length > 0) {
      children.push({
        type: "scroll",
        gap: 2,
        children: rows,
      });
    } else {
      children.push({
        type: "text",
        text: "Composite only (no separate layers)",
        fontSize: 11,
        tone: "faint",
      });
    }

    ctx.ui.render({
      type: "panel",
      title: "Layers",
      gap: 8,
      children,
    });
  }

  async function recomposite() {
    if (!doc || !doc.hasPixelLayers) return;
    const overrides = layerState.map((l) => ({
      index: l.index,
      visible: l.visible,
      opacity: l.opacity,
    }));
    await ctx.codec.compositeDocument(doc.handle, overrides);
  }

  try {
    doc = await ctx.codec.openLayeredDocument();
    layerState = (doc.layers || []).map((/** @type {any} */ l) => ({
      index: l.index,
      name: l.name,
      visible: Boolean(l.visible),
      opacity: typeof l.opacity === "number" ? l.opacity : 255,
      blendMode: l.blendMode || "Normal",
      width: l.width || 0,
      height: l.height || 0,
      hasPixels: Boolean(l.hasPixels),
    }));
    ctx.setStatus("");
    renderUI();
  } catch (err) {
    try {
      const thumbBytes = await ctx.assets.readThumbBytes();
      if (thumbBytes && thumbBytes.byteLength > 0) {
        await ctx.viewport.setImage(thumbBytes);
        ctx.setStatus("");
        return {};
      }
    } catch {}
    ctx.setStatus("Unable to render PSD preview.");
    ctx.log("error", "psd-preview native mount failed", String(err));
  }

  return {
    /** @param {any} ev */
    async onEvent(ev) {
      if (!ev || ev.type !== "action" || !doc) return;
      const id = String(ev.actionId || "");
      if (id === "showAll") {
        for (const l of layerState) l.visible = true;
        renderUI();
        await recomposite();
        return;
      }
      if (id === "reset") {
        layerState = (doc.layers || []).map((/** @type {any} */ l) => ({
          index: l.index,
          name: l.name,
          visible: Boolean(l.visible),
          opacity: typeof l.opacity === "number" ? l.opacity : 255,
          blendMode: l.blendMode || "Normal",
          width: l.width || 0,
          height: l.height || 0,
          hasPixels: Boolean(l.hasPixels),
        }));
        renderUI();
        await recomposite();
        return;
      }
      if (id.startsWith("layer:")) {
        const idx = Number(id.slice(6));
        const target = layerState.find((l) => l.index === idx);
        if (!target) return;
        target.visible = typeof ev.value === "boolean" ? ev.value : !target.visible;
        renderUI();
        await recomposite();
      }
    },
    onUnmount() {
      ctx.ui.clear();
    },
  };
}
