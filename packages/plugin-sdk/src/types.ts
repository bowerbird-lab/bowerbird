export type PluginKind = "preview" | "metadata" | "resolver" | "action";

export type NativeRenderer =
  | "markdown"
  | "audio"
  | "video"
  | "image"
  | "psd"
  | "prompt"
  | (string & {});

export interface PluginDependency {
  id?: string;
  capability?: string;
  optional?: boolean;
}

export interface PluginPermissions {
  assets?: ("read" | "write")[];
  fs?: ("read" | "write")[];
  sqlite?: boolean;
  ml?: boolean;
  ai?: boolean;
  mcp?: boolean;
  plugins?: boolean;
  network?: string[];
  process?: string[];
  openExternal?: boolean;
}

export interface PluginMCPTool {
  name: string;
  title?: string;
  description: string;
  inputSchema?: Record<string, unknown>;
  readOnly?: boolean;
  destructive?: boolean;
  idempotent?: boolean;
  requiresWrite?: boolean;
  requiresTrash?: boolean;
}

export interface PluginMCPResource {
  uri: string;
  name: string;
  title?: string;
  description?: string;
  mimeType?: string;
}

export interface PluginMCPPromptArgument {
  name: string;
  description?: string;
  required?: boolean;
}

export interface PluginMCPPrompt {
  name: string;
  title?: string;
  description?: string;
  arguments?: PluginMCPPromptArgument[];
}

export interface PluginMCP {
  tools?: PluginMCPTool[];
  resources?: PluginMCPResource[];
  prompts?: PluginMCPPrompt[];
}

export interface PluginSkill {
  id?: string;
  name?: string;
  description?: string;
  path: string;
}

export interface FormatIconConfig {
  color?: string;
  icon?: string;
}

export interface PluginSettingOption {
  value: string;
  label: string;
}

export interface PluginSetting {
  key: string;
  label: string;
  section?: string;
  type?: "text" | "select" | "toggle" | "number";
  help?: string;
  placeholder?: string;
  default?: string;
  secret?: boolean;
  options?: PluginSettingOption[];
  optionsHook?: string;
}

export type PluginRenderMode = "auto" | "native" | "webview";

export interface PreviewContribution {
  mode?: PluginRenderMode;
  renderer?: "webview" | NativeRenderer;
  nativeEntry?: string;
  entry?: string;
  extensions?: string[];
  mimePrefixes?: string[];
  supportsZoom?: boolean;
  priority?: number;
  platforms?: ("desktop" | "mobile" | (string & {}))[];
}

export interface PluginUIEntry {
  id: string;
  mode?: PluginRenderMode;
  nativeEntry?: string;
  entry?: string;
  url?: string;
  gpu?: boolean;
  floating?: boolean;
  sidebar?: "left" | "right" | "both" | "none";
  inspector?: "none" | "native" | "custom" | "auto";
  interceptDownloads?: boolean;
  title?: string;
  location?: "inspector";
}

export interface PluginManifest {
  id: string;
  name: string;
  version: string;
  minAppVersion?: string;
  description?: string;
  author?: string;
  license?: string;
  homepage?: string;
  repository?: string;

  kind?: PluginKind;
  runtime?: "js" | "wasm";
  native?: NativeRenderer;
  preview?: PreviewContribution;
  platforms?: ("desktop" | "mobile" | (string & {}))[];

  extensions?: string[];
  mimePrefixes?: string[];
  priority?: number;
  supportsZoom?: boolean;

  main?: string;
  icon?: string;
  iconName?: string;
  formatIcons?: Record<string, FormatIconConfig>;
  nameKey?: string;
  descriptionKey?: string;

  permissions?: PluginPermissions;
  dependencies?: PluginDependency[];
  ui?: {
    panels?: PluginUIEntry[];
    windows?: PluginUIEntry[];
    pages?: PluginUIEntry[];
    settings?: PluginUIEntry;
    inspector?: Array<{ id: string; type: "window" | "preview"; title: string; window?: string; icon?: string; placement?: "footer" | "more" }>;
    rail?: Array<{ id: string; type: "window" | "page"; title: string; window?: string; page?: string; icon?: string }>;
    search?: Array<{ id: string; type: "window" | "page" | "aiSearch"; title: string; window?: string; page?: string; icon?: string }>;
    persistActions?: string[];
  };
  mcp?: PluginMCP;
  skills?: PluginSkill[];
  settings?: PluginSetting[];

