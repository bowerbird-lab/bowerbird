import type {
  PluginDefinition,
  PluginItem,
  PluginLogLevel,
  PluginManifest,
} from "./types";

export function definePlugin<T extends PluginDefinition>(plugin: T): T {
  return plugin;
}

export function formatBytes(bytes: number, decimals = 1): string {
  if (!Number.isFinite(bytes) || bytes <= 0) return "0 B";
  const k = 1024;
  const sizes = ["B", "KB", "MB", "GB", "TB"];
  const i = Math.min(Math.floor(Math.log(bytes) / Math.log(k)), sizes.length - 1);
  return `${parseFloat((bytes / Math.pow(k, i)).toFixed(decimals))} ${sizes[i]}`;
}

export function getFilename(pathOrUrl: string): string {
  const normalized = String(pathOrUrl || "").replace(/\\/g, "/");
  return normalized.split("/").pop() || "";
}

export function extensionOf(item: Pick<PluginItem, "extension" | "filename">): string {
  const fromItem = String(item.extension || "").replace(/^\./, "").toLowerCase();
  if (fromItem) return fromItem;
  const name = String(item.filename || "");
  const dot = name.lastIndexOf(".");
  return dot >= 0 ? name.slice(dot + 1).toLowerCase() : "";
}

export function matchesItem(
  item: Pick<PluginItem, "extension" | "mimeType">,
  extensions?: string[],
  mimePrefixes?: string[]
): boolean {
  const ext = String(item.extension || "").replace(/^\./, "").toLowerCase();
  const mime = String(item.mimeType || "").toLowerCase();

  if (extensions?.some((candidate) => candidate.replace(/^\./, "").toLowerCase() === ext)) {
    return true;
  }
  for (const prefix of mimePrefixes ?? []) {
    const p = prefix.toLowerCase();
    if (p.endsWith("/") ? mime.startsWith(p) : mime === p || mime.startsWith(`${p}/`) || mime.startsWith(`${p};`)) {
      return true;
    }
  }
  return false;
}

export function setting(key: string, fallback = ""): string {
  if (typeof globalThis === "undefined" || !globalThis.host) return fallback;
  return globalThis.host.settings.get(key, fallback);
}

export function isNativePlugin(manifest: PluginManifest): boolean {
  return Boolean(manifest.native ?? manifest.preview?.renderer);
}

export function log(message: string, detail?: string): void;
export function log(level: PluginLogLevel, message: string, detail?: string): void;
export function log(levelOrMessage: PluginLogLevel | string, messageOrDetail = "", detail = ""): void {
  const host = globalThis.host;
  if (!host || typeof host.log !== "function") return;
  if (["trace", "debug", "info", "warn", "error"].includes(levelOrMessage)) {
    host.log(levelOrMessage as PluginLogLevel, messageOrDetail, detail);
    return;
  }
  host.log(levelOrMessage, messageOrDetail);
}
