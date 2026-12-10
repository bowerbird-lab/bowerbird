// Package icons provides Bowerbird's unified SVG icon set for both desktop
// and mobile NSGo clients.
//
// All icon sources live as standalone .svg files under svg/outline/ and are
// embedded at compile time. Replacing or customizing any file under
// svg/outline/ updates both desktop and mobile UI from a single source of truth.
package icons

import (
	"embed"
	"io/fs"
	"path"
	"sort"
	"strings"
	"sync"

	"github.com/nsgo-dev/nsgo/core"
)

//go:embed svg/outline/*.svg
var svgFS embed.FS

// FS exposes the embedded svg/outline/ directory so callers or tests can inspect
// the raw icon files directly.
var FS fs.FS = svgFS

type lazyIcon struct {
	once sync.Once
	svg  *core.SVG
}

func (i *lazyIcon) get(name string) *core.SVG {
	i.once.Do(func() {
		data, ok := Raw(name)
		if !ok {
			panic("icons: missing embedded svg/outline/" + normalizeName(name) + ".svg")
		}
		i.svg = core.MustParseSVG(data)
	})
	return i.svg
}

var (
	dynamicMu    sync.RWMutex
	dynamicCache = map[string]*core.SVG{}
)

func normalizeName(name string) string {
	n := strings.TrimSpace(name)
	n = strings.TrimPrefix(n, "svg/outline/")
	n = strings.TrimPrefix(n, "svg/")
	n = strings.TrimSuffix(n, ".svg")
	return strings.ToLower(n)
}

// Raw returns the raw SVG bytes for a named icon (with or without .svg suffix).
func Raw(name string) ([]byte, bool) {
	norm := normalizeName(name)
	if norm == "" || strings.Contains(norm, "/") || strings.Contains(norm, "\\") || strings.Contains(norm, "..") {
		return nil, false
	}
	data, err := svgFS.ReadFile(path.Join("svg", "outline", norm+".svg"))
	if err != nil {
		return nil, false
	}
	return data, true
}

// Load parses and caches an icon by its kebab-case filename (e.g. "search" or
// "folder-open"), returning nil if the icon does not exist or fails to parse.
func Load(name string) *core.SVG {
	norm := normalizeName(name)
	if norm == "" {
		return nil
	}
	dynamicMu.RLock()
	cached := dynamicCache[norm]
	dynamicMu.RUnlock()
	if cached != nil {
		return cached
	}
	data, ok := Raw(norm)
	if !ok {
		return nil
	}
	parsed, err := core.ParseSVG(data)
	if err != nil {
		return nil
	}
	dynamicMu.Lock()
	if existing := dynamicCache[norm]; existing != nil {
		dynamicMu.Unlock()
		return existing
	}
	dynamicCache[norm] = parsed
	dynamicMu.Unlock()
	return parsed
}

// Names returns the sorted list of all icon names available under svg/outline/
// (without the .svg extension).
func Names() []string {
	entries, err := fs.ReadDir(svgFS, "svg/outline")
	if err != nil {
		return nil
	}
	names := make([]string, 0, len(entries))
	for _, entry := range entries {
		if entry.IsDir() || !strings.HasSuffix(entry.Name(), ".svg") {
			continue
		}
		names = append(names, strings.TrimSuffix(entry.Name(), ".svg"))
	}
	sort.Strings(names)
	return names
}

// NamedIcon pairs a persisted icon identifier with its SVG accessor.
type NamedIcon struct {
	Name string
	Icon func() *core.SVG
}

// LibraryChoices is the ordered list of built-in library icons shown in the
// library icon picker. Names are persisted in library manifests.
var LibraryChoices = []NamedIcon{
	{Name: "library", Icon: Library},
	{Name: "folder", Icon: Folder},
	{Name: "image", Icon: Image},
	{Name: "palette", Icon: Palette},
	{Name: "sparkles", Icon: Sparkles},
	{Name: "film", Icon: Film},
	{Name: "music", Icon: Music},
	{Name: "star", Icon: Star},
	{Name: "book", Icon: Bookmark},
}

