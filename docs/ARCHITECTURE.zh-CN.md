<p align="center">
  <a href="ARCHITECTURE.md">English</a> · <strong>简体中文</strong>
</p>

# BowerBird 技术架构文档

本文档详细说明多模块仓库结构、桌面与移动端统一的 NSGo `v0.4.0` 架构、插件系统、跨平台原生拖拽导出、数据与存储规范以及构建打包细节。快速上手与常用命令请见 [README.zh-CN.md](../README.zh-CN.md)。

## 架构总览

BowerBird 采用 **3 个 Go Module 组成的工作区** 与 **pnpm JS/TS Monorepo** 并行的组织方式：

- **桌面端主模块（根目录 `bowerbird`，Go `1.27`）**
  - **主线 UI 外壳 — NSGo `v0.4.0`**：位于 `cmd/bowerbird/` 与 `internal/nsapp/`。基于 NSGo 原生组件树与细粒度 Signal 状态管理，提供 `ui.SidebarShell` / `SidebarShellInset`、macOS 26+ Liquid Glass 外观、多窗口（`desktop.OpenWindow`）、原生 `core.Video` + `nsgo/audio`、系统 QuickLook，以及通过 `nsgocore.WebSchemeRequest` 承载隔离插件预览。
  - **跨界面后端核心（`core/`）**：通过 `core.Host` 接口（`core/host.go`）与具体 UI 运行时完全解耦，零 UI 框架依赖。负责 `.library` SQLite 索引（纯 Go `modernc.org/sqlite`）、SHA-256 去重、统一查询引擎（`QueryWorkspaceIndexContext`）、感知色板提取与 EXIF 解析、本地资产流式服务（`asset_server.go`）、浏览器扩展本地 REST API（`api_server.go`，监听 `127.0.0.1:41595`）、移动端局域网 HTTP + WebSocket API（`mobile_api.go` + mDNS `zeroconf`）以及平台原生拖拽/剪贴板桥接。
  - **旧版桌面端外壳（过渡期保留）**：`main_mygo.go`、`internal/app/`、`internal/player/` 与 `mygo.json`（`github.com/egoist/mygo v0.10.0`），在发布流水线完全切换至 NSGo 前暂作保留。
- **跨端共享模块（`shared/`，`github.com/owocc/bowerbird/shared`）**
  - **仅依赖** `github.com/nsgo-dev/nsgo v0.4.0`（零 SQLite、零 `moejs`、零 cgo），确保移动端构建纯净轻量。
  - 提供桌面与移动端唯一的主题预设与解析引擎（`shared/theme/`），以及共享的无头布局计算与基础原生控件（`shared/uikit/`）。
- **移动端模块（`mobile-nsgo/`，`github.com/owocc/bowerbird/mobile-nsgo`）**
  - 基于 NSGo `v0.4.0` 的 Go 应用，运行在轻量 Kotlin Android 宿主中（`mobile-nsgo/android/`，Android SDK 36、`minSdk` 28，集成 Keystore、NSD 局域网发现、系统分享接入与 Deep Link）。
  - 直接复用 `shared/theme` 与 `shared/uikit`，通过桌面端 `/api/v1` HTTP + WebSocket 协议通信。
- **JS/TS 配套应用与包（`pnpm-workspace.yaml`）**
  - `extension/`：基于 **WXT**（MV3/MV2）、**React 19** 与 **Tailwind CSS 4** 的多浏览器网页剪藏扩展。
  - `apps/marketplace/`：基于 **TanStack Start / Router**、**React 19**、**Vite 8** 与 **Tailwind CSS 4** 的插件市场，部署于 **Cloudflare Workers**。
  - `apps/docs/`：基于 **Astro 7**、**`@cloudflare/nimbus-docs`** 与 **Pagefind** 的开发者文档站点，部署于 **Cloudflare Workers**。
  - `packages/plugin-sdk/`：插件 TypeScript 类型定义与清单校验器（`@bowerbird/plugin-sdk`）。
  - `packages/ui/`：浏览器扩展共用的 React 组件库（`@workspace/ui`）。

## 项目结构

