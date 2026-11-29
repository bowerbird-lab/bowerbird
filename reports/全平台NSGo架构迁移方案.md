# Bowerbird 全平台 NSGo `v0.4.0` 架构迁移方案

> **日期**：2026-11-28  
> **目标版本**：`github.com/nsgo-dev/nsgo v0.4.0`  
> **覆盖范围**：桌面端（macOS / Windows / Linux）、移动端（`mobile-nsgo`，Android / 预留 iOS）、共享模块（`shared/`）以及插件宿主体系。

---

## 1. 现状盘点与代码复用边界

通过对当前仓库的逐包依赖扫描与构建验证，现有桌面端基于 `github.com/egoist/mygo v0.10.0`（`mygo/ui` GPU 自绘引擎），移动端 `mobile-nsgo/` 已基于 `github.com/nsgo-dev/nsgo v0.3.0`。各模块与 `mygo` 的耦合度如下：

### 1.1 可零改动或仅微调直接复用的后端核心（零 `mygo` 导入）

| 包路径 | 职责说明 | `mygo` 依赖情况 | 迁移策略 |
| :--- | :--- | :--- | :--- |
| `core/` | SQLite 索引、素材入库流水线、查询引擎（`QueryWorkspaceIndexContext`）、配色提取、移动端 LAN HTTP/WS 服务（`mobile_api.go`）、设置存储（`user_data.go`）、日志缓冲区（`logs.go`）、快捷键目录（`shortcuts.go`）、应用菜单模型（`appmenu.go`）、系统拖放与剪贴板（`drag_darwin.go` / `drag_windows.go`） | **无直接 `import "github.com/egoist/mygo"`**；桌面壳完全通过 `core.Host`（`core/host.go`）抽象解耦 | **直接复用**；Phase 4 时在 `drag_darwin.go` 补充 `[NSApp keyWindow]` / `core.Native` 兜底，补充 `AcceleratorForNSGo` |
| `internal/plugin/` | `moejs` JS/TS 沙箱（`plugin.go` / `runtime.go`）、官方内置清单（`official.go`）、UI 会话隔离（`ui_sessions.go`）、网络/资源/设置/授权 Bridge（`ui_*.go`） | **无 `mygo` 导入**；`UISessions` 接收抽象 `page any` 身份指针 | **直接复用**；由 NSGo 侧 `cx.ServeSchemeRequest("bowerplugin", ...)` 驱动 |
| `internal/i18n/` | 中英文 JSON 词典（`en.json` / `zh.json`）与平台系统语言检测 | **无 `mygo` 导入** | **直接复用** |
| `internal/win32/` | Windows COM / OLE `IDataObject` / `CF_HDROP` 辅助封装 | **无 `mygo` 导入** | **直接复用** |

### 1.2 需要迁移或重构的模块

| 现有文件 / 模块 | 规模与职责 | 迁移目标 |
| :--- | :--- | :--- |
| `main_mygo.go`（1224 行） | `mygo` 桌面入口、多窗口、托盘、macOS 菜单、全局快捷键、单实例锁、URL Scheme、DropZone、轻量模式 | `cmd/bowerbird/main.go` + `internal/nsapp/host.go`（Phase 6 移至根目录） |
| `internal/app/`（~45 个文件，约 2.3 万行） | `mygo/ui` 手写 GPU 视图、主线程状态机、缩略图缓存、筛选、预览、设置、日志、裁剪、库图标等 | 全面重构为 NSGo `v0.4.0` 原生组件视图：`internal/nsapp/`（桌面视图与状态）+ `shared/uikit/`（共享组件与布局计算） |
| `internal/player/`（`player.go` + `video.go`） | `mygo/audio` 音频流封装 + `ffmpeg` 帧解码喂给 `ui.VideoPlayer` | 桌面端直接采用 NSGo 原生 `core.Video` + `github.com/nsgo-dev/nsgo/audio`（`audio.NewPlayer`），减少 ffmpeg 外部进程调度；冷门容器保留后续按需转码扩展点 |
| `internal/theme/` 与 `mobile-nsgo/internal/theme/` | 两端重复维护两份极其相似的主题解析、预设 JSON 与调色板合并逻辑 | 统一抽离至 `shared/theme/`（单一预设源、单一 Schema 与 `BuildCoreTheme`） |
| `drop_zone_darwin.go` / `drop_zone_other.go` | macOS `purego` hook `NSWindow` 层级以覆盖菜单栏刘海 | 胶囊式先以 `desktop.OpenPanel` + `PanelDock` 跨平台实现；刘海覆盖形态在 Phase 4 保留 Darwin 原生窗口桥接 |
| `mygo.json` / `scripts/mygo.mjs` / `.github/workflows/release-app.yml` | `mygo` 构建打包与 CI 流程 | 迁移至 `nsgo.yaml` 与 `nsgo check` / `nsgo build`（`package.json` 过渡期新增 `:nsgo` 脚本，Phase 6 切换默认） |