  hooks?: PluginHookName[];
  capabilities?: string[];
  urlHosts?: string[];
  urlPatterns?: string[];

  category?: string;
  subCategory?: string;
  featured?: boolean;
  downloadsCount?: number;
  rating?: number;
  longDescription?: string;
  changelog?: Array<{ version: string; date: string; notes: string[] }>;
  builtin?: boolean;
}

export type PluginHookName =
  | "resolveUrl"
  | "inspect"
  | "actions"
  | "runAction"
  | "thumbnail"
  | "settingOptions"
  | "mcpTool"
  | "mcpResource"
  | "mcpPrompt"
  | "search"
  | "indexItem"
  | "service"
  | "taskCompleted";

export interface PluginItemMeta {
  colorModel?: string;
  colorSpace?: string;
  hasAlpha?: boolean;
  aspectRatio?: string;
  orientation?: "landscape" | "portrait" | "square" | string;
  bitDepth?: number;
  animated?: boolean;
  exifMake?: string;
  exifModel?: string;
  exifDate?: string;
  megapixels?: string;
  duration?: number;
  bitrate?: number;
  sampleRate?: number;
  channels?: number;
  [key: string]: unknown;
}

export interface PluginItem {
  id: string;
  name: string;
  filename: string;
  extension: string;
  mimeType: string;
  size: number;
  width: number;
  height: number;
  hasThumbnail?: boolean;
  dominantColor?: string;
  palette?: string[] | null;
  meta?: PluginItemMeta | null;
  note?: string;
  url?: string;
  rating?: number;
  prompt?: string;
  tags?: string[] | null;
  folders?: string[] | null;
  filePath: string;
  itemPath?: string;
  fileUrl?: string;
  originalUrl?: string;
  thumbnailUrl?: string;
  downloadUrl?: string;
  createdAt?: number;
  importedAt?: number;
  updatedAt?: number;
  content?: string;
  [key: string]: unknown;
}

export interface PluginFolder {
  id: string;
  name: string;
  parentId?: string;
  itemCount?: number;
}

export type PluginActionTarget = "file" | "folder" | "general" | "multi";

export interface PluginActionContext {
  target?: PluginActionTarget;
  item?: PluginItem;
  items?: PluginItem[];
  folder?: PluginFolder | null;
}

export interface PluginAction {
  id: string;
  title: string;
  icon?: string;
  extensions?: string[];
  disabled?: boolean;
  target?: PluginActionTarget;
  items?: PluginAction[];
}

export interface ResolveUrlInput {
  url: string;
}

export interface PluginUrlResolveItem {
  url: string;
  candidates?: string[];
  sourceUrl?: string;
  name?: string;
  tags?: string[];
}

export interface PluginUrlResolution {
  url?: string;
  candidates?: string[];
  sourceUrl?: string;
  name?: string;
  tags?: string[];
  folderName?: string;
  items?: PluginUrlResolveItem[];
}

export interface InspectRow {
  label: string;
  value: string;
  copyable?: boolean;
}

export interface InspectTextBlock {
  title?: string;
  text: string;
}

export interface InspectSection {
  title: string;
  rows?: InspectRow[];
  textBlocks?: InspectTextBlock[];
  actions?: PluginAction[];
}

export interface InspectResult {
  sections: InspectSection[];
}

export interface InspectInput {
  item: PluginItem;
}

export interface ThumbnailInput {
  filePath: string;
  mimeType: string;
  item?: PluginItem;
}

export interface ThumbnailResult {
  imagePath?: string;
  imageBase64?: string;
  width?: number;
  height?: number;
  cleanup?: boolean;
}

export interface HostScene3DThumbnailOptions {
  width?: number;
  height?: number;
  yaw?: number;
  pitch?: number;
  distance?: number;
  grid?: boolean;
  background?: string;
}

export interface Scene3DTexture {
  width: number;
  height: number;
  rgba?: string;
  image?: string;
}

export interface Scene3DPrimitive {
  vertices: number[];
  indices: number[];
  baseColor: [number, number, number, number];
  textureIndex: number;
}

export interface Scene3DData {
  primitives: Scene3DPrimitive[];
  textures?: Scene3DTexture[];
  meshCount: number;
  vertexCount: number;
  triangleCount: number;
  materialCount: number;
  boundsMin: [number, number, number];
  boundsMax: [number, number, number];
}

export interface HostMediaAPI {
  extractVideoFrame(filePath: string): { imageBase64: string; base64: string; mimeType: string; width: number; height: number } | null;
  extractVideoThumbnail?(filePath: string): { ok?: boolean; width: number; height: number } | null;
}