```text
├── cmd/bowerbird/                    # 主线 NSGo v0.4.0 桌面端入口
│   ├── main.go                       # nsgo.Run(...) 启动与服务装配
│   ├── nsgo.yaml                     # NSGo 应用清单（id、图标、url_schemes、构建输出）
│   └── assets/                       # 内嵌应用图标与托盘图标
├── core/                             # 与 UI 解耦的 Go 后端核心
│   ├── models.go                     # 领域模型（Item、ImageMeta、Folder、Tag、LibraryInfo）
│   ├── library.go                    # SQLite 索引、导入流水线、文件夹/标签/回收站 CRUD
│   ├── query_engine.go               # 统一工作区查询、筛选与排序引擎
│   ├── color_extractor.go            # 感知调色板量化器与 EXIF/图片元数据解析
│   ├── asset_server.go               # 为原图、缩略图与系统图标提供本地 HTTP 流式服务
│   ├── api_server.go                 # 供浏览器扩展调用的本地 REST API（127.0.0.1:41595）
│   ├── mobile_api.go                 # 供 mobile-nsgo 调用的局域网 /api/v1 HTTP + WS API
│   ├── service.go                    # 应用服务门面
│   ├── host.go                       # 桌面运行时抽象（窗口、事件、对话框、拖拽）
│   └── drag_*.go                     # 原生拖拽与剪贴板（Darwin purego / Darwin cgo / Windows OLE）
├── internal/
│   ├── nsapp/                        # 主线 NSGo v0.4.0 桌面 UI 与 core.Host 实现
│   │   ├── host.go                   # 多窗口、托盘、菜单、全局快捷键、轻量模式
│   │   ├── workspace.go              # 细粒度 Signal 状态容器与异步查询调度
│   │   ├── view_main.go              # ui.SidebarShell / SidebarShellInset 根布局、拖入与快捷键
│   │   ├── view_sidebar.go           # 库切换器、智能视图、递归文件夹树
│   │   ├── view_header.go            # 搜索、排序、布局切换、缩放滑块、导入按钮
│   │   ├── view_gallery.go           # 虚拟化等比/网格画廊、多选与系统级拖拽
│   │   ├── view_inspector.go         # 单选/多选检查器与插件扩展区块
│   │   ├── view_preview.go           # 原生图片/视频/音频预览、QuickLook 与 WebView 插件预览
│   │   ├── view_secondary.go         # Setup、Settings、Logs 等独立窗口
│   │   ├── glass.go                  # macOS 26+ Liquid Glass 外观样式
│   │   ├── drag_preview.go           # 拖拽预览图 PNG 合成器
│   │   ├── plugin_preview_api.go     # NSGo 侧 bowerplugin:// 协议路由与 /_api/* Bridge
│   │   └── ui_*.go                   # 桌面端复用外壳、表单、弹窗与画廊子组件
│   ├── applogic/                     # 纯 Go 桌面业务辅助逻辑（筛选、历史、删除计划等）
│   ├── plugin/                       # 插件宿主（清单、moejs 沙箱、内置插件、UI 授权与会话隔离）
│   ├── i18n/                         # 中英文词典与系统语言检测
│   ├── win32/                        # Windows COM / OLE IDataObject 辅助封装
│   ├── app/                          # [旧版过渡] mygo/ui 桌面视图
│   ├── player/                       # [旧版过渡] mygo 音频/ffmpeg 视频解码内核
│   └── theme/                        # [旧版过渡] 桌面端主题封装
├── shared/                           # 桌面与移动端共用的独立 Go Module（仅依赖 NSGo v0.4.0）
│   ├── theme/                        # 单一 JSON 主题预设源与 Token 构建器
│   └── uikit/                        # 跨端共享的等比/网格布局计算器与 NSGo 基础控件
├── mobile-nsgo/                      # Android NSGo v0.4.0 应用 + Kotlin 宿主
├── extension/                        # WXT + React 19 多浏览器网页剪藏扩展
├── apps/
│   ├── marketplace/                  # TanStack Start + Cloudflare Workers 插件市场
│   └── docs/                         # Astro 7 + Nimbus Docs 开发者文档站点
├── packages/
│   ├── plugin-sdk/                   # @bowerbird/plugin-sdk 类型定义与校验工具
│   └── ui/                           # 浏览器扩展共用的 React 组件库（@workspace/ui）
├── main_mygo.go                      # [旧版过渡] mygo 桌面入口
└── mygo.json                         # [旧版过渡] mygo 构建打包配置
```