---

## 2. 目标多端统一架构与仓库布局

为了兼顾**全平台统一 NSGo `v0.4.0` 架构**与**移动端包体积/纯 Go 约束（不把桌面 `core/` 的 SQLite、cgo、`moejs` 带入 Android/iOS）**，采用 **双应用模块 + 独立共享模块（`shared/`）** 的三模块工作区设计：

```text
bowerbird/
├── go.mod                          # 桌面主模块（require nsgo v0.4.0 + shared；过渡期保留 mygo）
├── cmd/bowerbird/                  # 【过渡期】NSGo 桌面端入口目录（Phase 6 移回根目录）
│   ├── nsgo.yaml                   # NSGo v0.4.0 项目清单（name, id, url_schemes, targets）
│   ├── main.go                     # nsgo.Run(appEntry, ...)
│   └── assets/                     # app-icon.icns, app-icon-rounded.png, tray-icon.png
├── core/                           # 桌面端本地库核心（SQLite、索引、查询、MobileServer、拖拽）
├── internal/
│   ├── nsapp/                      # 【新增】桌面端 NSGo v0.4.0 原生 UI 与 core.Host 实现
│   │   ├── host.go                 # core.Host 实现（多窗口、托盘、菜单、全局热键、轻量模式）
│   │   ├── prefs.go                # 100% 兼容 <UserDataDir>/native-ui.json 原子持久化
│   │   ├── shortcuts.go            # core.ShortcutSettings -> NSGo OnKey / RegisterHotKey 语法映射
│   │   ├── workspace.go            # Workspace 细粒度 Signal 状态容器与异步查询调度
│   │   ├── view_main.go            # ui.SidebarShell / SidebarShellInset 根布局、拖入、快捷键
│   │   ├── view_sidebar.go         # 库切换器、智能视图、递归文件夹树、SidebarFooter
│   │   ├── view_header.go          # 搜索框、排序、布局切换、缩放滑块、导入按钮
│   │   ├── view_gallery.go         # core.List 虚拟化画廊、core.Image 缩略图、右键上下文菜单
│   │   ├── view_inspector.go       # 单选/多选检查器（色板、评分、标签、备注、Prompt、元数据）
│   │   ├── view_preview.go         # 全屏预览（core.Image、core.Video、audio.Player、desktop.QuickLook）
│   │   ├── view_windows.go         # Setup 向导、Settings 窗口（ui.Settings / 分组设置）、Logs 窗口
│   │   └── nsapp_test.go           # nsgotest 无头交互与状态验证套件
│   ├── plugin/                     # 复用 moejs 沙箱 + UISessions
│   ├── i18n/                       # 复用中英文词典
│   └── win32/                      # 复用 Windows COM 拖拽辅助
│
├── shared/                         # 【新增】独立 Go Module：github.com/owocc/bowerbird/shared
│   ├── go.mod                      # 仅依赖 github.com/nsgo-dev/nsgo v0.4.0（零 cgo/SQLite/moejs）
│   ├── theme/                      # 统一 JSON 主题加载、合并、校验与 core.Theme 构建
│   │   ├── presets/*.json          # 单一主题预设源（包含桌面与移动端全部 token）
│   │   ├── theme.go
│   │   └── theme_test.go
│   └── uikit/                      # 跨端共享无头布局与 NSGo 原生基础组件
│       ├── layout.go               # Justified 木桶布局 / Grid 行计算器
│       ├── widgets.go              # RatingStars, ColorSwatchBar, TagChip, EmptyState
│       └── uikit_test.go
│
└── mobile-nsgo/                    # 移动端独立 Go Module（github.com/owocc/bowerbird/mobile-nsgo）
    ├── go.mod                      # 升级 nsgo v0.4.0，replace 并依赖 ../shared
    ├── nsgo.yaml
    ├── internal/theme/             # 委托/别名至 shared/theme
    └── internal/ui/                # 复用 shared/theme 与 shared/uikit，连接桌面 /api/v1
```