export interface HostFetchInit {
  method?: string;
  headers?: Record<string, string>;
  body?: string;
  redirect?: "follow" | "error" | "manual";
  signal?: AbortSignal;
}

export interface HostSettings {
  get(key: string): string;
  get(key: string, fallback: string): string;
}

export interface HostStorageAPI {
  get(key: string): string | null;
  set(key: string, value: string): void;
  remove(key: string): void;
  keys(prefix?: string): string[];
  getAll(prefix?: string): Record<string, string>;
  setMany(entries: Record<string, string>): void;
  clear(prefix?: string): void;
}

export interface HostSQLiteExecResult {
  rowsAffected: number;
  lastInsertId: number;
}

export interface HostSQLiteDB {
  exec(sql: string, params?: unknown[]): HostSQLiteExecResult;
  query<T = Record<string, unknown>>(sql: string, params?: unknown[]): T[];
  queryOne<T = Record<string, unknown>>(sql: string, params?: unknown[]): T | null;
  batch(ops: Array<{ sql: string; params?: unknown[] }>): { rowsAffected: number };
  path(): string;
}

export interface HostSQLiteAPI {
  open(name?: string | { name?: string; scope?: "library" | "global" }, opts?: { scope?: "library" | "global" }): HostSQLiteDB;
  float32ToBlob(vec: number[] | Float32Array): Uint8Array;
  blobToFloat32(blob: Uint8Array | ArrayBuffer): number[];
}

export interface HostFSStat {
  size: number;
  isDir: boolean;
  modTime: number;
}

export interface HostFSAPI {
  dataDir(): string;
  libraryDataDir(): string;
  readFile(path: string): Uint8Array;
  readRange?(path: string, offset: number, length: number): ArrayBuffer;
  readText(path: string): string;
  writeFile(path: string, data: Uint8Array | ArrayBuffer | string): void;
  writeText(path: string, text: string): void;
  exists(path: string): boolean;
  stat(path: string): HostFSStat;
  mkdir(path: string): void;
  readdir(path: string): string[];
  remove(path: string): void;
}

export interface HostLibraryImportRequest {
  base64?: string;
  bytes?: ArrayBuffer | ArrayBufferView;
  filename?: string;
  name?: string;
  prompt?: string;
  note?: string;
  tags?: string[];
}

export interface HostLibraryAPI {
  activePath(): string;
  listItems(opts?: { limit?: number; offset?: number; query?: string }): { items: PluginItem[]; total: number };
  getItem(id: string): PluginItem | null;
  getItems?(ids: string[]): Record<string, PluginItem>;
  importItem(req: HostLibraryImportRequest): PluginItem;
  createItemVersion?(req: { parentId: string; base64?: string; bytes?: ArrayBuffer | ArrayBufferView; filename?: string; name?: string; prompt?: string; note?: string }): PluginItem;
}

export interface PluginServiceInfo {
  id: string;
  name: string;
  version: string;
  capabilities?: string[];
  hasService: boolean;
}

export interface HostPluginsAPI {
  list(capability?: string): PluginServiceInfo[];
  has(idOrCapability: string): boolean;
  call<T = unknown>(idOrCapability: string, method: string, args?: Record<string, unknown>): T;
}

export interface HostMLAPI {
  status(): Record<string, unknown>;
  selectModel(modelId: string): boolean;
  downloadModel(mirrorUrl?: string): boolean;
  cancelDownload(): void;
  deleteModel(): boolean;
  ensureLoaded(): boolean;
  embedText(text: string): number[];
  embedImage(imagePath: string): number[];
  embedComposed(imagePath: string, text: string): number[];
}

export type AIProviderProtocol = "openai" | "gemini" | "anthropic";
export type AIModelCapability = "chat" | "vision" | "image" | "video" | "embedding";

export interface AIModelConfig {
  id: string;
  name?: string;
  capabilities?: AIModelCapability[];
  enabled: boolean;
}

export interface AIProviderSummary {
  id: string;
  name: string;
  protocol: AIProviderProtocol;
  baseUrl: string;
  configured: boolean;
  enabled: boolean;
  useProxy?: boolean;
  timeoutSeconds?: number;
  models: AIModelConfig[];
}

export interface AIModelSummary {
  ref: string;
  providerId: string;
  providerName: string;
  protocol: AIProviderProtocol;
  modelId: string;
  name: string;
  capabilities: AIModelCapability[];
  isDefault?: boolean;
}