---

## 插件架构

宿主本体仅原生处理核心媒体（内置图片预览，以及 `internal/plugin/official.go` 中编译内置的 2 个核心播放插件：`official.audio-player` 与 `builtin.video`）。其余格式预览、元数据检视、工具窗口与 URL 解析器（如 Markdown、PSD、AI 提示词、Pinterest 等）均为**免构建外部插件**，通过 `bowerbird-lab/plugins` 仓库分发。

插件通过以下两种沙箱载体扩展能力（完整契约见 [PLUGIN_SYSTEM.md](PLUGIN_SYSTEM.md)）：

1. **隔离 WebView 页面**（`preview.entry`、`ui.windows`、`ui.panels`）：
   - 插件本地 HTML/JS/CSS/WASM 资源在不可信隔离会话中通过 `bowerplugin://localhost/<entry>` 加载（NSGo 侧由 `internal/nsapp/plugin_preview_api.go` 的 `servePluginSchemeRequest` 路由，旧版宿主由 `mygo.WebView` 承载）。
   - 支持透明背景及受控 `/_api/*` Bridge（`/_api/theme`、`/_api/settings/{key}`、`/_api/network`、`/_api/asset`、`/_api/asset/raw`、`/_api/asset/save`），受 `permissions` 声明与用户显式授权指纹（`UIGranted` SHA-256）保护。
2. **`moejs` 进程内沙箱 Hooks**（`main` + `hooks`）：
   - 免构建 `.js` / `.ts` 模块直接运行在内嵌的 `github.com/MoeForge/moejs` 引擎中（无 DOM 与 Node 进程，堆上限 256 MB、超时 60s）。
   - 支持 5 个标准钩子：`resolveUrl`、`inspect`（返回声明式 JSON 由宿主原生绘制）、`actions`、`runAction` 与 `thumbnail`。

---

## 原生拖拽导出到窗口之外

从原生画廊将素材拖出至外部应用（Finder、资源管理器、Figma、Photoshop、浏览器等）由 Go 侧通过 `core.StartNativeFilesDrag` / `LibraryManager.StartDragItems` 直接发起系统级拖拽会话：

- **macOS — 纯 Go 实现（`core/drag_darwin_nocgo.go`，`!cgo`）**：供无 cgo 的 NSGo 构建使用。通过 `github.com/ebitengine/purego/objc` 直接调用 AppKit（`NSDraggingSession`、`NSDraggingItem`、`NSURL`、`NSPasteboard`），附带合成拖拽预览图（`internal/nsapp/drag_preview.go`），写入 `public.file-url` 与 `NSFilenamesPboardType`。
- **macOS — cgo 实现（`core/drag_darwin.go`，`cgo`）**：在启用 `CGO_ENABLED=1` 时使用 Objective-C / AppKit 实现（如旧版 `mygo` 构建）。
- **Windows（`core/drag_windows.go` + `internal/win32/`）**：通过 `SHCreateDataObject` 构造 Shell `IDataObject`（`CF_HDROP`、`FileGroupDescriptorW`、`FileContents`），并以 `DROPEFFECT_COPY` 执行 OLE `DoDragDrop`，确保目标应用不会移动或删除素材库中的原始文件。

### 拖放追踪

拖放流水线的每一步都会写入用户数据目录下的 `drag-debug.log`（Windows 为 `%APPDATA%\bowerbird\drag-debug.log`，macOS 为 `~/Library/Application Support/bowerbird/drag-debug.log`）。测试期间可通过 `BOWERBIRD_USER_DATA_DIR` 覆盖该目录。

---

## 数据与存储架构规范

BowerBird 在 **用户素材库** 与 **应用状态数据** 之间执行严格的物理隔离：