### 模块边界铁律
1. `shared/` **严禁** 导入 `bowerbird/core`、`modernc.org/sqlite`、`github.com/MoeForge/moejs` 或任何 `import "C"` 代码，确保移动端 Android/iOS/Web 构建纯净。
2. `internal/nsapp` 中的全部状态更新通过 `cx.Post(...)` 回到 NSGo 引擎 goroutine 写入 Signal；严禁在引擎 goroutine 内阻塞等待需引擎消息循环调度的同步 channel。

---

## 3. 桌面端全量模块与 NSGo `v0.4.0` 原生组件映射

### 3.1 窗口、外壳与系统集成映射（`main_mygo.go` → `cmd/bowerbird/main.go` + `internal/nsapp/host.go`）

| 现行 `mygo` 能力 | NSGo `v0.4.0` 原生对应 API | 说明与差异处理 |
| :--- | :--- | :--- |
| `mygo.App.Run` / `WhenReady` | `nsgo.Run(appEntry, opts...)` + `desktop.SetShutdownMode(app, desktop.ShutdownOnExplicit)` | 单一引擎函数管理所有窗口与系统服务 |
| `mygo.NewWindow`（主窗口/设置/日志/向导） | `desktop.OpenWindow(appCx, desktop.WindowOptions{Key: ..., Title: ..., Material: ...}, renderFn)` | 利用 `Key` 自动复用并聚焦已打开窗口（`settings` / `logs` / `setup`），多主窗口使用 `main-<seq>` 唯一 Key |
| `TitleBarHidden` + `TrafficLightPosition` + Acrylic/Vibrancy | `ui.SidebarShell` 内置隐藏标题栏与交通灯定位 + `desktop.SetWindowMaterial`（`WindowMaterialSidebar` / `WindowMaterialNone`） | `SidebarShellInset` 在 v0.4.0 已内置边缘卡片阴影、圆角与交通灯动态偏移，替代手写 `material.go` 与 `customWindowControls` |
| `mygo.NewTray` / `App.SetMenu` | `desktop.NewTray(appCx, desktop.TrayOptions{...})` + `desktop.SetApplicationMenu(appCx, items)` | 语言或快捷键变更时直接重新计算并下发 |
| `mygo.GlobalShortcut.Register` | `desktop.RegisterHotKey(appCx, key, fn)` | 需将 `core.ShortcutSettings` 格式化为 NSGo 按键语法（如 `Alt+A` → `alt+a`，`CmdOrCtrl+,` → `mod+,`） |
| `mygo.App.OnOpenURL` / `OnSecondInstance` | `desktop.OnOpenLinks(appCx, fn)` + `desktop.OnReopen(appCx, fn)` + `nsgo.yaml` `url_schemes: [bowerbird]` | NSGo 内置单实例检测并将冷/热启动链接统一送入 `OnOpenLinks` |
| `mygo.Dialog.Open` | `cx.PickFiles` / `cx.PickDirectories` | NSGo 选择器为非阻塞回调；UI 内按钮直接调用，实现 `core.Host.OpenDirectory` 时避免阻塞引擎线程 |
| `mygo.Clipboard` | `cx.SetClipboard(text)` / `cx.SetClipboardImage(png)` | 写文本与单张图片直接由 NSGo 原生支持；写多文件列表在 Phase 4 保留平台原生桥接 |
| 轻量模式（销毁窗口隐藏 Dock） | `w.Close()` + `desktop.SetDockVisible(appCx, false)` + `debug.FreeOSMemory()` | `v0.4.0` 节点内存已从 ~6.5 KB 优化至 ~760 B，关闭窗口后可进一步释放 GPU/视图资源 |
| DropZone 悬浮窗 | `desktop.OpenPanel` + `PanelOptions{Dock: ..., Transparent: true, NoActivate: true, PointerEvents: WindowPointerPainted}` | 胶囊样式跨平台原生可用；macOS 覆盖菜单栏刘海在 Phase 4 通过原生窗口级别钩子补齐 |