export interface AIDefaultModels {
  chat?: string;
  image?: string;
  video?: string;
  embedding?: string;
}

export interface AIInlineImage {
  base64: string;
  mimeType?: string;
}

export interface AIChatMessage {
  role: "system" | "user" | "assistant";
  content: string;
  itemIds?: string[];
  images?: AIInlineImage[];
}

export interface AIChatRequest {
  providerId?: string;
  model?: string;
  system?: string;
  messages: AIChatMessage[];
  temperature?: number;
  maxTokens?: number;
}

export interface AIChatResponse {
  text: string;
  providerId: string;
  model: string;
  usage?: Record<string, unknown>;
}

export interface AIGenerateImageRequest {
  providerId?: string;
  model?: string;
  prompt: string;
  aspectRatio?: string;
  resolution?: string;
  size?: string;
  quality?: string;
  background?: string;
  outputFormat?: string;
  inputFidelity?: string;
  referenceItemIds?: string[];
  referenceImages?: AIInlineImage[];
  saveToLibrary?: boolean;
  name?: string;
  note?: string;
  tags?: string[];
}

export interface AIGenerateImageResponse {
  providerId: string;
  model: string;
  size?: string;
  mimeType: string;
  base64?: string;
  itemId?: string;
  item?: PluginItem;
}

export interface AIGenerateVideoRequest {
  providerId?: string;
  model?: string;
  prompt: string;
  aspectRatio?: string;
  resolution?: string;
  duration?: number;
  generateAudio?: boolean;
  referenceItemIds?: string[];
  referenceImages?: AIInlineImage[];
  saveToLibrary?: boolean;
  name?: string;
  note?: string;
  tags?: string[];
}

export interface AIGenerateVideoResponse {
  providerId: string;
  model: string;
  size?: string;
  mimeType: string;
  base64?: string;
  itemId?: string;
  item?: PluginItem;
}

export interface AIProxyRequest {
  providerId: string;
  path: string;
  method?: string;
  headers?: Record<string, string>;
  body?: unknown;
}

export interface AIProxyResponse {
  status: number;
  headers?: Record<string, string>;
  body: string;
  json?: unknown;
}

export interface HostAIAPI {
  listProviders(): AIProviderSummary[];
  listModels(opts?: AIModelCapability | { capability?: AIModelCapability; providerId?: string }): {
    models: AIModelSummary[];
    defaults: AIDefaultModels;
  };
  chat(req: AIChatRequest): Promise<AIChatResponse>;
  generateImage(req: AIGenerateImageRequest): Promise<AIGenerateImageResponse>;
  generateVideo(req: AIGenerateVideoRequest): Promise<AIGenerateVideoResponse>;
  request(req: AIProxyRequest): Promise<AIProxyResponse>;
}

export interface Headless2DCommand {
  type: "dotGrid" | "lineGrid" | "rect" | "roundRect" | "image" | "circle" | "line" | "bezier" | "stroke" | "polyline" | "text" | "badge";
  [key: string]: unknown;
}

export interface Headless2DSceneSpec {
  width?: number;
  height?: number;
  worldRect?: { x: number; y: number; w: number; h: number };
  maxWidth?: number;
  maxHeight?: number;
  maxScale?: number;
  background?: string;
  format?: "png" | "jpeg";
  jpegQuality?: number;
  maxBytes?: number;
  commands: Headless2DCommand[];
}

export interface Headless2DRenderResult {
  base64: string;
  mimeType: string;
  width: number;
  height: number;
  scale: number;
  offsetX: number;
  offsetY: number;
  worldRect?: { x: number; y: number; w: number; h: number };
}

export interface PluginTask {
  id: string;
  pluginId: string;
  kind: "ai.chat" | "ai.generateImage" | "ai.generateVideo" | "ai.request" | "service" | (string & {});
  status: "running" | "completed" | "failed" | "cancelled";
  label?: string;
  meta?: Record<string, unknown>;
  result?: unknown;
  error?: string;
  onCompleteHook?: string;
  applied?: boolean;
  acked?: boolean;
  createdAt: number;
  updatedAt: number;
  finishedAt?: number;
}

export interface PluginTaskStartRequest {
  kind: "ai.chat" | "ai.generateImage" | "ai.generateVideo" | "ai.request" | "service";
  label?: string;
  args?: Record<string, unknown>;
  meta?: Record<string, unknown>;
  onCompleteHook?: string;
}