// LibraryIcon returns the SVG accessor for a library's Icon field, handling
// legacy aliases and defaulting to Library.
func LibraryIcon(name string) func() *core.SVG {
	switch name {
	case "folder":
		return Folder
	case "image", "photo":
		return Image
	case "palette", "color":
		return Palette
	case "sparkles", "magic":
		return Sparkles
	case "film", "video":
		return Film
	case "music", "audio":
		return Music
	case "star":
		return Star
	case "book", "bookmark":
		return Bookmark
	default:
		return Library
	}
}

var (
	cacheArrowLeft         lazyIcon
	cacheArrowLeftRight    lazyIcon
	cacheArrowRight        lazyIcon
	cacheBookmark          lazyIcon
	cacheCheck             lazyIcon
	cacheChevronDown       lazyIcon
	cacheChevronLeft       lazyIcon
	cacheChevronRight      lazyIcon
	cacheChevronsUpDown    lazyIcon
	cacheClock             lazyIcon
	cacheColumns3          lazyIcon
	cacheCopy              lazyIcon
	cacheCrown             lazyIcon
	cacheDownload          lazyIcon
	cacheEllipsis          lazyIcon
	cacheExternalLink      lazyIcon
	cacheEye               lazyIcon
	cacheFile              lazyIcon
	cacheFileText          lazyIcon
	cacheFilm              lazyIcon
	cacheFolder            lazyIcon
	cacheFolderOpen        lazyIcon
	cacheFolderPlus        lazyIcon
	cacheGauge             lazyIcon
	cacheGripVertical      lazyIcon
	cacheHardDrive         lazyIcon
	cacheImage             lazyIcon
	cacheImagePlus         lazyIcon
	cacheInbox             lazyIcon
	cacheInfo              lazyIcon
	cacheKeyboard          lazyIcon
	cacheLayers            lazyIcon
	cacheLayoutGrid        lazyIcon
	cacheLibrary           lazyIcon
	cacheList              lazyIcon
	cacheLogOut            lazyIcon
	cacheMenu              lazyIcon
	cacheMonitor           lazyIcon
	cacheMusic             lazyIcon
	cachePalette           lazyIcon
	cachePanelRight        lazyIcon
	cachePencil             lazyIcon
	cachePlus               lazyIcon
	cachePuzzlePiece        lazyIcon
	cacheRefreshCw          lazyIcon
	cacheRotateCcw          lazyIcon
	cacheScanQrCode         lazyIcon
	cacheSearch             lazyIcon
	cacheSettings           lazyIcon
	cacheShare2             lazyIcon
	cacheSidebarLeft        lazyIcon
	cacheSidebarOutline     lazyIcon
	cacheSidebarRight       lazyIcon
	cacheSlidersHorizontal lazyIcon
	cacheSparkles          lazyIcon
	cacheStar              lazyIcon
	cacheTag               lazyIcon
	cacheTerminal          lazyIcon
	cacheTrash             lazyIcon
	cacheUnlink            lazyIcon
	cacheUpload            lazyIcon
	cacheX                 lazyIcon
	cacheZoomIn            lazyIcon
	cacheZoomOut           lazyIcon
)