### 3.2 UI 视图与媒体组件映射（`internal/app/*` → `internal/nsapp/*`）

| 原模块 | 目标文件 | NSGo `v0.4.0` 原生组件实现 |
| :--- | :--- | :--- |
| `ui_main.go` | `view_main.go` | `ui.SidebarShell`（`Variant: ui.SidebarShellPlain` / `ui.SidebarShellInset`）、根视图 `OnFileDrop` + `core.FileFromURL`、`ui.Toasts` + `ui.NewToaster`、`ui.Dialog` 模态弹窗、全屏预览浮层 |
| `ui_sidebar.go` / `ui_library_picker.go` | `view_sidebar.go` | 顶部库切换 `ui.Popover`（最近库列表 / 打开目录 / 新建库 / 新建窗口）、`ui.Sidebar` 或紧凑导航行（全部/最近/未标记/未分类/标签/回收站+计数）、可折叠文件夹树、右键 `desktop.PopupMenu`、`SidebarFooter` 设置与日志入口 |
| `ui_header.go` | `view_header.go` | `SidebarShell.Header` + `SidebarShell.Actions`：作用域标题与统计、`ui.Input`（搜索框 `Ref.Focus()`）、`ui.Select`（排序）、布局切换按钮（Justified/Grid）、`ui.Slider`（行高缩放）、`ui.IconButton`（导入/刷新） |
| `ui_gallery.go` / `thumb_cache.go` | `view_gallery.go` | `shared/uikit` 计算行切片 + `core.List` 行虚拟化（带 `Key` 复用）；每张卡片使用原生 `core.Image`（`Source: core.Src(thumbOrFilePath)`，底层 `imageload` 已支持本地路径及 LRU 缓存）；右键 `desktop.PopupMenu` |
| `ui_inspector.go` / `ui_tags.go` | `view_inspector.go` | `SidebarShell.Right` / `RightHeader`：缩略图 `core.Image`、可编辑名称 `ui.Input`、`uikit.ColorSwatchBar`、`uikit.RatingStars`、`uikit.TagChip`、备注/URL/Prompt 表单、只读元数据及批量操作面板 |
| `ui_preview.go` / `ui_video_controls.go` / `internal/player/` | `view_preview.go` | 图片：`core.Image` + 缩放控制；视频：原生 `core.Video{Controls: true}`；音频：`github.com/nsgo-dev/nsgo/audio`（`audio.NewPlayer` + `ui.Slider` 进度与音量）；支持 `desktop.CanQuickLook` 时提供一键系统 `desktop.QuickLook` |
| `ui_setup.go` / `ui_settings.go` / `ui_logs.go` | `view_windows.go` | Setup 窗口（新建/打开/最近库）；Settings 窗口（`ui.Settings` 分组：外观模式、亮/暗主题、系统强调色、Inset UI、毛玻璃、语言、存储目录）；Logs 窗口（`core.List` 虚拟化日志 + 级别/搜索过滤） |
| `themes.go` / `ui_kit.go` | `shared/theme/` + `shared/uikit/` | 两端统一主题引擎与共享基础控件 |

---

## 4. 插件系统兼容策略与 `nsgo/tsx` 原生渲染演进路线

### 4.1 现有体系 100% 兼容（Phase 1 ~ Phase 3）
1. **无头沙箱 Hooks（`moejs`）**：`internal/plugin/` 中的 `moejs` 运行时、权限白名单（`network` / `process` / `openExternal`）、`resolveUrl` / `inspect` / `actions` / `runAction` / `thumbnail` 5 个标准钩子完全保留，与 UI 框架无关。
2. **检查器声明式渲染（`inspect` + `ui.inspector`）**：继续读取 `plugin.InspectSection` JSON，改由 `internal/nsapp/view_inspector.go` 使用 NSGo 原生组件绘制。
3. **WebView 插件预览与独立窗口（`bowerplugin://`）**：
   - 迁移方案：在页面 Scope 下调用 `cx.ServeSchemeRequest("bowerplugin", ...)`，搭配 `core.WebView{Source: core.WebSrc("bowerplugin://localhost/...")}`、使用页面关联身份（替代 `mygo.CallerPage`）接入 `internal/plugin.UISessions`，并挂载 `OnDownload`（自动导入入库）、`OnOpenWindow`、导航白名单。
   - **已识别差异（Phase 3 验证重点）**：
     - NSGo `core.WebView` 目前提供全局持久化与 `Incognito: true` 两种隔离模式，尚无 `mygo.NewSession("plugin:"+id)` 多命名持久化分区，本地未授权插件默认使用 `Incognito: true` 或共享隔离策略并在规范中标注；
     - `core.WebView` 背景透明合成效果需在 macOS WKWebView / Windows WebView2 上通过端到端实测验证。

