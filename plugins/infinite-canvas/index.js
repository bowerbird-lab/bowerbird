function makeID(prefix) {
  return prefix + "_" + Date.now().toString(36) + "_" + Math.random().toString(36).slice(2, 8);
}

function openFallbackDB() {
  const db = host.sqlite.open("canvases.db", { scope: "library" });
  db.exec(`
    CREATE TABLE IF NOT EXISTS plugin_canvases (
      id TEXT PRIMARY KEY,
      name TEXT NOT NULL,
      data_json TEXT NOT NULL,
      created_at INTEGER NOT NULL,
      updated_at INTEGER NOT NULL
    )
  `);
  return db;
}

function hasLibraryCanvasStore() {
  return Boolean(host.library && host.library.activePath && host.library.activePath());
}

function listAllCanvases() {
  if (hasLibraryCanvasStore()) {
    return host.library.listCanvases() || [];
  }
  const db = openFallbackDB();
  return db.query("SELECT id, name, created_at AS createdAt, updated_at AS updatedAt FROM plugin_canvases ORDER BY updated_at DESC");
}

function getCanvasById(canvasId) {
  if (hasLibraryCanvasStore()) {
    let targetId = canvasId;
    if (!targetId) {
      const list = host.library.listCanvases() || [];
      if (list.length > 0) targetId = list[0].id;
    }
    return targetId ? host.library.getCanvas(targetId) : null;
  }
  const db = openFallbackDB();
  const row = canvasId
    ? db.queryOne("SELECT * FROM plugin_canvases WHERE id = ?", [canvasId])
    : db.queryOne("SELECT * FROM plugin_canvases ORDER BY updated_at DESC LIMIT 1");
  if (!row) return null;
  return {
    id: row.id,
    name: row.name,
    createdAt: row.created_at,
    updatedAt: row.updated_at,
    data: JSON.parse(String(row.data_json || "{}")),
  };
}

function createNewCanvas(name, itemIds) {
  if (hasLibraryCanvasStore()) {
    return host.library.createCanvas(name, itemIds || []);
  }
  const db = openFallbackDB();
  const id = makeID("cv");
  const now = Date.now();
  const data = { version: 1, camera: { x: 0, y: 0, zoom: 1 }, nodes: [], groups: [], edges: [], strokes: [] };
  db.exec(
    "INSERT INTO plugin_canvases(id, name, data_json, created_at, updated_at) VALUES (?, ?, ?, ?, ?)",
    [id, name, JSON.stringify(data), now, now]
  );
  return { id, name, createdAt: now, updatedAt: now, data };
}

function saveCanvasState(canvasId, data) {
  if (hasLibraryCanvasStore()) {
    return host.library.saveCanvasData(canvasId, data);
  }
  const db = openFallbackDB();
  db.exec("UPDATE plugin_canvases SET data_json = ?, updated_at = ? WHERE id = ?", [
    JSON.stringify(data),
    Date.now(),
    canvasId,
  ]);
  return getCanvasById(canvasId);
}

function buildItemNode(itemId, x, y) {
  const item = host.library ? host.library.getItem(itemId) : null;
  const w = 240;
  const aspect = item && item.width > 0 && item.height > 0 ? item.height / item.width : 0.75;
  const h = Math.max(120, Math.min(360, Math.round(w * aspect)));
  return {
    id: makeID("node"),
    kind: "item",
    itemId,
    label: item ? item.name || item.filename : itemId,
    x,
    y,
    w,
    h,
    createdAt: Date.now(),
  };
}

export async function mcpTool({ name, arguments: args }) {
  const params = args || {};

  if (name === "canvas_list") {
    return { content: [{ type: "text", text: JSON.stringify({ canvases: listAllCanvases() }) }] };
  }

  if (name === "canvas_get") {
    const canvas = getCanvasById(String(params.canvas_id || "").trim());
    if (!canvas) return { isError: true, error: "Canvas not found" };
    return { content: [{ type: "text", text: JSON.stringify(canvas) }] };
  }

  if (name === "canvas_create") {
    const title = String(params.name || "Untitled Canvas").trim() || "Untitled Canvas";
    const itemIds = Array.isArray(params.item_ids) ? params.item_ids : [];
    const created = createNewCanvas(title, itemIds);
    return { content: [{ type: "text", text: JSON.stringify(created) }] };
  }

  if (name === "canvas_add_nodes") {
    const canvasId = String(params.canvas_id || "").trim();
    const canvas = getCanvasById(canvasId);
    if (!canvas) return { isError: true, error: "Canvas not found: " + canvasId };
    const data = canvas.data || { version: 1, camera: { x: 0, y: 0, zoom: 1 }, nodes: [], groups: [], edges: [], strokes: [] };
    if (!Array.isArray(data.nodes)) data.nodes = [];
    let offsetX = 80 + data.nodes.length * 40;
    let added = 0;
    if (Array.isArray(params.item_ids)) {
      for (const rawId of params.item_ids) {
        const id = String(rawId || "").trim();
        if (!id) continue;
        data.nodes.push(buildItemNode(id, offsetX, 80));
        offsetX += 264;
        added++;
      }
    }
    if (typeof params.text === "string" && params.text.trim()) {
      data.nodes.push({
        id: makeID("note"),
        kind: "text",
        label: "Note",
        text: params.text.trim(),
        x: offsetX,
        y: 360,
        w: 240,
        h: 140,
        createdAt: Date.now(),
      });
      added++;
    }
    saveCanvasState(canvasId, data);
    return { content: [{ type: "text", text: JSON.stringify({ ok: true, canvasId, addedCount: added, totalNodes: data.nodes.length }) }] };
  }

  if (name === "canvas_generate_node") {
    if (!host.plugins || !host.plugins.has("ai-generate")) {
      return { isError: true, error: "No AI Image plugin (capability 'ai-generate') is installed or enabled" };
    }
    const canvasId = String(params.canvas_id || "").trim();
    const canvas = getCanvasById(canvasId);
    if (!canvas) return { isError: true, error: "Canvas not found: " + canvasId };
    const generated = host.plugins.call("ai-generate", "generateImage", {
      prompt: params.prompt,
      aspectRatio: params.aspect_ratio,
    });
    if (!generated || !generated.itemId) {
      return { isError: true, error: "AI Image plugin did not return an itemId" };
    }
    const data = canvas.data || { version: 1, camera: { x: 0, y: 0, zoom: 1 }, nodes: [], groups: [], edges: [], strokes: [] };
    if (!Array.isArray(data.nodes)) data.nodes = [];
    const node = buildItemNode(generated.itemId, 80 + data.nodes.length * 40, 80);
    node.prompt = String(params.prompt || "");
    data.nodes.push(node);
    saveCanvasState(canvasId, data);
    return { content: [{ type: "text", text: JSON.stringify({ ok: true, canvasId, itemId: generated.itemId, node }) }] };
  }

  if (name === "canvas_render") {
    return host.library.renderCanvasHeadless(params);
  }

  return { isError: true, error: "unknown tool: " + name };
}