export interface HostTasksAPI {
  start(req: PluginTaskStartRequest): PluginTask;
  list(opts?: string | { status?: string; includeAcked?: boolean }): PluginTask[];
  get(id: string): PluginTask | null;
  updateMeta(id: string, meta: Record<string, unknown>): PluginTask;
  ack(id: string): { ok: boolean };
  cancel(id: string): { ok: boolean };
}

export interface HostRenderAPI {
  render2D(spec: Headless2DSceneSpec): Headless2DRenderResult;
  render3D(
    scene: Scene3DData,
    options?: HostScene3DThumbnailOptions
  ): { base64: string; mimeType: string; width: number; height: number };
  render3DScene(
    scene: Scene3DData,
    options?: HostScene3DThumbnailOptions
  ): { base64: string; mimeType: string; width: number; height: number };
}

export interface PluginMCPContentBlock {
  type: "text" | "image";
  text?: string;
  data?: string;
  mimeType?: string;
}

export interface PluginMCPToolResult {
  content?: PluginMCPContentBlock[];
  isError?: boolean;
  error?: string;
}

export interface PluginHost {
  fetch(input: string | URL, init?: HostFetchInit): Promise<Response>;
  settings: HostSettings;
  storage?: HostStorageAPI;
  spawn(command: string, args?: string[]): string;
  platformOpen?(url: string): void;
  media?: HostMediaAPI;
  sqlite?: HostSQLiteAPI;
  fs?: HostFSAPI;
  library?: HostLibraryAPI;
  ml?: HostMLAPI;
  ai?: HostAIAPI;
  render?: HostRenderAPI;
  tasks?: HostTasksAPI;
  plugins?: HostPluginsAPI;
  log(message: string, detail?: string): void;
  log(level: PluginLogLevel, message: string, detail?: string): void;
}

export type PluginLogLevel = "trace" | "debug" | "info" | "warn" | "error";

export interface PluginHooks {
  resolveUrl?(input: ResolveUrlInput): Promise<PluginUrlResolution | null> | PluginUrlResolution | null;
  inspect?(input: InspectInput): Promise<InspectResult | null> | InspectResult | null;
  actions?(input: PluginActionContext): Promise<PluginAction[]> | PluginAction[];
  runAction?(input: PluginActionContext & { id: string }): Promise<unknown> | unknown;
  thumbnail?(input: ThumbnailInput): Promise<ThumbnailResult | null> | ThumbnailResult | null;
}

export interface PluginDefinition extends PluginHooks {
  manifest?: PluginManifest;
}

export interface PluginUIAssetResponse {
  id: string;
  name: string;
  filename: string;
  mimeType: string;
  bodyBase64: string;
}

export interface PluginUISaveAssetRequest {
  mode: "create" | "replace" | "variant" | "page";
  filename: string;
  bodyBase64: string;
  prompt?: string;
  note?: string;
}

export interface PluginUIThemePalette {
  dark: boolean;
  colors: {
    bg: string;
    sidebar: string;
    surface: string;
    surface2: string;
    text: string;
    muted: string;
    faint: string;
    hairline: string;
    hover: string;
    press: string;
    accent: string;
    onAccent: string;
    danger: string;
    warning: string;
    info: string;
  };
  radius: {
    button: number;
    menu: number;
    pill: number;
  };
}

export interface PluginUIThemeResponse {
  mode: "system" | "light" | "dark" | (string & {});
  light: PluginUIThemePalette;
  dark: PluginUIThemePalette;
}

export interface PluginUISaveAssetResponse {
  ok: boolean;
  id: string;
  item?: PluginItem;
}

export interface PluginUINetworkRequest {
  url: string;
  method?: "GET" | "POST" | "PUT" | "DELETE" | "PATCH";
  headers?: Record<string, string>;
  bodyBase64?: string;
}

export interface PluginUINetworkResponse {
  status: number;
  contentType: string;
  bodyBase64: string;
}

export interface PluginUISettingResponse {
  value: string;
}

export type GpuHandle = number;

export interface GpuShaderDesc {
  wgsl: string;
  label?: string;
}

export interface GpuBufferDesc {
  size?: number;
  usage: "vertex" | "index" | "uniform" | "storage";
  data?: ArrayBuffer | ArrayBufferView;
}

export interface GpuTextureDesc {
  width: number;
  height: number;
  format?: "rgba8" | "bgra8";
  mipmaps?: boolean;
}

export interface GpuSamplerDesc {
  filter?: "linear" | "nearest";
  address?: "clamp" | "repeat";
}

