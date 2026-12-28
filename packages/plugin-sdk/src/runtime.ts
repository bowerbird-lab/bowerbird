import type {
  HostLibraryAPI,
  HostLibraryImportRequest,
  HostPluginsAPI,
  HostSQLiteAPI,
  HostSQLiteDB,
  PluginItem,
  PluginMCPToolResult,
  PluginServiceInfo,
} from "./types.js";

export interface RuntimeSource {
  sqlite?: HostSQLiteAPI;
  library?: HostLibraryAPI;
  plugins?: HostPluginsAPI;
}

function resolveRuntime(source?: RuntimeSource): RuntimeSource {
  if (source) return source;
  return (typeof globalThis !== "undefined" ? globalThis.host : undefined) ?? {};
}

export function openLibraryDB(name = "main.db", source?: RuntimeSource): HostSQLiteDB {
  const rt = resolveRuntime(source);
  if (!rt.sqlite) throw new Error("sqlite permission is required");
  return rt.sqlite.open(name, { scope: "library" });
}

export function openGlobalDB(name = "main.db", source?: RuntimeSource): HostSQLiteDB {
  const rt = resolveRuntime(source);
  if (!rt.sqlite) throw new Error("sqlite permission is required");
  return rt.sqlite.open(name, { scope: "global" });
}

export interface VectorSearchHit {
  itemId: string;
  distance: number;
  score: number;
}

export interface VectorStore {
  db: HostSQLiteDB;
  upsert(itemId: string, vector: number[], meta?: { modelId?: string; filePath?: string }): void;
  search(queryVector: number[], limit?: number, minScore?: number): VectorSearchHit[];
  count(): number;
  clear(): void;
  indexedIds(): Set<string>;
}

export function createVectorStore(dim: number, dbName = "vectors.db", source?: RuntimeSource): VectorStore {
  const rt = resolveRuntime(source);
  if (!rt.sqlite) throw new Error("sqlite permission is required");
  const targetDim = dim > 0 ? dim : 512;
  const db = rt.sqlite.open(dbName, { scope: "library" });
  db.exec("CREATE TABLE IF NOT EXISTS vec_meta_kv (key TEXT PRIMARY KEY, value TEXT)");
  const existing = db.queryOne<{ value: string }>("SELECT value FROM vec_meta_kv WHERE key = 'dim'");
  if (existing && Number(existing.value) > 0 && Number(existing.value) !== targetDim) {
    db.exec("DROP TABLE IF EXISTS vec_index");
    db.exec("DROP TABLE IF EXISTS vec_items");
  }
  db.exec(`CREATE VIRTUAL TABLE IF NOT EXISTS vec_index USING vec0(embedding float[${targetDim}])`);
  db.exec(`
    CREATE TABLE IF NOT EXISTS vec_items (
      rowid INTEGER PRIMARY KEY,
      item_id TEXT UNIQUE NOT NULL,
      model_id TEXT NOT NULL,
      file_path TEXT NOT NULL,
      indexed_at INTEGER NOT NULL
    )
  `);
  db.exec("INSERT OR REPLACE INTO vec_meta_kv(key, value) VALUES ('dim', ?)", [String(targetDim)]);

  return {
    db,
    upsert(itemId, vector, meta) {
      const blob = rt.sqlite!.float32ToBlob(vector);
      const prev = db.queryOne<{ rowid: number }>("SELECT rowid FROM vec_items WHERE item_id = ?", [itemId]);
      if (prev) {
        db.exec("DELETE FROM vec_index WHERE rowid = ?", [prev.rowid]);
        db.exec("DELETE FROM vec_items WHERE rowid = ?", [prev.rowid]);
      }
      const res = db.exec("INSERT INTO vec_index(embedding) VALUES (?)", [blob]);
      db.exec(
        "INSERT INTO vec_items(rowid, item_id, model_id, file_path, indexed_at) VALUES (?, ?, ?, ?, ?)",
        [res.lastInsertId, itemId, meta?.modelId ?? "default", meta?.filePath ?? "", Date.now()]
      );
    },
    search(queryVector, limit = 20, minScore = 0) {
      const blob = rt.sqlite!.float32ToBlob(queryVector);
      const rows = db.query<{ item_id: string; distance: number }>(
        `SELECT i.item_id, v.distance
         FROM vec_index v
         JOIN vec_items i ON i.rowid = v.rowid
         WHERE v.embedding MATCH ? AND k = ?
         ORDER BY v.distance`,
        [blob, Math.max(1, Math.min(limit, 200))]
      );
      const out: VectorSearchHit[] = [];
      for (const r of rows) {
        const dist = Number(r.distance || 0);
        const score = Math.max(0, 1 - (dist * dist) / 2);
        if (score >= minScore) {
          out.push({ itemId: String(r.item_id), distance: dist, score });
        }
      }
      return out;
    },
    count() {
      const row = db.queryOne<{ cnt: number }>("SELECT COUNT(*) AS cnt FROM vec_items");
      return row ? Number(row.cnt) : 0;
    },
    clear() {
      db.exec("DELETE FROM vec_index");
      db.exec("DELETE FROM vec_items");
    },
    indexedIds() {
      const rows = db.query<{ item_id: string }>("SELECT item_id FROM vec_items");
      return new Set(rows.map((r) => String(r.item_id)));
    },
  };
}