### 4.2 `nsgo/tsx` 驱动原生组件渲染扩展设计（面向后续演进）
由于 NSGo 内置 `github.com/nsgo-dev/nsgo/tsx` 沙箱引擎（支持 TSX 代码在受限沙箱中直接驱动原生 `View`/`Text`/`Button`/`List`/`Canvas` 等组件树渲染，且带 `Access` 能力权限门控），我们将在插件宿主中预留一条平滑升级路径：
1. 在 `plugin.json` 规范中预留可选声明（如 `"ui": { "tsxEntry": "ui/main.tsx" }` 或 `"preview": { "tsxEntry": "preview.tsx" }`）。
2. 在 `internal/nsapp` 的预览区与插件窗口中预留 `PluginRenderer` 接口，未来可直接挂载 `tsx.View` / `tsx.Load`，由宿主注入受控的 `Access` 权限（`assets`、`network`、`theme`）并自动继承应用当前 `core.Theme` 主题色板，从而支持真正**零 WebView、原生组件渲染**的下一代 Bowerbird 插件。

---

## 5. 关键平台差异与技术风险应对

| 风险项 | 现状与差异 | 应对与兜底方案 |
| :--- | :--- | :--- |
| **1. `core.Host.OpenDirectory` 同步阻塞与引擎单线程模型** | `core.Service.SelectDirectory` 为同步返回 `(string, error)`；而 NSGo `cx.PickDirectories` 是回调式且必须在引擎 goroutine 触发。如果在引擎线程调用 `RunOnMain` 并阻塞等待回调，将导致死锁。 | 1) UI 层按钮直接调用异步 `cx.PickDirectories`，不经过 `core.Service.SelectDirectory`；<br>2) `Host.OpenDirectory` 内部检测调用方若不在引擎线程才投递 `cx.Post` 并阻塞等待（供 HTTP/外部调用）；若已在引擎线程则返回明确错误防止死锁。 |
| **2. 向外部应用拖出文件（Drag-Out）与剪贴板写文件** | NSGo `v0.4.0` 原生支持 `OnFileDrop`（外部拖入）与 `ReadClipboardFiles`（读取剪贴板文件），暂未提供向 OS 拖出文件 API 或 `WriteClipboardFiles`。 | 保留 `core/drag_darwin.go`（cgo `NSDraggingSession` + `NSPasteboard`）与 `core/drag_windows.go`（Win32 `SHCreateDataObject` + `DoDragDrop` + `OleSetClipboard`）。Phase 4 中将 `NativeWindowHandle` 在 macOS 通过 `[NSApp keyWindow]` / `core.Native` 桥接，并在列表卡片绑定拖拽手势触发原生拖出。 |
| **3. 顶部 DropZone 覆盖菜单栏** | 胶囊样式可通过 `desktop.OpenPanel` + `PanelDock` 原生实现；macOS 覆盖菜单栏的硬件刘海样式需要 `NSMainMenuWindowLevel + 3` 窗口级别。 | Phase 4 中保留 `drop_zone_darwin.go` 逻辑，改用 NSGo 面板窗口标题查找或 `core.Native` 获取 `NSWindow` 并设定窗口级别，Windows/Linux 统一走 `PanelDock` 胶囊面板。 |
| **4. 快捷键字符串语法差异** | `core/shortcuts.go` 存储格式为 `"CmdOrCtrl+,"`、`"Alt+A"`、`"CmdOrCtrl+Shift+B"`；NSGo `NormalizeKey` 使用 `"mod"`、`"meta"`、`"ctrl"`、`"alt"`、`"shift"`。 | 在 `internal/nsapp/shortcuts.go` 实现 `AcceleratorForNSGo`，将 `CmdOrCtrl`/`CommandOrControl` 映射为 `mod`，`Return` 映射为 `enter`，其余小写拼装并通过单测全覆盖验证。 |
| **5. 跨平台 `nsgo check` 与 `core/` cgo 符号** | `core/` 在 macOS 下含 `import "C"`（`drag_darwin.go`、`sysicon_darwin.go`、`videothumb_darwin.go`），若无 `CGO_ENABLED=1` 会触发 `undefined` 或 fallback。 | 验证 `go tool nsgo check ./cmd/bowerbird` 在宿主环境下的表现；跨平台编译桌面目标时保持与 CI 一致的 `CGO_ENABLED=1` 工具链配置。 |