```text
┌────────────────────────────────────────────────────────┐
│ 1. 用户素材库（可移植容器包）                           │
│    例如 ~/Pictures/Designs.library/                    │
│    ├── items/<id>/<filename>   （随机大写字母数字 ID）   │
│    ├── items/<id>/thumbnail.jpg                        │
│    ├── items/<id>/metadata.json                        │
│    └── index.db（SQLite 缓存 + SHA-256 hex 去重索引）   │
└────────────────────────────────────────────────────────┘

┌────────────────────────────────────────────────────────┐
│ 2. 应用用户数据目录（<UserDataDir>）                    │
│    macOS:   ~/Library/Application Support/bowerbird/   │
│    Windows: %APPDATA%\bowerbird\                       │
│    Linux:   ~/.config/bowerbird/                       │
│    ├── user_data.json       # 核心库记录与全局应用状态   │
│    ├── native-ui.json       # 桌面端 UI 偏好设置        │
│    ├── native-plugins.json  # 插件启停状态与设置        │
│    ├── themes/              # 用户自定义 JSON 主题      │
│    ├── app.log              # 诊断运行时日志            │
│    ├── drag-debug.log       # 拖放追踪日志              │
│    └── plugins/             # 已安装的远程插件          │
│        └── <plugin-id>/     # 解压后的插件包            │
│            ├── plugin.json                             │
│            ├── index.js     # 可选：moejs Hooks         │
│            └── view.html    # 可选：WebView 预览/工具页 │
└────────────────────────────────────────────────────────┘
```

### 插件生态与分发规范

1. **源码仓库（`bowerbird-lab/plugins` `main` 分支）**：官方与社区免构建插件（`plugin.json` 及可选 `index.js` / `view.html` / `ui/`）。
2. **双通道分发**：自动发布至 `repo` 孤儿分支（`index.min.json`、`registry.json`、`repo/<id>/plugin.json`）与 GitHub Releases（`<plugin-id>-v<version>.zip`）。
3. **市场解析**：`apps/marketplace` 读取 `PLUGIN_REPO_INDEX_URL`，发布包直接从 `PLUGIN_RELEASE_BASE_URL` 下载，不经过代理。

---

## 构建与打包细节

### NSGo 桌面端与移动端构建

- **桌面端（`cmd/bowerbird`）**：通过 `go tool nsgo build cmd/bowerbird` 构建（配置位于 `cmd/bowerbird/nsgo.yaml`，输出至 `dist/nsgo`）。在 macOS 上借助 `core/drag_darwin_nocgo.go`（`purego`），无需 cgo 即可支持原生拖拽导出。
- **Android 移动端（`mobile-nsgo`）**：先执行 `mobile-nsgo/scripts/build-aar.sh android_arm64` 构建 AAR，再执行 `cd mobile-nsgo/android && ./gradlew assembleDebug` 打包 APK（详见 `.github/workflows/android.yml` 与 [mobile-nsgo/README.md](../mobile-nsgo/README.md)）。

### 旧版 `mygo` 打包与 cgo 说明

当前桌面发布工作流（`.github/workflows/release-app.yml`）与 `pnpm build:app:*` 仍使用 `go tool mygo build`（经由 `scripts/mygo.mjs` 强制开启 `CGO_ENABLED=1`，以编译 `core/sysicon_darwin.go`、`core/videothumb_darwin.go`、`core/drag_darwin.go` 等 macOS cgo 实现）。

在 Windows 上，`go tool mygo build -platform windows/amd64` 会在 `build/mygo/windows-amd64/` 下同时产出便携版 exe 与 NSIS 安装包（本地构建需确保 `makensis` 在 `PATH` 中）。CI 会发布 Windows 便携版与安装器、macOS `arm64`/`x64` `.dmg` 与 `.app.tar.gz`，以及 Linux `.deb` 与 `.tar.gz`。

### JS/TS 工作区包解析

`@bowerbird/plugin-sdk` 与 `@workspace/ui` 在工作区内直接通过 `workspace:*` 消费 TypeScript 源码；`pnpm --filter @bowerbird/plugin-sdk build` 仅在发布 npm 包（`.github/workflows/publish-sdk.yml`）时生成 `dist/` 产物。