export interface GpuPipelineDesc {
  shader: GpuShaderDesc | GpuHandle;
  vertexEntry?: string;
  fragmentEntry?: string;
  blend?: "opaque" | "alpha" | "premultiplied" | "additive" | "multiply";
  topology?: "triangle-list" | "triangle-strip" | "line-list";
  cull?: "none" | "front" | "back";
  depthTest?: boolean;
  depthWrite?: boolean;
}

export interface GpuBindGroupEntry {
  binding: number;
  buffer?: GpuHandle;
  texture?: GpuHandle;
  sampler?: GpuHandle;
}

export interface GpuStageLayer {
  texture: GpuHandle;
  x?: number;
  y?: number;
  width?: number;
  height?: number;
  opacity?: number;
  visible?: boolean;
  blend?: "normal" | "multiply" | "screen" | "additive";
}

export interface GpuStageState {
  width: number;
  height: number;
  checkerboard?: boolean;
  background?: [number, number, number, number];
  layers: GpuStageLayer[];
}

export type GpuCommand =
  | { op: "clear"; color: [number, number, number, number] }
  | { op: "setPipeline"; pipeline: GpuHandle }
  | { op: "setBindGroup"; index: number; group: GpuHandle }
  | { op: "setVertexBuffer"; slot: number; buffer: GpuHandle }
  | { op: "setIndexBuffer"; buffer: GpuHandle; format?: "uint16" | "uint32" }
  | { op: "draw"; vertexCount: number; instanceCount?: number; firstVertex?: number }
  | { op: "drawIndexed"; indexCount: number; instanceCount?: number; firstIndex?: number };

export interface NativeGpuAPI {
  createShader(desc: GpuShaderDesc | string): GpuHandle;
  createPipeline(desc: GpuPipelineDesc): GpuHandle;
  createBuffer(desc: GpuBufferDesc): GpuHandle;
  writeBuffer(handle: GpuHandle, offset: number, data: ArrayBuffer | ArrayBufferView): void;
  createTexture(desc: GpuTextureDesc, rgba?: ArrayBuffer | ArrayBufferView): GpuHandle;
  createSampler(desc?: GpuSamplerDesc): GpuHandle;
  createBindGroup(pipeline: GpuHandle, groupIndex: number, entries: GpuBindGroupEntry[]): GpuHandle;
  release(handle: GpuHandle): void;
  setStage(stage: GpuStageState): void;
  resetViewport(): void;
  submit(commands: GpuCommand[]): void;
  requestRender(): void;
  loadItemTexture?(itemId: string, kind?: "thumbnail" | "original"): Promise<NativeDecodedTexture>;
  setCanvas2D?(scene: Record<string, unknown> | null): void;
}

export interface NativeDecodedTexture {
  width: number;
  height: number;
  texture: GpuHandle;
}

export interface NativeCodecAPI {
  decodeImage(bytes: ArrayBuffer | ArrayBufferView): Promise<NativeDecodedTexture>;
}

export interface NativeUIOption {
  value: string;
  label?: string;
}

export interface NativeUINode {
  type:
    | "window"
    | "root"
    | "hud"
    | "panel"
    | "capsule"
    | "sidebarHeader"
    | "navItem"
    | "iconButton"
    | "card"
    | "box"
    | "column"
    | "row"
    | "scroll"
    | "spacer"
    | "divider"
    | "text"
    | "badge"
    | "button"
    | "toggle"
    | "input"
    | "textarea"
    | "select"
    | "image"
    | "video"
    | "audio"
    | "overlay"
    | "asciiRipple";
  testId?: string;
  title?: string;
  text?: string;
  subtext?: string;
  playLabel?: string;
  pauseLabel?: string;
  controls?: boolean;
  icon?: string;
  actionIcon?: string;
  count?: string;
  actionId?: string;
  placeholder?: string;
  value?: string | number;
  src?: string;
  fit?: "contain" | "cover";
  seed?: string;
  refItemId?: string;
  nodeId?: string;
  nodeW?: number;
  nodeH?: number;
  clip?: boolean;
  options?: NativeUIOption[];
  checked?: boolean;
  disabled?: boolean;
  active?: boolean;
  wrap?: boolean;
  selectable?: boolean;
  align?: "start" | "between" | "stretch";
  position?: "left" | "right" | "top-left" | "top-center" | "top-right" | "bottom-left" | "bottom-center" | "bottom-right";
  width?: number;
  height?: number;
  minWidth?: number;
  maxWidth?: number;
  maxHeight?: number;
  flexGrow?: number;
  radius?: number;
  gap?: number;
  padding?: number;
  fontSize?: number;
  weight?: "regular" | "medium" | "semibold" | "bold";
  tone?: "default" | "muted" | "faint" | "accent";
  variant?: "ghost" | "secondary" | "primary";
  bind?: string;
  worldX?: number;
  worldY?: number;
  worldW?: number;
  worldH?: number;
  offsetX?: number;
  offsetY?: number;
  minZoom?: number;
  anchor?: "top-left" | "top-center" | "bottom-center";
  clampViewport?: boolean;
  children?: NativeUINode[];
}

