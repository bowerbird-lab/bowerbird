export function mount(ctx) {
  const state = {
    msg: "",
  };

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

    ctx.ui.render({
      type: "card",
      padding: 14,
      gap: 10,
      children: [
        {
          type: "row",
          align: "between",
          children: [
            { type: "text", text: "Local Vector Search Engine", fontSize: 14, weight: "semibold" },
            {
              type: "badge",
              text: st.loaded ? "Loaded" : st.downloaded ? "Downloaded" : "Not Downloaded",
              tone: st.loaded ? "accent" : "muted",
            },
          ],
        },
        { type: "text", text: `Model: ${st.modelName || st.modelId || "BGE-VL"} (${st.modelDim || 512}d)`, fontSize: 12, tone: "muted" },
        { type: "text", text: `SQLite Vector DB: ${dbPath || "(no active library)"}`, fontSize: 11, tone: "faint" },
        { type: "text", text: `Indexed Vectors: ${indexedCount}`, fontSize: 12, tone: "default" },
        {
          type: "row",
          gap: 8,
          children: [
            {
              type: "button",
              text: st.downloaded ? "Load Model" : "Download Model",
              actionId: st.downloaded ? "load-model" : "download-model",
              variant: "primary",
            },
            {
              type: "button",
              text: "Clear Vector Index",
              actionId: "clear-index",
              variant: "secondary",
            },
          ],
        },
        ...(state.msg ? [{ type: "text", text: state.msg, fontSize: 11, tone: "muted" }] : []),
      ],
    });
  }

  renderUI();

  return {
    onEvent(ev) {
      if (ev.type !== "action") return;
      try {
        if (ev.actionId === "download-model") {
          ctx.ml.downloadModel(ctx.settings.get("mirror", ""));
          state.msg = "Model download started";
        } else if (ev.actionId === "load-model") {
          ctx.ml.ensureLoaded();
          state.msg = "Model loaded";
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
