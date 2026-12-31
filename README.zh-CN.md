<div align="center">
  <img src="assets/branding/banner.jpg" alt="BowerBird —— 本地优先的素材与设计库管理器" width="100%">
</div>

<h1 align="center">BowerBird</h1>

<p align="center">
  <strong>你的设计素材库，放在你自己的硬盘上。</strong><br>
  写给那些文件太多、耐心太少的人——一个本地优先的素材管理器。
</p>

<p align="center">
  <a href="README.md">English</a> · <strong>简体中文</strong>
</p>

<p align="center">
  <a href="https://github.com/bowerbird-lab/bowerbird/actions/workflows/ci.yml"><img src="https://github.com/bowerbird-lab/bowerbird/actions/workflows/ci.yml/badge.svg" alt="CI" height="22"></a>
  <a href="https://awesomensgo.dev/apps/bowerbird"><img src="https://awesomensgo.dev/badge.svg" alt="Listed on Awesome NSGo" height="22"></a>
</p>

---

把 BowerBird 指向一个装着图片和视频的文件夹，它就会变成一个可随手搬走的 `.library` 包：每个文件当场计算 SHA-256 哈希、生成缩略图、提取配色并通过 SQLite 建立索引。无需上传，无需账号，也不经过任何云端。

BowerBird 采用全平台统一的 **Go + [NSGo](https://github.com/nsgo-dev/nsgo)** 原生 UI 架构（根目录即主应用 `main.go`、`internal/nsapp`、`android/`），通过独立模块 `shared/` 共享主题引擎与基础 UI 组件，并通过 `pkg/connect` 与 `pkg/peerserver` 提供多客户端局域网互连能力。仓库内还包含浏览器剪藏扩展（`extension/`）与插件 SDK（`packages/plugin-sdk`）。

## 核心特性

- **去重且可移植的素材库** — 每个素材存放在以随机唯一 ID 命名的独立目录（`items/<id>/<filename>`）中，搭配 `index.db`（纯 Go SQLite `modernc.org/sqlite`，通过 SHA-256 `hex` 索引实现去重）与单条目 `metadata.json`；全局设置与已安装插件独立存放在系统用户数据目录中。
- **按画面找图与多维筛选** — 自动提取主色与 6 色感知调色板、ΔE 感知配色筛选、EXIF 元数据解析、虚拟文件夹、标签、多页集合（Pages）以及方向/类型筛选。
- **原生桌面交互体验** — 等比（Justified）与网格虚拟化画廊、多窗口模式、Inset 侧边栏与 macOS 26+ Liquid Glass 外观、内联预览（图片、原生视频/音频、空格键 QuickLook），以及系统级拖拽导出到外部应用（macOS 支持纯 Go `purego`，Windows 使用 OLE `CF_HDROP`）。
- **可扩展插件体系** — 核心内置音频与视频播放，其余格式预览与工具通过免构建外部插件扩展，结合隔离 `bowerplugin://` WebView 页面（`preview.entry`、`ui.windows`、`ui.panels`）与进程内 `moejs` 沙箱 Hooks（`resolveUrl`、`inspect`、`actions`、`runAction`、`thumbnail`）。
- **全生态配套** — 基于 NSGo 的 Android 客户端（通过局域网 `/api/v1` HTTP + WebSocket + mDNS 互联）、WXT/React 多浏览器剪藏扩展（`extension/`），以及独立仓库维护的[插件市场](https://github.com/bowerbird-lab/marketplace)与[开发者文档站点](https://github.com/bowerbird-lab/docs)。

## 运行与构建

所有根目录脚本均定义在 `package.json` 中（需要 Go `1.27+` 与 `bun`）。

### 开发运行

```bash
bun dev                  # NSGo 原生应用开发模式（根目录）
bun run check:nsgo       # 校验 NSGo 桌面端配置与构建

bun run dev:extension    # 浏览器扩展开发（Chrome；另有 :firefox 变体）
```

### 构建打包

```bash
# 桌面端（NSGo）
bun run build               # 当前平台构建（产物位于 dist/nsgo）
bun run build:app:macos     # macOS 双架构（macos_arm64 + macos_x64）
bun run build:app:windows   # Windows（windows_x64）
bun run build:app:linux     # Linux（linux_x64）

# 移动端（NSGo Android — 统一根目录应用）
# go tool nsgo build -embed -target android_arm64 . && cd android && ./gradlew assembleDebug

# JS/TS 工作区子项目
bun run build:packages      # 共用 TypeScript 包（@bowerbird/plugin-sdk、@workspace/ui）
bun run build:extension     # 浏览器扩展（Chrome；另有 :firefox / :edge / :safari）
```

### 测试与清理

```bash
bun run test             # go test ./...
bun run test:nsgo        # go test -v ./internal/nsapp/... ./shared/...
bun run test:watch       # go test -count=1 -v ./...
bun run typecheck        # 执行所有 JS/TS 包的类型检查
bun run clean            # 清理构建产物
```

## 相关文档

- [插件 SDK](packages/plugin-sdk/README.md) — TypeScript 类型定义、清单校验器（`core/plugin_manifest.go` / `packages/plugin-sdk/src/manifest.ts`）与插件开发指南。
- [Android 宿主](android/) — 提供二维码扫描、局域网发现与系统分享接收的 Android Kotlin 宿主。
- [浏览器扩展](extension/README.md) — WXT 网页剪藏功能与桌面端本地 REST API 说明。
- [更新日志](CHANGELOG.md) — 各版本变更记录。
