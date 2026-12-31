import type {
  FormatIconConfig,
  NativeRenderer,
  PluginHookName,
  PluginKind,
  PluginManifest,
  PluginPermissions,
  PluginSetting,
} from "./types.js";

export interface ManifestValidationResult {
  valid: boolean;
  errors: string[];
}

const KINDS: PluginKind[] = ["preview", "metadata", "resolver", "action"];
const HOOKS: PluginHookName[] = [
  "resolveUrl",
  "inspect",
  "actions",
  "runAction",
  "thumbnail",
  "settingOptions",
  "mcpTool",
  "mcpResource",
  "mcpPrompt",
  "search",
  "indexItem",
  "service",
  "taskCompleted",
];
const RENDER_MODES = ["auto", "native", "webview"] as const;

function isSafeRelativePath(p: string): boolean {
  return Boolean(p) && !p.startsWith("/") && !p.includes("\\") && p !== ".." && !p.startsWith("../") && !p.includes("/../");
}

function isStringArray(value: unknown): value is string[] {
  return Array.isArray(value) && value.every((v) => typeof v === "string");
}

export function validatePluginManifest(manifest: unknown): ManifestValidationResult {
  const errors: string[] = [];
  if (!manifest || typeof manifest !== "object") {
    return { valid: false, errors: ["Manifest must be a non-null object"] };
  }

  const m = manifest as Record<string, unknown>;

  if (typeof m.id !== "string" || !m.id.trim()) {
    errors.push("Missing or invalid 'id': must be a non-empty string");
  } else if (m.id.includes("..") || !/^[a-zA-Z0-9_\-.]+$/.test(m.id)) {
    errors.push("Invalid 'id': only alphanumeric characters, dots, dashes and underscores are allowed (no '..')");
  }
  if (typeof m.name !== "string" || !m.name.trim()) {
    errors.push("Missing or invalid 'name': must be a non-empty string");
  }
  if (typeof m.version !== "string" || !m.version.trim()) {
    errors.push("Missing or invalid 'version': must be a non-empty semver string");
  }
  if (m.kind !== undefined && !KINDS.includes(m.kind as PluginKind)) {
    errors.push(`Invalid 'kind': expected one of ${KINDS.join(", ")}`);
  }
  if (m.runtime !== undefined && m.runtime !== "js" && m.runtime !== "wasm") {
    errors.push("Invalid 'runtime': expected 'js' or 'wasm'");
  }

  const preview = m.preview as Record<string, unknown> | undefined;
  const previewEntry = preview && typeof preview.entry === "string" ? preview.entry.trim() : "";
  const previewNativeEntry = preview && typeof preview.nativeEntry === "string" ? preview.nativeEntry.trim() : "";
  const previewMode = preview && typeof preview.mode === "string" ? preview.mode.trim().toLowerCase() : "";
  if (previewMode && !RENDER_MODES.includes(previewMode as (typeof RENDER_MODES)[number])) {
    errors.push(`Invalid 'preview.mode': expected one of ${RENDER_MODES.join(", ")}`);
  }
  if (previewNativeEntry && !isSafeRelativePath(previewNativeEntry)) {
    errors.push(`Plugin preview nativeEntry must stay inside its directory: '${previewNativeEntry}'`);
  }
  if (previewEntry && !isSafeRelativePath(previewEntry)) {
    errors.push(`Plugin preview entry must stay inside its directory: '${previewEntry}'`);
  }
  const native = m.native ?? (preview && preview.renderer);
  if (native !== undefined && (typeof native !== "string" || !native.trim())) {
    errors.push("Invalid 'native': must be a non-empty renderer id");
  }
  if (m.main !== undefined && (typeof m.main !== "string" || !m.main.trim())) {
    errors.push("If specified, 'main' must be a non-empty string");
  }
  const ui = m.ui as {
    panels?: Array<Record<string, unknown>>;
    windows?: Array<Record<string, unknown>>;
    pages?: Array<Record<string, unknown>>;
    settings?: Record<string, unknown>;
    inspector?: Array<Record<string, unknown>>;
    rail?: Array<Record<string, unknown>>;
    search?: Array<Record<string, unknown>>;
    persistActions?: unknown;
  } | undefined;
  const hasUI = Boolean(
    ui &&
      ((Array.isArray(ui.panels) && ui.panels.length > 0) ||
        (Array.isArray(ui.windows) && ui.windows.length > 0) ||
        (Array.isArray(ui.pages) && ui.pages.length > 0) ||
        (ui.settings && typeof ui.settings === "object"))
  );
  if (m.main === undefined && native === undefined && !previewEntry && !previewNativeEntry && !hasUI) {
    errors.push("A plugin must declare 'main' (JS hooks), 'preview.entry'/'preview.nativeEntry'/'native' (preview), or 'ui' (panels/windows/pages/settings)");
  }

  const windowIds = new Set<string>();
  const pageIds = new Set<string>();
  if (ui) {
    for (const [groupName, entries] of [
      ["panels", ui.panels],
      ["windows", ui.windows],
      ["pages", ui.pages],
    ] as const) {
      if (!Array.isArray(entries)) continue;
      const seen = new Set<string>();
      for (const entry of entries) {
        const id = typeof entry?.id === "string" ? entry.id : "";
        if (!id || /[/\\]/.test(id) || seen.has(id)) {
          errors.push(`Invalid or duplicate plugin UI id '${id}' in ui.${groupName}`);
          continue;
        }
        seen.add(id);
        if (groupName === "windows") windowIds.add(id);
        if (groupName === "pages") pageIds.add(id);
        const rawUrl = typeof entry.url === "string" ? entry.url : "";
        const rawEntry = typeof entry.entry === "string" ? entry.entry : "";
        const rawNativeEntry = typeof entry.nativeEntry === "string" ? entry.nativeEntry : "";
        const rawMode = typeof entry.mode === "string" ? entry.mode.trim().toLowerCase() : "";
        if (rawMode && !RENDER_MODES.includes(rawMode as (typeof RENDER_MODES)[number])) {
          errors.push(`Invalid plugin UI mode '${rawMode}' in ui.${groupName} '${id}'`);
        }
        if (rawNativeEntry && !isSafeRelativePath(rawNativeEntry)) {
          errors.push(`Plugin UI nativeEntry must stay inside its directory: '${rawNativeEntry}'`);
        }
        if (rawUrl) {
          if (groupName !== "windows") {
            errors.push(`Plugin UI entry '${id}' cannot use an external url`);
          } else if (rawEntry || rawNativeEntry) {
            errors.push(`Plugin UI window '${id}' cannot specify both entry/nativeEntry and url`);
          } else {
            try {
              const parsed = new URL(rawUrl);
              if (parsed.protocol !== "https:" || !parsed.hostname || parsed.username || parsed.password) {
                errors.push(`Plugin UI window url must be a valid https URL: '${rawUrl}'`);
              }
            } catch {
              errors.push(`Plugin UI window url must be a valid https URL: '${rawUrl}'`);
            }
          }
          continue;
        }
        if (!rawEntry && !rawNativeEntry) {
          errors.push(`Plugin UI entry '${id}' must specify entry or nativeEntry`);
          continue;
        }
        if (rawEntry && !isSafeRelativePath(rawEntry)) {
          errors.push(`Plugin UI entry must stay inside its directory: '${rawEntry}'`);
        }
      }
    }
    if (ui.settings && typeof ui.settings === "object") {
      const rawEntry = typeof ui.settings.entry === "string" ? ui.settings.entry : "";
      const rawNativeEntry = typeof ui.settings.nativeEntry === "string" ? ui.settings.nativeEntry : "";
      if (!rawEntry && !rawNativeEntry) {
        errors.push("Plugin UI settings must specify nativeEntry or entry");
      }
      if (rawNativeEntry && !isSafeRelativePath(rawNativeEntry)) {
        errors.push(`Plugin UI settings nativeEntry must stay inside its directory: '${rawNativeEntry}'`);
      }
      if (rawEntry && !isSafeRelativePath(rawEntry)) {
        errors.push(`Plugin UI settings entry must stay inside its directory: '${rawEntry}'`);
      }
    }
    if (Array.isArray(ui.inspector)) {
      const hasPreview = Boolean(native || previewEntry || previewNativeEntry);
      const seenActionIds = new Set<string>();
      for (const action of ui.inspector) {
        const id = typeof action?.id === "string" ? action.id : "";
        const title = typeof action?.title === "string" ? action.title.trim() : "";
        const type = action?.type;
        const win = typeof action?.window === "string" ? action.window : "";
        const icon = typeof action?.icon === "string" ? action.icon : "";
        const placement = typeof action?.placement === "string" ? action.placement.trim().toLowerCase() : "";
        const validPlacement = placement === "" || placement === "footer" || placement === "more";
        const validTarget = (type === "window" && windowIds.has(win)) || (type === "preview" && hasPreview);
        if (!id || /[/\\]/.test(id) || seenActionIds.has(id) || !title || !validPlacement || !validTarget) {
          errors.push(`Invalid inspector action '${id}'`);
        } else if (icon && !isSafeRelativePath(icon)) {
          errors.push(`Plugin inspector icon must stay inside its directory: '${icon}'`);
        } else {
          seenActionIds.add(id);
        }
      }
    }
    if (ui.persistActions !== undefined) {
      if (!Array.isArray(ui.persistActions)) {
        errors.push("'ui.persistActions' must be an array of strings");
      } else {
        for (const raw of ui.persistActions) {
          if (typeof raw !== "string") {
            errors.push("'ui.persistActions' entries must be strings");
            break;
          }
          const rule = raw.trim();
          if (!rule || /[\0\r\n\t]/.test(rule)) {
            errors.push(`Invalid ui.persistActions entry '${raw}'`);
          }
        }
      }
    }
    if (Array.isArray(ui.rail)) {
      const seenRailIds = new Set<string>();
      for (const action of ui.rail) {
        const id = typeof action?.id === "string" ? action.id : "";
        const title = typeof action?.title === "string" ? action.title.trim() : "";
        const type = action?.type;
        const win = typeof action?.window === "string" ? action.window : "";
        const page = typeof action?.page === "string" ? action.page : "";
        const icon = typeof action?.icon === "string" ? action.icon : "";
        const validTarget = (type === "window" && windowIds.has(win)) || (type === "page" && pageIds.has(page));
        if (!id || /[/\\]/.test(id) || seenRailIds.has(id) || !title || !validTarget) {
          errors.push(`Invalid rail action '${id}'`);
        } else if (icon && !isSafeRelativePath(icon)) {
          errors.push(`Plugin rail icon must stay inside its directory: '${icon}'`);
        } else {
          seenRailIds.add(id);
        }
      }
    }
  }

  if (m.extensions !== undefined && !isStringArray(m.extensions)) {
    errors.push("If specified, 'extensions' must be an array of strings");
  }
  if (m.mimePrefixes !== undefined && !isStringArray(m.mimePrefixes)) {
    errors.push("If specified, 'mimePrefixes' must be an array of strings");
  }
  if (m.urlHosts !== undefined && !isStringArray(m.urlHosts)) {
    errors.push("If specified, 'urlHosts' must be an array of strings");
  }
  if (m.urlPatterns !== undefined) {
    if (!isStringArray(m.urlPatterns)) {
      errors.push("If specified, 'urlPatterns' must be an array of strings");
    } else {
      for (const pattern of m.urlPatterns) {
        try {
          new RegExp(pattern);
        } catch {
          errors.push(`Invalid regular expression in 'urlPatterns': ${pattern}`);
        }
      }
    }
  }
  if (m.hooks !== undefined) {
    if (!isStringArray(m.hooks)) {
      errors.push("If specified, 'hooks' must be an array of strings");
    } else {
      for (const hook of m.hooks) {
        if (!HOOKS.includes(hook as PluginHookName)) {
          errors.push(`Unknown hook '${hook}'`);
        }
      }
    }
  }
  const hasMain = typeof m.main === "string" && m.main.trim().length > 0;
  if (hasMain && (!Array.isArray(m.hooks) || m.hooks.length === 0)) {
    errors.push("JavaScript plugins must declare the hooks they export in 'hooks'");
  }
  if (!hasMain && Array.isArray(m.hooks) && m.hooks.length > 0) {
    errors.push("Plugins without 'main' cannot declare JavaScript hooks");
  }
  if (m.permissions !== undefined) {
    const permissions = m.permissions as Record<string, unknown>;
    if (permissions.assets !== undefined && (!Array.isArray(permissions.assets) || permissions.assets.some((v) => v !== "read" && v !== "write"))) {
      errors.push("'permissions.assets' must contain only 'read' and 'write'");
    }
    if (permissions.fs !== undefined && (!Array.isArray(permissions.fs) || permissions.fs.some((v) => v !== "read" && v !== "write"))) {
      errors.push("'permissions.fs' must contain only 'read' and 'write'");
    }
    if (permissions.sqlite !== undefined && typeof permissions.sqlite !== "boolean") {
      errors.push("'permissions.sqlite' must be a boolean");
    }
    if (permissions.ml !== undefined && typeof permissions.ml !== "boolean") {
      errors.push("'permissions.ml' must be a boolean");
    }
    if (permissions.ai !== undefined && typeof permissions.ai !== "boolean") {
      errors.push("'permissions.ai' must be a boolean");
    }
    if (permissions.mcp !== undefined && typeof permissions.mcp !== "boolean") {
      errors.push("'permissions.mcp' must be a boolean");
    }
    if (permissions.plugins !== undefined && typeof permissions.plugins !== "boolean") {
      errors.push("'permissions.plugins' must be a boolean");
    }
    if (permissions.network !== undefined && !isStringArray(permissions.network)) {
      errors.push("'permissions.network' must be an array of strings");
    }
    if (permissions.process !== undefined && !isStringArray(permissions.process)) {
      errors.push("'permissions.process' must be an array of strings");
    }
    if (permissions.openExternal !== undefined && typeof permissions.openExternal !== "boolean") {
      errors.push("'permissions.openExternal' must be a boolean");
    }
    if (Array.isArray(permissions.network)) {
      for (const host of permissions.network) {
        if (typeof host !== "string" || !host.trim() || host === "*" || host.includes("://") || /[\\/]/.test(host)) {
          errors.push(`Invalid network permission host: ${String(host)}`);
        }
      }
    }
    if (Array.isArray(permissions.process)) {
      for (const command of permissions.process) {
        if (typeof command !== "string" || !command.trim() || command === "*") {
          errors.push(`Invalid process permission: ${String(command)}`);
        }
      }
    }
  }
  const mcp = m.mcp as {
    tools?: Array<Record<string, unknown>>;
    resources?: Array<Record<string, unknown>>;
    prompts?: Array<Record<string, unknown>>;
  } | undefined;
  const hookSet = new Set(Array.isArray(m.hooks) ? (m.hooks as string[]) : []);
  const permissionsObj = (m.permissions ?? {}) as Record<string, unknown>;
  if (mcp && typeof mcp === "object") {
    const tools = Array.isArray(mcp.tools) ? mcp.tools : [];
    const resources = Array.isArray(mcp.resources) ? mcp.resources : [];
    const prompts = Array.isArray(mcp.prompts) ? mcp.prompts : [];
    if ((tools.length > 0 || resources.length > 0 || prompts.length > 0) && permissionsObj.mcp !== true) {
      errors.push("Plugins declaring mcp tools/resources/prompts must request permissions.mcp");
    }
    if (tools.length > 0) {
      if (!hasMain || !hookSet.has("mcpTool")) {
        errors.push("Plugins declaring mcp.tools must specify main and the 'mcpTool' hook");
      }
      const seenTools = new Set<string>();
      for (const tool of tools) {
        const name = typeof tool?.name === "string" ? tool.name.trim() : "";
        const desc = typeof tool?.description === "string" ? tool.description.trim() : "";
        if (!name || name.includes("..") || !/^[a-zA-Z0-9_\-.]+$/.test(name) || seenTools.has(name)) {
          errors.push(`Invalid or duplicate mcp tool name '${name}'`);
        }
        if (!desc) {
          errors.push(`MCP tool '${name}' requires a description`);
        }
        seenTools.add(name);
      }
    }
    if (resources.length > 0) {
      if (!hasMain || !hookSet.has("mcpResource")) {
        errors.push("Plugins declaring mcp.resources must specify main and the 'mcpResource' hook");
      }
      const seenURIs = new Set<string>();
      for (const res of resources) {
        const uri = typeof res?.uri === "string" ? res.uri.trim() : "";
        const name = typeof res?.name === "string" ? res.name.trim() : "";
        if (!uri || !name || seenURIs.has(uri)) {
          errors.push(`Invalid or duplicate mcp resource '${uri}'`);
        }
        seenURIs.add(uri);
      }
    }
    if (prompts.length > 0) {
      if (!hasMain || !hookSet.has("mcpPrompt")) {
        errors.push("Plugins declaring mcp.prompts must specify main and the 'mcpPrompt' hook");
      }
      const seenPrompts = new Set<string>();
      for (const pr of prompts) {
        const name = typeof pr?.name === "string" ? pr.name.trim() : "";
        if (!name || !/^[a-zA-Z0-9_\-.]+$/.test(name) || seenPrompts.has(name)) {
          errors.push(`Invalid or duplicate mcp prompt '${name}'`);
        }
        seenPrompts.add(name);
      }
    }
  }
  if (m.skills !== undefined) {
    if (!Array.isArray(m.skills)) {
      errors.push("If specified, 'skills' must be an array");
    } else {
      const seenSkills = new Set<string>();
      for (const sk of m.skills as Array<Record<string, unknown>>) {
        const skillPath = typeof sk?.path === "string" ? sk.path.trim() : "";
        if (!skillPath || !isSafeRelativePath(skillPath)) {
          errors.push(`Invalid plugin skill path '${skillPath}'`);
        }
        const id = typeof sk?.id === "string" ? sk.id.trim() : "";
        if (id) {
          if (id.includes("..") || !/^[a-zA-Z0-9_\-.]+$/.test(id) || seenSkills.has(id)) {
            errors.push(`Invalid or duplicate plugin skill id '${id}'`);
          }
          seenSkills.add(id);
        }
      }
    }
  }

  if (m.priority !== undefined && (typeof m.priority !== "number" || Number.isNaN(m.priority))) {
    errors.push("If specified, 'priority' must be a number");
  }
  if (m.settings !== undefined && !Array.isArray(m.settings)) {
    errors.push("If specified, 'settings' must be an array");
  }
  if (m.formatIcons !== undefined) {
    if (!m.formatIcons || typeof m.formatIcons !== "object" || Array.isArray(m.formatIcons)) {
      errors.push("If specified, 'formatIcons' must be an object map");
    } else {
      for (const [rawKey, rawCfg] of Object.entries(m.formatIcons as Record<string, unknown>)) {
        const key = rawKey.trim().replace(/^\./, "").toLowerCase();
        if (!key) {
          errors.push("formatIcons keys must not be empty");
          continue;
        }
        if (!rawCfg || typeof rawCfg !== "object" || Array.isArray(rawCfg)) {
          errors.push(`Invalid formatIcons entry for '${rawKey}'`);
          continue;
        }
        const cfg = rawCfg as Record<string, unknown>;
        if (cfg.color !== undefined) {
          if (typeof cfg.color !== "string" || !/^#([0-9a-fA-F]{3}|[0-9a-fA-F]{4}|[0-9a-fA-F]{6}|[0-9a-fA-F]{8})$/.test(cfg.color.trim())) {
            errors.push(`Invalid formatIcons color for '${rawKey}'`);
          }
        }
        if (cfg.icon !== undefined) {
          if (typeof cfg.icon !== "string" || !cfg.icon.trim()) {
            errors.push(`Invalid formatIcons icon for '${rawKey}'`);
          } else {
            const iconVal = cfg.icon.trim();
            if (iconVal.startsWith("/") || iconVal.includes("\\") || iconVal === ".." || iconVal.startsWith("../") || iconVal.includes("/../") || iconVal.includes("..")) {
              errors.push(`formatIcons icon path must stay inside its directory: '${iconVal}'`);
            }
          }
        }
      }
    }
  }

  return { valid: errors.length === 0, errors };
}