export interface NativeResourcePickerOptions {
  mode?: "floating" | "window";
  title?: string;
  context?: string;
}

export interface NativeAppState {
  theme: "light" | "dark";
  dark: boolean;
  lightTheme: string;
  darkTheme: string;
  accentColor: string;
  motionMode: "default" | "enabled" | "reduced";
  enableTransitions: boolean;
  reducedMotion: boolean;
  uiStyleMode: "default" | "native";
  shellLayout: "plain" | "inset" | "framed";
  sidebarOpen: boolean;
  sidebarWidth: number;
  inspectorOpen: boolean;
  inspectorWidth: number;
  language: string;
  libraryName: string;
  libraryPath: string;
  isMobile: boolean;
  resourcePickerOpen: boolean;
  resourcePickerWindowOpen: boolean;
}

export interface NativeAppAPI {
  getState(): NativeAppState;
}

export interface NativeUIAPI {
  render(node: NativeUINode | null): void;
  clear(): void;
  renderStage?(node: NativeUINode | null): void;
  clearStage?(): void;
  renderSidebar?(node: NativeUINode | null): void;
  clearSidebar?(): void;
  renderInspector?(node: NativeUINode | null): void;
  clearInspector?(): void;
  renderHeader?(
    header: NativeUINode | { content?: NativeUINode | null; actions?: NativeUINode | null } | null,
    actions?: NativeUINode | null
  ): void;
  clearHeader?(): void;
  setImage?(id: string, data: ArrayBuffer | ArrayBufferView | string | null): void;
  clearImage?(id: string): void;
  openResourcePicker?(opts?: NativeResourcePickerOptions): void;
  toggleResourcePicker?(opts?: NativeResourcePickerOptions): void;
  closeResourcePicker?(): void;
}

export interface NativeAssetSaveRequest {
  mode: "create" | "replace" | "variant" | "page";
  filename: string;
  bytes?: ArrayBuffer | ArrayBufferView;
  bodyBase64?: string;
  prompt?: string;
  note?: string;
}

export interface NativeAssetsAPI {
  current(): PluginItem;
  size?(): number;
  readBytes(offset?: number, length?: number): Promise<ArrayBuffer>;
  readText?(maxBytes?: number): Promise<string>;
  readThumbBytes(): Promise<ArrayBuffer | null>;
  save?(req: NativeAssetSaveRequest): Promise<PluginUISaveAssetResponse>;
}

export interface NativeStorageAPI {
  get(key: string): Promise<string | null>;
  set(key: string, value: string): Promise<void>;
  remove(key: string): Promise<void>;
  keys?(prefix?: string): Promise<string[]>;
  getAll?(prefix?: string): Promise<Record<string, string>>;
  setMany?(entries: Record<string, string>): Promise<void>;
  clear?(prefix?: string): Promise<void>;
  getJSON?<T = unknown>(key: string): Promise<T | null>;
  setJSON?<T = unknown>(key: string, value: T): Promise<void>;
}

export interface NativeViewportDimensions {
  width: number;
  height: number;
}

export interface NativeViewportState {
  stageWidth: number;
  stageHeight: number;
  naturalWidth: number;
  naturalHeight: number;
  zoom: number;
  offsetX: number;
  offsetY: number;
  rotation: number;
}

export interface NativeViewportAPI {
  setImage(bytes: ArrayBuffer | ArrayBufferView): Promise<NativeViewportDimensions>;
  setRGBA(width: number, height: number, rgba: ArrayBuffer | ArrayBufferView): void;
  setFile(path: string, thumbPath?: string, width?: number, height?: number): void;
  clear(): void;
  setNaturalSize(width: number, height: number): void;
  reset(): void;
  zoomTo(zoom: number): void;
  state(): NativeViewportState;
}

