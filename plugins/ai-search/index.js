const IMAGE_EXTS = new Set(["jpg", "jpeg", "png", "webp", "gif", "bmp"]);

function openVectorDB(dim) {
  const db = host.sqlite.open("vectors.db", { scope: "library" });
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

function getIndexedCount(db) {
  const row = db.queryOne("SELECT COUNT(*) AS cnt FROM ai_items");
  return row ? Number(row.cnt) : 0;
}

function isImageItem(item) {
  if (!item) return false;
  const ext = String(item.extension || "").toLowerCase().replace(/^\./, "");
  if (IMAGE_EXTS.has(ext)) return true;
  return String(item.mimeType || "").toLowerCase().startsWith("image/");
}

function indexSingleItem(db, item, modelId) {
  if (!isImageItem(item) || !item.filePath) return false;
  if (!host.fs.exists(item.filePath)) return false;
  const vec = host.ml.embedImage(item.filePath);
  if (!vec || vec.length === 0) return false;
  const blob = host.sqlite.float32ToBlob(vec);
  const existing = db.queryOne("SELECT rowid FROM ai_items WHERE item_id = ?", [item.id]);
  if (existing) {
    db.exec("DELETE FROM ai_vec WHERE rowid = ?", [existing.rowid]);
    db.exec("DELETE FROM ai_items WHERE rowid = ?", [existing.rowid]);
  }
  const inserted = db.exec("INSERT INTO ai_vec(embedding) VALUES (?)", [blob]);
  db.exec(
    "INSERT INTO ai_items(rowid, item_id, model_id, file_path, indexed_at) VALUES (?, ?, ?, ?, ?)",
    [inserted.lastInsertId, item.id, modelId || "default", item.filePath, Date.now()]
  );
  return true;
}

function strictnessMinScore(strictness, isImageMode) {
  const s = String(strictness || "").toLowerCase();
  if (s === "strict") return isImageMode ? 0.72 : 0.30;
  if (s === "balanced") return isImageMode ? 0.55 : 0.22;
  if (s === "relaxed") return isImageMode ? 0.35 : 0.14;
  return 0;
}

function runVectorSearch(args) {
  const status = host.ml.status();
  const dim = Number(status.modelDim || 512);
  const db = openVectorDB(dim);
  const text = String(args.text || "").trim();
  const refId = String(args.reference_item_id || args.referenceItemId || "").trim();
  const refPath = String(args.reference_image_path || args.referenceImagePath || "").trim();
  const limit = Math.min(Math.max(Number(args.limit || 20), 1), 200);
  const hasExplicitMin = args.min_score !== undefined || args.minScore !== undefined;
  let minScore = Number(args.min_score ?? args.minScore ?? 0);
  if (!hasExplicitMin && args.strictness) {
    minScore = strictnessMinScore(args.strictness, Boolean(refId || refPath));
  }

  if (!text && !refId && !refPath) {
    return { error: "Provide text, reference_item_id, or referenceImagePath" };
  }

  let queryVec = null;
  let resolvedRefPath = refPath;
  if (!resolvedRefPath && refId) {
    const refItem = host.library.getItem(refId);
    if (!refItem || !refItem.filePath) {
      return { error: "Reference item not found: " + refId };
    }
    resolvedRefPath = refItem.filePath;
  }
  if (resolvedRefPath) {
    queryVec = text
      ? host.ml.embedComposed(resolvedRefPath, text)
      : host.ml.embedImage(resolvedRefPath);
  } else {
    queryVec = host.ml.embedText(text);
  }

  const blob = host.sqlite.float32ToBlob(queryVec);
  const rows = db.query(
    `SELECT i.item_id, v.distance
     FROM ai_vec v
     JOIN ai_items i ON i.rowid = v.rowid
     WHERE v.embedding MATCH ? AND k = ?
     ORDER BY v.distance`,
    [blob, limit]
  );

  const results = [];
  let topScore = 0;
  const matchedRows = [];
  for (const row of rows) {
    const dist = Number(row.distance || 0);
    const score = Math.max(0, 1 - (dist * dist) / 2);
    if (score > topScore) topScore = score;
    if (score < minScore) continue;
    matchedRows.push({ id: String(row.item_id), score, dist });
  }
  const itemsById =
    matchedRows.length > 0 && typeof host.library.getItems === "function"
      ? host.library.getItems(matchedRows.map((r) => r.id)) || {}
      : null;
  for (const entry of matchedRows) {
    const item = itemsById ? itemsById[entry.id] : host.library.getItem(entry.id);
    if (!item) continue;
    results.push({
      id: item.id,
      name: item.name,
      filename: item.filename,
      extension: item.extension,
      width: item.width,
      height: item.height,
      score: Number(entry.score.toFixed(4)),
      distance: Number(entry.dist.toFixed(4)),
    });
  }

  return {
    items: results,
    total: results.length,
    topScore: Number(topScore.toFixed(4)),
    indexedCount: getIndexedCount(db),
    modelId: status.modelId || "",
    vectorDbPath: db.path(),
  };
}

function runIndexLibrary(args) {
  const status = host.ml.status();
  const dim = Number(status.modelDim || 512);
  const db = openVectorDB(dim);
  if (args.rebuild) {
    db.exec("DELETE FROM ai_vec");
    db.exec("DELETE FROM ai_items");
  }
  const batchLimit = Math.min(Math.max(Number(args.limit || 50), 1), 500);
  const existingRows = db.query("SELECT item_id FROM ai_items");
  const indexedSet = new Set(existingRows.map((r) => String(r.item_id)));

  let offset = 0;
  let indexedNow = 0;
  let scanned = 0;
  const pageSize = 200;

  while (indexedNow < batchLimit) {
    const page = host.library.listItems({ limit: pageSize, offset });
    const items = page.items || [];
    if (items.length === 0) break;
    for (const item of items) {
      scanned++;
      if (indexedSet.has(item.id) || !isImageItem(item)) continue;
      if (indexSingleItem(db, item, status.modelId)) {
        indexedSet.add(item.id);
        indexedNow++;
        if (indexedNow >= batchLimit) break;
      }
    }
    offset += items.length;
    if (offset >= Number(page.total || 0)) break;
  }

  return {
    ok: true,
    indexedNow,
    scanned,
    totalIndexed: getIndexedCount(db),
    vectorDbPath: db.path(),
  };
}

export function search(input) {
  return runVectorSearch(input || {});
}

export function indexItem(input) {
  const status = host.ml.status();
  const db = openVectorDB(Number(status.modelDim || 512));
  const ok = indexSingleItem(db, input && input.item, status.modelId);
  return { ok, indexedCount: getIndexedCount(db) };
}

export function mcpTool({ name, arguments: args }) {
  const params = args || {};
  if (name === "ai_search") {
    const res = runVectorSearch(params);
    if (res.error) return { isError: true, error: res.error };
    return { content: [{ type: "text", text: JSON.stringify(res) }] };
  }
  if (name === "ai_index_library") {
    const res = runIndexLibrary(params);
    return { content: [{ type: "text", text: JSON.stringify(res) }] };
  }
  if (name === "ai_search_status") {
    const status = host.ml.status();
    const db = openVectorDB(Number(status.modelDim || 512));
    return {
      content: [
        {
          type: "text",
          text: JSON.stringify({
            modelId: status.modelId,
            modelName: status.modelName,
            modelDim: status.modelDim,
            downloaded: status.downloaded,
            loaded: status.loaded,
            indexedCount: getIndexedCount(db),
            vectorDbPath: db.path(),
          }),
        },
      ],
    };
  }
  return { isError: true, error: "unknown tool: " + name };
}
