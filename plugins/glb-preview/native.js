/** @param {any} ctx */
export async function mount(ctx) {
  ctx.setStatus("Loading 3D model...");
  /** @type {any} */
  let info = null;
  let showGrid = true;
  let wireframe = false;
  let autoRotate = false;

  function renderUI() {
    if (!info) return;
    ctx.ui.render({
      type: "panel",
      title: "3D",
      gap: 8,
      children: [
        {
          type: "row",
          align: "between",
          gap: 6,
          children: [
            { type: "text", text: "3D Scene", fontSize: 13, weight: "semibold" },
            { type: "badge", text: info.triangleCount + " tris" },
          ],
        },
        {
          type: "text",
          text: info.meshCount + " meshes · " + info.vertexCount + " verts · " + info.materialCount + " materials",
          fontSize: 11,
          tone: "muted",
        },
        { type: "divider" },
        {
          type: "toggle",
          actionId: "grid",
          checked: showGrid,
          text: "Floor Grid",
          subtext: "Reference plane",
        },
        {
          type: "toggle",
          actionId: "wireframe",
          checked: wireframe,
          text: "Wireframe",
          subtext: "Triangle edges",
        },
        {
          type: "toggle",
          actionId: "autoRotate",
          checked: autoRotate,
          text: "Auto Rotate",
          subtext: "Turntable orbit",
        },
        { type: "divider" },
        {
          type: "button",
          actionId: "reset",
          text: "Reset Camera",
          variant: "secondary",
        },
      ],
    });
  }

  try {
    info = await ctx.scene3d.loadCurrentAsset();
    ctx.scene3d.setOptions({ grid: showGrid, wireframe, autoRotate });
    ctx.setStatus("");
    renderUI();
  } catch (err) {
    ctx.setStatus("Unable to render 3D model.");
    ctx.log("error", "glb-preview native mount failed", String(err));
  }

  return {
    /** @param {any} ev */
    onEvent(ev) {
      if (!ev || ev.type !== "action" || !info) return;
      switch (ev.actionId) {
        case "grid":
          showGrid = typeof ev.value === "boolean" ? ev.value : !showGrid;
          ctx.scene3d.setOptions({ grid: showGrid });
          renderUI();
          break;
        case "wireframe":
          wireframe = typeof ev.value === "boolean" ? ev.value : !wireframe;
          ctx.scene3d.setOptions({ wireframe });
          renderUI();
          break;
        case "autoRotate":
          autoRotate = typeof ev.value === "boolean" ? ev.value : !autoRotate;
          ctx.scene3d.setOptions({ autoRotate });
          renderUI();
          break;
        case "reset":
          ctx.scene3d.resetCamera();
          break;
      }
    },
    onUnmount() {
      ctx.ui.clear();
    },
  };
}