export interface NativeViewportEvent {
  type:
    | "resize"
    | "viewport"
    | "pointerDown"
    | "pointerMove"
    | "pointerUp"
    | "pointerLeave"
    | "wheel"
    | "pinch"
    | "pan"
    | "rotation"
    | "doubleClick"
    | "action"
    | "shortcut"
    | "appStateChanged"
    | "resourcePicked"
    | "dropItems"
    | "dropFiles"
    | "contextMenu"
    | "previewOpened"
    | "previewClosed"
    | "previewStateChanged"
    | "storageChanged";
  keys?: string[];
  itemId?: string;
  open?: boolean;
  width?: number;
  height?: number;
  x?: number;
  y?: number;
  deltaX?: number;
  deltaY?: number;
  tx?: number;
  ty?: number;
  vx?: number;
  vy?: number;
  zoom?: number;
  scale?: number;
  angle?: number;
  velocity?: number;
  button?: "left" | "right" | "middle" | "none";
  clicks?: number;
  touchpad?: boolean;
  pressure?: number;
  hasTablet?: boolean;
  isEraser?: boolean;
  phase?: "began" | "changed" | "ended" | "cancelled" | "none";
  shift?: boolean;
  ctrl?: boolean;
  alt?: boolean;
  meta?: boolean;
  actionId?: string;
  key?: string;
  scope?: string;
  value?: unknown;
}

export interface NativeScene3DInfo {
  meshCount: number;
  vertexCount: number;
  triangleCount: number;
  materialCount: number;
}

export interface NativeScene3DOptions {
  grid?: boolean;
  wireframe?: boolean;
  autoRotate?: boolean;
}

export interface NativeScene3DAPI {
  setScene(scene: Scene3DData): NativeScene3DInfo;
  setOptions(options: NativeScene3DOptions): void;
  resetCamera(): void;
}

export interface NativeCameraState {
  x: number;
  y: number;
  zoom: number;
}

export interface NativeGesturesAPI {
  applyWheel(camera: NativeCameraState, event: NativeViewportEvent): NativeCameraState;
  applyPinch(camera: NativeCameraState, event: NativeViewportEvent): NativeCameraState;
  zoomAround(camera: NativeCameraState, sx: number, sy: number, factor: number): NativeCameraState;
}

export interface NativeShortcutBinding {
  key?: string;
  id?: string;
  actionId: string;
  when?: "notEditing" | "auto" | "always";
  repeat?: boolean;
  yieldsToMenu?: boolean;
}

export interface NativeShortcutScopeOptions {
  scope?: string;
  priority?: number;
  active?: boolean;
  bindings: NativeShortcutBinding[];
}

export interface NativeShortcutsAPI {
  register(input: NativeShortcutBinding[] | NativeShortcutScopeOptions): void;
  setScope(
    scope: string,
    bindings: NativeShortcutBinding[],
    opts?: { priority?: number; active?: boolean }
  ): void;
  setActiveScopes(scopes: string[]): void;
  enableScope(scope: string, enabled?: boolean): void;
  clear(scope?: string): void;
  getAccelerator(shortcutId: string): string;
}

export interface NativePreviewAPI {
  open(itemId: string): void;
  close(): void;
  isOpen(): boolean;
  activeItemId(): string;
}

export interface NativePluginContext {
  item: PluginItem;
  gpu: NativeGpuAPI;
  codec: NativeCodecAPI;
  scene3d: NativeScene3DAPI;
  viewport: NativeViewportAPI;
  gestures?: NativeGesturesAPI;
  shortcuts?: NativeShortcutsAPI;
  preview?: NativePreviewAPI;
  app?: NativeAppAPI;
  ui: NativeUIAPI;
  assets: NativeAssetsAPI;
  storage?: NativeStorageAPI;
  sqlite?: HostSQLiteAPI;
  fs?: HostFSAPI;
  library?: HostLibraryAPI;
  ml?: HostMLAPI;
  ai?: HostAIAPI;
  render?: HostRenderAPI;
  tasks?: HostTasksAPI;
  plugins?: HostPluginsAPI;
  settings: HostSettings;
  log(level: PluginLogLevel, message: string, detail?: string): void;
  setStatus(text: string): void;
}

export interface NativePluginHooks {
  onEvent?(event: NativeViewportEvent): void | Promise<void>;
  onFrame?(dt: number, width: number, height: number): void;
  onUnmount?(): void;
}

export type NativePluginMount = (ctx: NativePluginContext) => NativePluginHooks | void | Promise<NativePluginHooks | void>;

declare global {
  // eslint-disable-next-line no-var
  var host: PluginHost;
}
