const IMAGE_EXTS = new Set(["jpg", "jpeg", "png", "webp", "gif", "bmp"]);

function openDB(ctx, dim) {
  const db = ctx.sqlite.open("vectors.db", { scope: "library" });
  const targetDim = dim > 0 ? dim : 512;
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
  return db;
}

export function mount(ctx) {
  const state = {
    query: "",
    statusText: "",
    indexedCount: 0,
    modelLoaded: false,
    modelName: "BGE-VL",
    results: [],
    busy: false,
  };

  function refreshMeta() {
    try {
      const st = ctx.ml.status();
      state.modelLoaded = Boolean(st.loaded);
      state.modelName = String(st.modelName || st.modelId || "BGE-VL");
      const db = openDB(ctx, Number(st.modelDim || 512));
      const row = db.queryOne("SELECT COUNT(*) AS cnt FROM ai_items");
      state.indexedCount = row ? Number(row.cnt) : 0;
    } catch (err) {
      state.statusText = String(err);
    }
  }

  function renderUI() {
    const resultCards = state.results.map((r, idx) => ({
      type: "card",
      padding: 8,
      gap: 6,
      width: 180,
      children: [
        { type: "text", text: r.name || r.filename || r.id, fontSize: 12, weight: "semibold" },
        { type: "badge", text: `${(r.score * 100).toFixed(1)}%`, tone: "accent" },
        { type: "text", text: `${r.width || 0}×${r.height || 0}`, fontSize: 11, tone: "muted" },
      ],
    }));

    ctx.ui.render({
      type: "window",
      padding: 16,
      gap: 12,
      children: [
        {
          type: "row",
          align: "between",
          gap: 8,
          children: [
            {
              type: "row",
              gap: 8,
              children: [
                { type: "text", text: "AI Semantic Search", fontSize: 16, weight: "bold" },
                { type: "badge", text: `${state.indexedCount} indexed`, tone: "accent" },
                { type: "badge", text: state.modelName, tone: "muted" },
              ],
            },
            {
              type: "row",
              gap: 8,
              children: [
                {
                  type: "button",
                  text: state.busy ? "Indexing..." : "Index 50 Items",
                  actionId: "index-batch",
                  variant: "secondary",
                  disabled: state.busy,
                },
                {
                  type: "button",
                  text: "Refresh",
                  actionId: "refresh",
                  variant: "ghost",
                },
              ],
            },
          ],
        },
        {
          type: "row",
          gap: 8,
          children: [
            {
              type: "input",
              actionId: "query-input",
              value: state.query,
              placeholder: "Describe the image you are looking for...",
              flexGrow: 1,
            },
            {
              type: "button",
              text: "Search",
              actionId: "run-search",
              variant: "primary",
              disabled: state.busy,
            },
          ],
        },
        ...(state.statusText
          ? [{ type: "text", text: state.statusText, fontSize: 12, tone: "muted" }]
          : []),
        {
          type: "scroll",
          flexGrow: 1,
          children: [
            resultCards.length > 0
              ? { type: "row", gap: 10, wrap: true, children: resultCards }
              : {
                  type: "card",
                  padding: 24,
                  children: [
                    {
                      type: "text",
                      text: "Enter a semantic query above or click 'Index 50 Items' to build your local SQLite sqlite-vec index.",
                      fontSize: 13,
                      tone: "muted",
                    },
                  ],
                },
          ],
        },
      ],
    });
  }

  function runSearch() {
    const q = state.query.trim();
    if (!q) {
      state.statusText = "Enter a query first";
      renderUI();
      return;
    }
    state.busy = true;
    state.statusText = "Searching local sqlite-vec index...";
    renderUI();
    try {
      const st = ctx.ml.status();
      const db = openDB(ctx, Number(st.modelDim || 512));
      const vec = ctx.ml.embedText(q);
      const blob = ctx.sqlite.float32ToBlob(vec);
      const rows = db.query(
        `SELECT i.item_id, v.distance
         FROM ai_vec v
         JOIN ai_items i ON i.rowid = v.rowid
         WHERE v.embedding MATCH ? AND k = 24
         ORDER BY v.distance`,
        [blob]
      );
      const out = [];
      const rowIds = rows.map((r) => String(r.item_id));
      const itemsById =
        rowIds.length > 0 && typeof ctx.library.getItems === "function"
          ? ctx.library.getItems(rowIds) || {}
          : null;
      for (const row of rows) {
        const dist = Number(row.distance || 0);
        const score = Math.max(0, 1 - (dist * dist) / 2);
        const id = String(row.item_id);
        const item = itemsById ? itemsById[id] : ctx.library.getItem(id);
        if (item) {
          out.push({ ...item, score });
        }
      }
      state.results = out;
      state.statusText = `Found ${out.length} semantic matches`;
    } catch (err) {
      state.statusText = "Search error: " + String(err);
    } finally {
      state.busy = false;
      renderUI();
    }
  }

  function runIndexBatch() {
    state.busy = true;
    state.statusText = "Indexing images into SQLite sqlite-vec...";
    renderUI();
    try {
      const st = ctx.ml.status();
      const db = openDB(ctx, Number(st.modelDim || 512));
      const existing = new Set(db.query("SELECT item_id FROM ai_items").map((r) => String(r.item_id)));
      const page = ctx.library.listItems({ limit: 200, offset: 0 });
      let count = 0;
      for (const item of page.items || []) {
        if (count >= 50) break;
        if (existing.has(item.id)) continue;
        const ext = String(item.extension || "").toLowerCase().replace(/^\./, "");
        if (!IMAGE_EXTS.has(ext) || !item.filePath || !ctx.fs.exists(item.filePath)) continue;
        const vec = ctx.ml.embedImage(item.filePath);
        const blob = ctx.sqlite.float32ToBlob(vec);
        const ins = db.exec("INSERT INTO ai_vec(embedding) VALUES (?)", [blob]);
        db.exec(
          "INSERT INTO ai_items(rowid, item_id, model_id, file_path, indexed_at) VALUES (?, ?, ?, ?, ?)",
          [ins.lastInsertId, item.id, String(st.modelId || "default"), item.filePath, Date.now()]
        );
        count++;
      }
      refreshMeta();
      state.statusText = `Indexed ${count} new images (total ${state.indexedCount})`;
    } catch (err) {
      state.statusText = "Index error: " + String(err);
    } finally {
      state.busy = false;
      renderUI();
    }
  }

  refreshMeta();
  renderUI();

  return {
    onEvent(ev) {
      if (ev.type !== "action") return;
      if (ev.actionId === "query-input") {
        state.query = String(ev.value ?? "");
      } else if (ev.actionId === "run-search") {
        runSearch();
      } else if (ev.actionId === "index-batch") {
        runIndexBatch();
      } else if (ev.actionId === "refresh") {
        refreshMeta();
        renderUI();
      }
    },
  };
}
