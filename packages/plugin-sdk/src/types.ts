export type PluginKind = "preview" | "metadata" | "resolver" | "action";

export type NativeRenderer =
  | "markdown"
  | "audio"
  | "video"
  | "image"
  | "psd"
  | "prompt"
  | (string & {});

export interface PluginPermissions {
  assets?: ("read" | "write")[];
  network?: string[];
  process?: string[];
  openExternal?: boolean;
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
  type?: "text" | "select";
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
  ui?: {
    panels?: PluginUIEntry[];
    windows?: PluginUIEntry[];
    inspector?: Array<{ id: string; type: "window"; title: string; window: string }>;
    rail?: Array<{ id: string; type: "window"; title: string; window: string; icon?: string }>;
  };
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
  | "settingOptions";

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

export type PluginActionTarget = "file" | "folder" | "general";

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
  imagePath: string;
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

export interface HostScene3DAPI {
  renderThumbnail(filePath: string, options?: HostScene3DThumbnailOptions): ThumbnailResult | null;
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

export interface PluginHost {
  fetch(input: string | URL, init?: HostFetchInit): Promise<Response>;
  settings: HostSettings;
  spawn(command: string, args?: string[]): string;
  platformOpen?(url: string): void;
  scene3d?: HostScene3DAPI;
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
}

export interface NativeDecodedTexture {
  width: number;
  height: number;
  texture: GpuHandle;
}

export interface NativeLayeredDocumentLayer {
  index: number;
  name: string;
  visible: boolean;
  opacity: number;
  blendMode: string;
  x: number;
  y: number;
  width: number;
  height: number;
  hasPixels: boolean;
}

export interface NativeLayeredDocument {
  handle: GpuHandle;
  width: number;
  height: number;
  depth: number;
  colorMode: string;
  hasPixelLayers: boolean;
  layers: NativeLayeredDocumentLayer[];
}

export interface NativeLayerOverride {
  index: number;
  visible?: boolean;
  opacity?: number;
}

export interface NativeCodecAPI {
  decodeImage(bytes: ArrayBuffer | ArrayBufferView): Promise<NativeDecodedTexture>;
  decodeCurrentAsset(): Promise<NativeDecodedTexture>;
  openLayeredDocument(): Promise<NativeLayeredDocument>;
  compositeDocument(handle: GpuHandle, overrides?: NativeLayerOverride[]): Promise<boolean>;
}

export interface NativeUIOption {
  value: string;
  label?: string;
}

export interface NativeUINode {
  type:
    | "window"
    | "root"
    | "panel"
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
    | "image";
  title?: string;
  text?: string;
  subtext?: string;
  actionId?: string;
  placeholder?: string;
  value?: string | number;
  src?: string;
  fit?: "contain" | "cover";
  options?: NativeUIOption[];
  checked?: boolean;
  disabled?: boolean;
  active?: boolean;
  wrap?: boolean;
  selectable?: boolean;
  align?: "start" | "between" | "stretch";
  position?: "left" | "right";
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
  children?: NativeUINode[];
}

export interface NativeUIAPI {
  render(node: NativeUINode | null): void;
  clear(): void;
  setImage?(id: string, data: ArrayBuffer | ArrayBufferView | string | null): void;
  clearImage?(id: string): void;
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
  readBytes(offset?: number, length?: number): Promise<ArrayBuffer>;
  readThumbBytes(): Promise<ArrayBuffer | null>;
  save?(req: NativeAssetSaveRequest): Promise<PluginUISaveAssetResponse>;
}

export interface NativeStorageAPI {
  get(key: string): Promise<string | null>;
  set(key: string, value: string): Promise<void>;
  remove(key: string): Promise<void>;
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
  setCurrentAsset(): Promise<NativeViewportDimensions>;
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
    | "action";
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
  phase?: "began" | "changed" | "ended" | "cancelled" | "none";
  shift?: boolean;
  ctrl?: boolean;
  alt?: boolean;
  meta?: boolean;
  actionId?: string;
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
  loadCurrentAsset(): Promise<NativeScene3DInfo>;
  setOptions(options: NativeScene3DOptions): void;
  resetCamera(): void;
}

export interface NativePluginContext {
  item: PluginItem;
  gpu: NativeGpuAPI;
  codec: NativeCodecAPI;
  scene3d: NativeScene3DAPI;
  viewport: NativeViewportAPI;
  ui: NativeUIAPI;
  assets: NativeAssetsAPI;
  storage?: NativeStorageAPI;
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
