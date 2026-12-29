export function mount(ctx) {
  const IMAGE_EXTS = new Set(["jpg", "jpeg", "png", "webp", "gif", "bmp"]);
  const state = {
    msg: "",
  };

  function openDB(dim) {
    const db = ctx.sqlite.open("vectors.db", { scope: "library" });
    const targetDim = dim > 0 ? dim : 512;
    db.exec("CREATE TABLE IF NOT EXISTS ai_meta_kv (key TEXT PRIMARY KEY, value TEXT)");
    const existingDimRow = db.queryOne("SELECT value FROM ai_meta_kv WHERE key = 'dim'");
    const existingDim = existingDimRow ? Number(existingDimRow.value) : 0;
    if (existingDim > 0 && existingDim !== targetDim) {
      db.exec("DROP TABLE IF EXISTS ai_vec");
      db.exec("DROP TABLE IF EXISTS ai_items");
    }
    db.exec(`CREATE VIRTUAL TABLE IF NOT EXISTS ai_vec USING vec0(embedding float[${targetDim}])`);
    db.exec(`
      CREATE TABLE IF NOT EXISTS ai_items (
        rowid INTEGER PRIMARY KEY,
        item_id TEXT UNIQUE NOT NULL,
        model_id TEXT NOT NULL,
        file_path TEXT NOT NULL,
        indexed_at INTEGER NOT NULL
      )
    `);
    db.exec("INSERT OR REPLACE INTO ai_meta_kv(key, value) VALUES ('dim', ?)", [String(targetDim)]);
    return db;
  }

  function renderUI() {
    let st = {};
    let dbPath = "";
    let indexedCount = 0;
    try {
      st = ctx.ml.status() || {};
      const db = ctx.sqlite.open("vectors.db", { scope: "library" });
      dbPath = db.path();
      const row = db.queryOne("SELECT COUNT(*) AS cnt FROM sqlite_master WHERE type='table' AND name='ai_items'");
      if (row && Number(row.cnt) > 0) {
        const cnt = db.queryOne("SELECT COUNT(*) AS cnt FROM ai_items");
        indexedCount = cnt ? Number(cnt.cnt) : 0;
      }
    } catch (err) {
      state.msg = String(err);
    }

    const models = Array.isArray(st.availableModels) ? st.availableModels : [];
    const modelOptions = models.map((m) => ({
      value: String(m.id || ""),
      label: `${m.name || m.id} (${m.dim || 512}d)`,
    }));

    const modelButtons = [];
    if (st.downloading) {
      modelButtons.push({
        type: "button",
        text: "Cancel Download",
        actionId: "cancel-download",
        variant: "secondary",
      });
    } else if (!st.downloaded) {
      modelButtons.push({
        type: "button",
        text: "Download Model",
        actionId: "download-model",
        variant: "primary",
      });
    } else {
      modelButtons.push({
        type: "button",
        text: st.loaded ? "Reload Model" : "Load Model",
        actionId: "load-model",
        variant: "primary",
      });
      modelButtons.push({
        type: "button",
        text: "Delete Model",
        actionId: "delete-model",
        variant: "ghost",
      });
    }

    const children = [
      {
        type: "row",
        align: "between",
        children: [
          { type: "text", text: "Local Vector Search Engine", fontSize: 14, weight: "semibold" },
          {
            type: "badge",
            text: st.downloading
              ? `Downloading ${Math.round(Number(st.downloadProgress || 0) * 100)}%`
              : st.loaded
                ? "Loaded"
                : st.downloaded
                  ? "Downloaded"
                  : "Not Downloaded",
            tone: st.loaded ? "accent" : "muted",
          },
        ],
      },
    ];

    if (modelOptions.length > 0) {
      children.push({
        type: "select",
        actionId: "select-model",
        value: String(st.modelId || ""),
        options: modelOptions,
      });
    }

    children.push(
      { type: "text", text: `Model: ${st.modelName || st.modelId || "BGE-VL"} (${st.modelDim || 512}d)`, fontSize: 12, tone: "muted" },
      { type: "text", text: `SQLite Vector DB: ${dbPath || "(no active library)"}`, fontSize: 11, tone: "faint" },
      { type: "text", text: `Indexed Vectors: ${indexedCount}`, fontSize: 12, tone: "default" },
      { type: "row", gap: 8, children: modelButtons },
      { type: "divider" },
      {
        type: "row",
        gap: 8,
        children: [
          { type: "button", text: "Index Library", actionId: "index-library", variant: "secondary" },
          { type: "button", text: "Clear Vector Index", actionId: "clear-index", variant: "ghost" },
        ],
      }
    );

    if (state.msg) {
      children.push({ type: "text", text: state.msg, fontSize: 11, tone: "muted" });
    }

    ctx.ui.render({
      type: "card",
      padding: 14,
      gap: 10,
      children,
    });
  }

  renderUI();

  return {
    onEvent(ev) {
      if (ev.type !== "action") return;
      try {
        if (ev.actionId === "select-model") {
          ctx.ml.selectModel(String(ev.value || ""));
          state.msg = "Model selected";
        } else if (ev.actionId === "download-model") {
          ctx.ml.downloadModel(ctx.settings.get("mirror", ""));
          state.msg = "Model download started";
        } else if (ev.actionId === "cancel-download") {
          ctx.ml.cancelDownload();
          state.msg = "Model download cancelled";
        } else if (ev.actionId === "delete-model") {
          ctx.ml.deleteModel();
          state.msg = "Model deleted";
        } else if (ev.actionId === "load-model") {
          ctx.ml.ensureLoaded();
          state.msg = "Model loaded";
        } else if (ev.actionId === "index-library") {
          const st = ctx.ml.status() || {};
          const db = openDB(Number(st.modelDim || 512));
          const existing = new Set(db.query("SELECT item_id FROM ai_items").map((r) => String(r.item_id)));
          const page = ctx.library.listItems({ limit: 500, offset: 0 });
          let count = 0;
          for (const item of page.items || []) {
            if (existing.has(item.id)) continue;
            const ext = String(item.extension || "").toLowerCase().replace(/^\./, "");
            if (!IMAGE_EXTS.has(ext) || !item.filePath || !ctx.fs.exists(item.filePath)) continue;
            const vec = ctx.ml.embedImage(item.filePath);
            if (!vec || vec.length === 0) continue;
            const blob = ctx.sqlite.float32ToBlob(vec);
            const ins = db.exec("INSERT INTO ai_vec(embedding) VALUES (?)", [blob]);
            db.exec(
              "INSERT INTO ai_items(rowid, item_id, model_id, file_path, indexed_at) VALUES (?, ?, ?, ?, ?)",
              [ins.lastInsertId, item.id, String(st.modelId || "default"), item.filePath, Date.now()]
            );
            count++;
          }
          state.msg = `Indexed ${count} new images`;
        } else if (ev.actionId === "clear-index") {
          const db = ctx.sqlite.open("vectors.db", { scope: "library" });
          db.exec("DELETE FROM ai_vec");
          db.exec("DELETE FROM ai_items");
          state.msg = "Vector index cleared";
        }
      } catch (err) {
        state.msg = String(err);
      }
      renderUI();
    },
  };
}