function normalizeList(values?: string[], lower = false): string[] {
  if (!values) return [];
  return values
    .map((value) => {
      let v = String(value).trim();
      if (lower) v = v.replace(/^\./, "").toLowerCase();
      return v;
    })
    .filter(Boolean);
}

export function normalizePluginManifest(manifest: PluginManifest): PluginManifest {
  const preview = manifest.preview;
  const normalized: PluginManifest = {
    ...manifest,
    kind: manifest.kind ?? (manifest.native || preview ? "preview" : "metadata"),
    native: manifest.native ?? preview?.renderer,
    extensions: normalizeList(manifest.extensions ?? preview?.extensions, true),
    mimePrefixes: normalizeList(manifest.mimePrefixes ?? preview?.mimePrefixes).map((v) => v.toLowerCase()),
    urlHosts: normalizeList(manifest.urlHosts).map((v) => v.toLowerCase()),
    urlPatterns: normalizeList(manifest.urlPatterns),
    priority: manifest.priority ?? preview?.priority ?? 50,
    supportsZoom: manifest.supportsZoom ?? preview?.supportsZoom ?? false,
    permissions: {
      assets: manifest.permissions?.assets ?? [],
      fs: manifest.permissions?.fs ?? [],
      sqlite: manifest.permissions?.sqlite ?? false,
      ml: manifest.permissions?.ml ?? false,
      ai: manifest.permissions?.ai ?? false,
      mcp: manifest.permissions?.mcp ?? false,
      plugins: manifest.permissions?.plugins ?? false,
      network: normalizeList(manifest.permissions?.network),
      process: normalizeList(manifest.permissions?.process),
      openExternal: manifest.permissions?.openExternal ?? false,
    } satisfies PluginPermissions,
    settings: (manifest.settings ?? []) as PluginSetting[],
    hooks: normalizeList(manifest.hooks) as PluginHookName[],
  };
  if (manifest.formatIcons) {
    const formatIcons: Record<string, FormatIconConfig> = {};
    for (const [rawKey, cfg] of Object.entries(manifest.formatIcons)) {
      const key = rawKey.trim().replace(/^\./, "").toLowerCase();
      if (!key) continue;
      formatIcons[key] = {
        ...(cfg.color ? { color: cfg.color.trim() } : {}),
        ...(cfg.icon ? { icon: cfg.icon.trim() } : {}),
      };
    }
    normalized.formatIcons = formatIcons;
  }
  if (!normalized.main && (normalized.native || preview?.entry || normalized.ui?.windows?.length || normalized.ui?.panels?.length || normalized.ui?.pages?.length || normalized.ui?.settings)) {
    delete normalized.main;
  } else if (!normalized.main) {
    normalized.main = "index.js";
  }
  return normalized;
}

export function nativeRenderer(manifest: PluginManifest): NativeRenderer | undefined {
  return manifest.native ?? manifest.preview?.renderer;
}