export function createCanvasStore(source?: RuntimeSource) {
  const rt = resolveRuntime(source);
  if (!rt.library) throw new Error("assets read/write permission is required");
  const lib = rt.library;
  return {
    list: () => lib.listCanvases(),
    get: (id: string) => lib.getCanvas(id),
    create: (name: string, itemIds?: string[]) => lib.createCanvas(name, itemIds),
    saveData: (id: string, data: unknown) => lib.saveCanvasData(id, data),
    remove: (id: string) => lib.deleteCanvas(id),
    renderHeadless: (args?: Record<string, unknown>) => lib.renderCanvasHeadless(args),
  };
}

export function importGeneratedAsset(req: HostLibraryImportRequest, source?: RuntimeSource): PluginItem {
  const rt = resolveRuntime(source);
  if (!rt.library) throw new Error("assets write permission is required");
  return rt.library.importItem(req);
}

export function listPluginsByCapability(capability?: string, source?: RuntimeSource): PluginServiceInfo[] {
  const rt = resolveRuntime(source);
  if (!rt.plugins) return [];
  return rt.plugins.list(capability);
}

export function hasPluginCapability(idOrCapability: string, source?: RuntimeSource): boolean {
  const rt = resolveRuntime(source);
  if (!rt.plugins) return false;
  return rt.plugins.has(idOrCapability);
}

export function callPluginService<T = unknown>(
  idOrCapability: string,
  method: string,
  args?: Record<string, unknown>,
  source?: RuntimeSource
): T {
  const rt = resolveRuntime(source);
  if (!rt.plugins) throw new Error("plugins permission is required");
  return rt.plugins.call<T>(idOrCapability, method, args);
}

export function createMCPToolRouter(
  handlers: Record<string, (args: Record<string, unknown>) => PluginMCPToolResult | unknown>
) {
  return function mcpTool(input: { name: string; arguments?: Record<string, unknown> }): PluginMCPToolResult {
    const fn = handlers[input?.name];
    if (!fn) {
      return { isError: true, error: `unknown tool: ${input?.name}` };
    }
    const res = fn(input?.arguments ?? {});
    if (res && typeof res === "object" && ("content" in res || "isError" in res)) {
      return res as PluginMCPToolResult;
    }
    return { content: [{ type: "text", text: JSON.stringify(res ?? {}) }] };
  };
}

export function createServiceRouter(
  handlers: Record<string, (args: Record<string, unknown>) => unknown>
) {
  return function service(input: { method: string; arguments?: Record<string, unknown> }): unknown {
    const fn = handlers[input?.method];
    if (!fn) {
      throw new Error(`unknown service method: ${input?.method}`);
    }
    return fn(input?.arguments ?? {});
  };
}
