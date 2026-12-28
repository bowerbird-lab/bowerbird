export default function mount(ctx) {
  if (ctx.ui.renderSidebar) {
    ctx.ui.renderSidebar({ type: "canvasSidebar" });
  }
  if (ctx.ui.renderHeader) {
    ctx.ui.renderHeader({
      content: { type: "canvasHeader" },
      actions: { type: "canvasHeaderActions" },
    });
  }
  ctx.ui.render({ type: "canvasSurface" });

  if (ctx.shortcuts) {
    ctx.shortcuts.register({
      scope: "canvas",
      priority: 10,
      bindings: [
        { id: "canvas.undo", key: "mod+z", actionId: "canvas.undo", when: "notEditing" },
        { id: "canvas.redo", key: "mod+shift+z", actionId: "canvas.redo", when: "notEditing" },
        { id: "canvas.toolSelect", key: "v", actionId: "canvas.tool.select", when: "notEditing" },
        { id: "canvas.toolPan", key: "h", actionId: "canvas.tool.pan", when: "notEditing" },
        { id: "canvas.toolBrush", key: "b", actionId: "canvas.tool.brush", when: "notEditing" },
        { id: "canvas.toolEraser", key: "e", actionId: "canvas.tool.eraser", when: "notEditing" },
        { id: "canvas.group", key: "mod+g", actionId: "canvas.group", when: "notEditing" },
        { id: "canvas.ungroup", key: "mod+shift+g", actionId: "canvas.ungroup", when: "notEditing" },
        { key: "mod+1", actionId: "canvas.fit", when: "notEditing" },
      ],
    });
  }

  if (ctx.canvas) {
    ctx.canvas.refresh();
    const active = ctx.canvas.active();
    if (!active) {
      const list = ctx.canvas.list();
      if (Array.isArray(list) && list.length > 0 && list[0].id) {
        ctx.canvas.open(list[0].id);
      }
    }
  }

  return {
    onEvent(ev) {
      if (!ev || ev.type !== "shortcut" || !ctx.canvas) {
        return;
      }
      switch (ev.actionId) {
        case "canvas.undo":
          ctx.canvas.undo();
          break;
        case "canvas.redo":
          ctx.canvas.redo();
          break;
        case "canvas.tool.select":
          ctx.canvas.setTool("select");
          break;
        case "canvas.tool.pan":
          ctx.canvas.setTool("pan");
          break;
        case "canvas.tool.brush":
          ctx.canvas.setTool("brush");
          break;
        case "canvas.tool.eraser":
          ctx.canvas.setTool("eraser");
          break;
        case "canvas.group":
          ctx.canvas.groupSelected("");
          break;
        case "canvas.ungroup":
          ctx.canvas.ungroupSelected();
          break;
        case "canvas.fit":
          ctx.canvas.fitToView();
          break;
      }
    },
    onUnmount() {
      if (ctx.shortcuts) {
        ctx.shortcuts.clear();
      }
      if (ctx.ui.clearHeader) {
        ctx.ui.clearHeader();
      }
      if (ctx.ui.clearSidebar) {
        ctx.ui.clearSidebar();
      }
      ctx.ui.clear();
    },
  };
}