---

## 6. 分阶段实施路线图与验收标准

| 阶段 | 核心交付范围 | 验收标准 |
| :--- | :--- | :--- |
| **Phase 1（本轮实施）** | 1. 新建 `shared/` 模块（`shared/theme` + `shared/uikit`）及单测；<br>2. `mobile-nsgo` 升级至 `nsgo v0.4.0` 并接入 `shared/theme`；<br>3. 搭建桌面端 `cmd/bowerbird/` + `internal/nsapp/` 完整骨架与核心主流程（`core.Host`、Setup、主窗口 `SidebarShellInset`、库切换、目录树、搜索/排序/缩放、`core.List` 虚拟画廊、`core.Image` 渲染、单选/多选检查器、图片/视频/音频/`QuickLook` 预览、外观设置、日志查看器）；<br>4. 编写 `nsgotest` 测试并验证编译与 `nsgo check`。 | - `shared` 单测与 `vet` 全绿；<br>- `mobile-nsgo` 编译及非连接类单测通过；<br>- 桌面端 `go build ./cmd/bowerbird`、`go tool nsgo check ./cmd/bowerbird`、`go test ./internal/nsapp/...` 全部通过；<br>- 保留的旧版 `go build .` 编译不退化。 |
| **Phase 2** | 补全桌面工作区交互：多维筛选器栏（颜色 ΔE / 尺寸 / 方向 / 评分 / 扩展名 / 标签）、标签管理专页、变体/页组/版本历史（`ui_versions`）、画布框选多选、导航历史栈、完整全局/应用内快捷键录制与分发。 | 所有日常筛选、批量编辑、框选、变体分组与历史前进后退功能通过 `nsgotest` 验证。 |
| **Phase 3** | 接入插件系统与扩展弹窗：`core.WebView` + `ServeSchemeRequest("bowerplugin")` 预览与独立窗口、下载拦截自动入库、插件管理与权限授权设置页、`ui_crop` 图片裁剪、`ui_libicon` 库图标编辑、移动端配对二维码与设备管理设置页；预留 `nsgo/tsx` 渲染槽位。 | 现有官方插件（Markdown/Audio/PSD/Prompt/Pinterest）与外部 WebView 插件工作正常；插件单测全通。 |
| **Phase 4** | 补齐平台系统特性：外部文件拖出（macOS/Windows）、浏览器 URL 拖入解析导入、文件写入系统剪贴板、DropZone 胶囊与 macOS 刘海窗口桥接、截图快捷键与系统通知；可选评估 `v0.4.0` macOS QuickLook 预览与 Finder 缩略图扩展。 | 拖出到 Finder/Figma/Explorer 实测通过；URL 拖入与 DropZone 跨屏幕可用。 |
| **Phase 5** | 跨平台打包与性能对比：macOS arm64/amd64、Windows x64、Linux x64、Android AAR/APK 全量构建与真机冒烟；对比万级素材库滚动帧率与内存占用。 | 各目标产物可打包启动；内存与滚动表现不劣于旧版 `mygo`。 |
| **Phase 6** | 正式切换与旧栈退役：将 `cmd/bowerbird` 入口移回根目录、`package.json` & CI 全面切为 `nsgo`、删除 `main_mygo.go` / `mygo.json` / `scripts/mygo.mjs` / 旧 `internal/app` 与 `internal/player` / `github.com/egoist/mygo` 依赖、更新中英文文档。 | `go.mod` 无 `mygo` 残留；`pnpm dev` / `pnpm build` / CI 全链路通过。 |