func ArrowLeft() *core.SVG         { return cacheArrowLeft.get("arrow-left") }
func ArrowLeftRight() *core.SVG    { return cacheArrowLeftRight.get("arrow-left-right") }
func ArrowRight() *core.SVG        { return cacheArrowRight.get("arrow-right") }
func Bookmark() *core.SVG          { return cacheBookmark.get("bookmark") }
func Check() *core.SVG             { return cacheCheck.get("check") }
func ChevronDown() *core.SVG       { return cacheChevronDown.get("chevron-down") }
func ChevronLeft() *core.SVG       { return cacheChevronLeft.get("chevron-left") }
func ChevronRight() *core.SVG      { return cacheChevronRight.get("chevron-right") }
func ChevronsUpDown() *core.SVG    { return cacheChevronsUpDown.get("chevrons-up-down") }
func Clock() *core.SVG             { return cacheClock.get("clock") }
func Columns3() *core.SVG          { return cacheColumns3.get("columns-3") }
func Copy() *core.SVG              { return cacheCopy.get("copy") }
func Crown() *core.SVG             { return cacheCrown.get("crown") }
func Download() *core.SVG          { return cacheDownload.get("download") }
func Ellipsis() *core.SVG          { return cacheEllipsis.get("ellipsis") }
func ExternalLink() *core.SVG      { return cacheExternalLink.get("external-link") }
func Eye() *core.SVG               { return cacheEye.get("eye") }
func File() *core.SVG              { return cacheFile.get("file") }
func FileText() *core.SVG          { return cacheFileText.get("file-text") }
func Film() *core.SVG              { return cacheFilm.get("film") }
func Folder() *core.SVG            { return cacheFolder.get("folder") }
func FolderOpen() *core.SVG        { return cacheFolderOpen.get("folder-open") }
func FolderPlus() *core.SVG        { return cacheFolderPlus.get("folder-plus") }
func Gauge() *core.SVG             { return cacheGauge.get("gauge") }
func GripVertical() *core.SVG      { return cacheGripVertical.get("grip-vertical") }
func HardDrive() *core.SVG         { return cacheHardDrive.get("hard-drive") }
func Image() *core.SVG             { return cacheImage.get("image") }
func ImagePlus() *core.SVG         { return cacheImagePlus.get("image-plus") }
func Inbox() *core.SVG             { return cacheInbox.get("inbox") }
func Info() *core.SVG              { return cacheInfo.get("info") }
func Keyboard() *core.SVG          { return cacheKeyboard.get("keyboard") }
func Layers() *core.SVG            { return cacheLayers.get("layers") }
func LayoutGrid() *core.SVG        { return cacheLayoutGrid.get("layout-grid") }
func Library() *core.SVG           { return cacheLibrary.get("library") }
func List() *core.SVG              { return cacheList.get("list") }
func LogOut() *core.SVG            { return cacheLogOut.get("log-out") }
func Menu() *core.SVG              { return cacheMenu.get("menu") }
func Monitor() *core.SVG           { return cacheMonitor.get("monitor") }
func Music() *core.SVG             { return cacheMusic.get("music") }
func Palette() *core.SVG           { return cachePalette.get("palette") }
func PanelRight() *core.SVG        { return cachePanelRight.get("panel-right") }
func Pencil() *core.SVG             { return cachePencil.get("pencil") }
func Plus() *core.SVG               { return cachePlus.get("plus") }
func PuzzlePiece() *core.SVG        { return cachePuzzlePiece.get("puzzle-piece") }
func RefreshCw() *core.SVG          { return cacheRefreshCw.get("refresh-cw") }
func RotateCcw() *core.SVG          { return cacheRotateCcw.get("rotate-ccw") }
func ScanQrCode() *core.SVG         { return cacheScanQrCode.get("scan-qr-code") }
func Search() *core.SVG             { return cacheSearch.get("search") }
func Settings() *core.SVG           { return cacheSettings.get("settings") }
func Share2() *core.SVG             { return cacheShare2.get("share-2") }
func SidebarLeft() *core.SVG        { return cacheSidebarLeft.get("sidebar-left") }
func SidebarOutline() *core.SVG     { return cacheSidebarOutline.get("sidebar-outline") }
func SidebarRight() *core.SVG       { return cacheSidebarRight.get("sidebar-right") }
func SlidersHorizontal() *core.SVG { return cacheSlidersHorizontal.get("sliders-horizontal") }
func Sparkles() *core.SVG          { return cacheSparkles.get("sparkles") }
func Star() *core.SVG              { return cacheStar.get("star") }
func Tag() *core.SVG               { return cacheTag.get("tag") }
func Terminal() *core.SVG          { return cacheTerminal.get("terminal") }
func Trash() *core.SVG             { return cacheTrash.get("trash") }
func Unlink() *core.SVG            { return cacheUnlink.get("unlink") }
func Upload() *core.SVG            { return cacheUpload.get("upload") }
func X() *core.SVG                 { return cacheX.get("x") }
func ZoomIn() *core.SVG            { return cacheZoomIn.get("zoom-in") }
func ZoomOut() *core.SVG           { return cacheZoomOut.get("zoom-out") }
