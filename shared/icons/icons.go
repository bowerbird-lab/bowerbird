package icons

import (
	"sort"
	"strings"
	"sync"

	"github.com/kubai087/kubai-icons/packages/nsgo/line"
	"github.com/nsgo-dev/nsgo/core"
)

type Icon struct {
	line *line.Icon
	svg  *core.SVG
}

func FromLine(ic *line.Icon) *Icon {
	if ic == nil {
		return nil
	}
	return &Icon{line: ic}
}

func FromSVG(svg *core.SVG) *Icon {
	if svg == nil {
		return nil
	}
	return &Icon{svg: svg}
}

func (ic *Icon) Line() *line.Icon {
	if ic == nil {
		return nil
	}
	return ic.line
}

func (ic *Icon) IsCustomSVG() bool {
	return ic != nil && ic.svg != nil
}

type svgCacheKey struct {
	icon *line.Icon
	rgb  uint32
}

var (
	svgCacheMu sync.RWMutex
	svgCache   = map[svgCacheKey]*core.SVG{}
)

func opaqueColor(c core.Color) (core.Color, uint32, float32) {
	if c == 0 {
		return core.RGB(0), 0, 1
	}
	r, g, b, a := c.Components()
	ri := uint32(r*255 + 0.5)
	gi := uint32(g*255 + 0.5)
	bi := uint32(b*255 + 0.5)
	rgb := (ri << 16) | (gi << 8) | bi
	return core.RGB(rgb), rgb, float32(a)
}

func (ic *Icon) SVG(color core.Color) *core.SVG {
	if ic == nil {
		return nil
	}
	if ic.svg != nil {
		return ic.svg
	}
	if ic.line == nil {
		return nil
	}
	opaque, rgb, _ := opaqueColor(color)
	key := svgCacheKey{icon: ic.line, rgb: rgb}
	svgCacheMu.RLock()
	cached := svgCache[key]
	svgCacheMu.RUnlock()
	if cached != nil {
		return cached
	}
	rendered := ic.line.SVG(line.Options{
		Color:   opaque,
		Variant: line.Outline,
	}, false)
	svgCacheMu.Lock()
	if existing := svgCache[key]; existing != nil {
		svgCacheMu.Unlock()
		return existing
	}
	svgCache[key] = rendered
	svgCacheMu.Unlock()
	return rendered
}

func SVG(fn func() *Icon, color core.Color) *core.SVG {
	if fn == nil {
		return nil
	}
	return fn().SVG(color)
}

func Node(fn func() *Icon, size core.Points, tint func() core.Color) core.Node {
	if fn == nil {
		return nil
	}
	colorOf := func() core.Color {
		if tint == nil {
			return 0
		}
		return tint()
	}
	return core.Icon{
		SVGFunc: func() *core.SVG {
			ic := fn()
			if ic == nil {
				return nil
			}
			return ic.SVG(colorOf())
		},
		Style: core.Style{
			Width:  core.Pt(size),
			Height: core.Pt(size),
		},
		StyleFunc: func() core.Style {
			ic := fn()
			c := colorOf()
			if ic != nil && ic.svg != nil {
				return core.Style{Color: c}
			}
			_, _, a := opaqueColor(c)
			if a < 0.999 {
				return core.Style{Opacity: core.Alpha(a)}
			}
			return core.Style{}
		},
	}
}

func Static(ic *Icon, size core.Points, color core.Color) core.Node {
	if ic == nil {
		return nil
	}
	st := core.Style{
		Width:  core.Pt(size),
		Height: core.Pt(size),
	}
	if ic.svg != nil {
		st.Color = color
	} else if _, _, a := opaqueColor(color); a < 0.999 {
		st.Opacity = core.Alpha(a)
	}
	return core.Icon{
		SVG:   ic.SVG(color),
		Style: st,
	}
}

type lazyIcon struct {
	once sync.Once
	icon *Icon
}

func (l *lazyIcon) get(fn func() *line.Icon) *Icon {
	l.once.Do(func() {
		l.icon = FromLine(fn())
	})
	return l.icon
}

func normalizeName(name string) string {
	n := strings.TrimSpace(name)
	n = strings.TrimPrefix(n, "svg/outline/")
	n = strings.TrimPrefix(n, "svg/")
	n = strings.TrimSuffix(n, ".svg")
	return strings.ToLower(n)
}

var registry = map[string]func() *Icon{
	"arrow-left":         ArrowLeft,
	"arrow-left-right":   ArrowLeftRight,
	"arrow-right":        ArrowRight,
	"bookmark":           Bookmark,
	"brush":              Brush,
	"bring-to-front":     BringToFront,
	"check":              Check,
	"chevron-down":       ChevronDown,
	"chevron-left":       ChevronLeft,
	"chevron-right":      ChevronRight,
	"chevrons-up-down":   ChevronsUpDown,
	"clock":              Clock,
	"columns-3":          Columns3,
	"copy":               Copy,
	"crown":              Crown,
	"cursor":             Cursor,
	"download":           Download,
	"ellipsis":           Ellipsis,
	"eraser":             Eraser,
	"external-link":      ExternalLink,
	"eye":                Eye,
	"file":               File,
	"file-text":          FileText,
	"film":               Film,
	"folder":             Folder,
	"folder-open":        FolderOpen,
	"folder-plus":        FolderPlus,
	"frame":              Frame,
	"gauge":              Gauge,
	"grip-vertical":      GripVertical,
	"hand":               Hand,
	"hard-drive":         HardDrive,
	"heart":              Heart,
	"image":              Image,
	"image-plus":         ImagePlus,
	"inbox":              Inbox,
	"infinity":           Infinity,
	"info":               Info,
	"key":                Key,
	"keyboard":           Keyboard,
	"layers":             Layers,
	"layout-grid":        LayoutGrid,
	"library":            Library,
	"list":               List,
	"list-filter":        ListFilter,
	"log-out":            LogOut,
	"maximize":           Maximize,
	"menu":               Menu,
	"minus":              Minus,
	"monitor":            Monitor,
	"music":              Music,
	"palette":            Palette,
	"panel-right":        PanelRight,
	"pencil":             Pencil,
	"pin":                Pin,
	"pin-off":            PinOff,
	"pipette":            Pipette,
	"plus":               Plus,
	"puzzle-piece":       PuzzlePiece,
	"redo":               Redo,
	"refresh-cw":         RefreshCw,
	"rotate-ccw":         RotateCcw,
	"scan-qr-code":       ScanQrCode,
	"search":             Search,
	"send":               Send,
	"send-to-back":       SendToBack,
	"settings":           Settings,
	"share-2":            Share2,
	"sidebar-left":       SidebarLeft,
	"sidebar-outline":    SidebarOutline,
	"sidebar-right":      SidebarRight,
	"sliders-horizontal": SlidersHorizontal,
	"sparkles":           Sparkles,
	"star":               Star,
	"tag":                Tag,
	"terminal":           Terminal,
	"trash":              Trash,
	"undo":               Undo,
	"unlink":             Unlink,
	"upload":             Upload,
	"wand-sparkles":      WandSparkles,
	"wifi":               Wifi,
	"x":                  X,
	"zoom-in":            ZoomIn,
	"zoom-out":           ZoomOut,
}

var aliases = map[string]func() *Icon{
	"columns":         Columns3,
	"eyedropper":      Pipette,
	"filter":          ListFilter,
	"maximize-2":      Maximize,
	"more-horizontal": Ellipsis,
	"puzzle":          PuzzlePiece,
	"rotate-cw":       RefreshCw,
	"scan-qr":         ScanQrCode,
	"sidebar":         SidebarLeft,
	"sliders":         SlidersHorizontal,
}

func Load(name string) *Icon {
	norm := normalizeName(name)
	if norm == "" || strings.Contains(norm, "/") || strings.Contains(norm, "\\") || strings.Contains(norm, "..") {
		return nil
	}
	if fn, ok := registry[norm]; ok {
		return fn()
	}
	if fn, ok := aliases[norm]; ok {
		return fn()
	}
	return nil
}

func Names() []string {
	names := make([]string, 0, len(registry))
	for name := range registry {
		names = append(names, name)
	}
	sort.Strings(names)
	return names
}

type NamedIcon struct {
	Name string
	Icon func() *Icon
}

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

func LibraryIcon(name string) func() *Icon {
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
	cacheBrush             lazyIcon
	cacheBringToFront      lazyIcon
	cacheCheck             lazyIcon
	cacheChevronDown       lazyIcon
	cacheChevronLeft       lazyIcon
	cacheChevronRight      lazyIcon
	cacheChevronsUpDown    lazyIcon
	cacheClock             lazyIcon
	cacheColumns3          lazyIcon
	cacheCopy              lazyIcon
	cacheCrown             lazyIcon
	cacheCursor            lazyIcon
	cacheDownload          lazyIcon
	cacheEllipsis          lazyIcon
	cacheEraser            lazyIcon
	cacheExternalLink      lazyIcon
	cacheEye               lazyIcon
	cacheFile              lazyIcon
	cacheFileText          lazyIcon
	cacheFilm              lazyIcon
	cacheFolder            lazyIcon
	cacheFolderOpen        lazyIcon
	cacheFolderPlus        lazyIcon
	cacheFrame             lazyIcon
	cacheGauge             lazyIcon
	cacheGripVertical      lazyIcon
	cacheHand              lazyIcon
	cacheHardDrive         lazyIcon
	cacheHeart             lazyIcon
	cacheImage             lazyIcon
	cacheImagePlus         lazyIcon
	cacheInbox             lazyIcon
	cacheInfinity          lazyIcon
	cacheInfo              lazyIcon
	cacheKey               lazyIcon
	cacheKeyboard          lazyIcon
	cacheLayers            lazyIcon
	cacheLayoutGrid        lazyIcon
	cacheLibrary           lazyIcon
	cacheList              lazyIcon
	cacheListFilter        lazyIcon
	cacheLogOut            lazyIcon
	cacheMaximize          lazyIcon
	cacheMenu              lazyIcon
	cacheMinus             lazyIcon
	cacheMonitor           lazyIcon
	cacheMusic             lazyIcon
	cachePalette           lazyIcon
	cachePanelRight        lazyIcon
	cachePencil            lazyIcon
	cachePin               lazyIcon
	cachePinOff            lazyIcon
	cachePipette           lazyIcon
	cachePlus              lazyIcon
	cachePuzzlePiece       lazyIcon
	cacheRedo              lazyIcon
	cacheRefreshCw         lazyIcon
	cacheRotateCcw         lazyIcon
	cacheScanQrCode        lazyIcon
	cacheSearch            lazyIcon
	cacheSend              lazyIcon
	cacheSendToBack        lazyIcon
	cacheSettings          lazyIcon
	cacheShare2            lazyIcon
	cacheSidebarLeft       lazyIcon
	cacheSidebarOutline    lazyIcon
	cacheSidebarRight      lazyIcon
	cacheSlidersHorizontal lazyIcon
	cacheSparkles          lazyIcon
	cacheStar              lazyIcon
	cacheTag               lazyIcon
	cacheTerminal          lazyIcon
	cacheTrash             lazyIcon
	cacheUndo              lazyIcon
	cacheUnlink            lazyIcon
	cacheUpload            lazyIcon
	cacheWandSparkles      lazyIcon
	cacheWifi              lazyIcon
	cacheX                 lazyIcon
	cacheZoomIn            lazyIcon
	cacheZoomOut           lazyIcon
)

func ArrowLeft() *Icon         { return cacheArrowLeft.get(line.ArrowLeft) }
func ArrowLeftRight() *Icon    { return cacheArrowLeftRight.get(line.ArrowLeftRight) }
func ArrowRight() *Icon        { return cacheArrowRight.get(line.ArrowRight) }
func Bookmark() *Icon          { return cacheBookmark.get(line.Bookmark) }
func Brush() *Icon             { return cacheBrush.get(line.Brush) }
func BringToFront() *Icon      { return cacheBringToFront.get(line.BringToFront) }
func Check() *Icon             { return cacheCheck.get(line.Check) }
func ChevronDown() *Icon       { return cacheChevronDown.get(line.ChevronDown) }
func ChevronLeft() *Icon       { return cacheChevronLeft.get(line.ChevronLeft) }
func ChevronRight() *Icon      { return cacheChevronRight.get(line.ChevronRight) }
func ChevronsUpDown() *Icon    { return cacheChevronsUpDown.get(line.ChevronsUpDown) }
func Clock() *Icon             { return cacheClock.get(line.Clock) }
func Columns3() *Icon          { return cacheColumns3.get(line.Columns) }
func Copy() *Icon              { return cacheCopy.get(line.Copy) }
func Crown() *Icon             { return cacheCrown.get(line.Crown) }
func Cursor() *Icon            { return cacheCursor.get(line.Cursor) }
func Download() *Icon          { return cacheDownload.get(line.Download) }
func Ellipsis() *Icon          { return cacheEllipsis.get(line.MoreHorizontal) }
func Eraser() *Icon            { return cacheEraser.get(line.Eraser) }
func ExternalLink() *Icon      { return cacheExternalLink.get(line.ExternalLink) }
func Eye() *Icon               { return cacheEye.get(line.Eye) }
func File() *Icon              { return cacheFile.get(line.File) }
func FileText() *Icon          { return cacheFileText.get(line.FileText) }
func Film() *Icon              { return cacheFilm.get(line.Film) }
func Folder() *Icon            { return cacheFolder.get(line.Folder) }
func FolderOpen() *Icon        { return cacheFolderOpen.get(line.FolderOpen) }
func FolderPlus() *Icon        { return cacheFolderPlus.get(line.FolderPlus) }
func Frame() *Icon             { return cacheFrame.get(line.Frame) }
func Gauge() *Icon             { return cacheGauge.get(line.Gauge) }
func GripVertical() *Icon      { return cacheGripVertical.get(line.GripVertical) }
func Hand() *Icon              { return cacheHand.get(line.Hand) }
func HardDrive() *Icon         { return cacheHardDrive.get(line.HardDrive) }
func Heart() *Icon             { return cacheHeart.get(line.Heart) }
func Image() *Icon             { return cacheImage.get(line.Image) }
func ImagePlus() *Icon         { return cacheImagePlus.get(line.ImagePlus) }
func Inbox() *Icon             { return cacheInbox.get(line.Inbox) }
func Infinity() *Icon          { return cacheInfinity.get(line.Infinity) }
func Info() *Icon              { return cacheInfo.get(line.Info) }
func Key() *Icon               { return cacheKey.get(line.Key) }
func Keyboard() *Icon          { return cacheKeyboard.get(line.Keyboard) }
func Layers() *Icon            { return cacheLayers.get(line.Layers) }
func LayoutGrid() *Icon        { return cacheLayoutGrid.get(line.LayoutGrid) }
func Library() *Icon           { return cacheLibrary.get(line.Library) }
func List() *Icon              { return cacheList.get(line.List) }
func ListFilter() *Icon        { return cacheListFilter.get(line.Filter) }
func LogOut() *Icon            { return cacheLogOut.get(line.LogOut) }
func Maximize() *Icon          { return cacheMaximize.get(line.Maximize) }
func Menu() *Icon              { return cacheMenu.get(line.Menu) }
func Minus() *Icon             { return cacheMinus.get(line.Minus) }
func Monitor() *Icon           { return cacheMonitor.get(line.Monitor) }
func Music() *Icon             { return cacheMusic.get(line.Music) }
func Palette() *Icon           { return cachePalette.get(line.Palette) }
func PanelRight() *Icon        { return cachePanelRight.get(line.PanelRight) }
func Pencil() *Icon            { return cachePencil.get(line.Pencil) }
func Pin() *Icon               { return cachePin.get(line.Pin) }
func PinOff() *Icon            { return cachePinOff.get(line.PinOff) }
func Pipette() *Icon           { return cachePipette.get(line.Pipette) }
func Plus() *Icon              { return cachePlus.get(line.Plus) }
func PuzzlePiece() *Icon       { return cachePuzzlePiece.get(line.Puzzle) }
func Redo() *Icon              { return cacheRedo.get(line.Redo) }
func RefreshCw() *Icon         { return cacheRefreshCw.get(line.RotateCw) }
func RotateCcw() *Icon         { return cacheRotateCcw.get(line.RotateCcw) }
func ScanQrCode() *Icon        { return cacheScanQrCode.get(line.ScanQR) }
func Search() *Icon            { return cacheSearch.get(line.Search) }
func Send() *Icon              { return cacheSend.get(line.Send) }
func SendToBack() *Icon        { return cacheSendToBack.get(line.SendToBack) }
func Settings() *Icon          { return cacheSettings.get(line.Settings) }
func Share2() *Icon            { return cacheShare2.get(line.Share2) }
func SidebarLeft() *Icon       { return cacheSidebarLeft.get(line.Sidebar) }
func SidebarOutline() *Icon    { return cacheSidebarOutline.get(line.Sidebar) }
func SidebarRight() *Icon      { return cacheSidebarRight.get(line.PanelRight) }
func SlidersHorizontal() *Icon { return cacheSlidersHorizontal.get(line.Sliders) }
func Sparkles() *Icon          { return cacheSparkles.get(line.Sparkles) }
func Star() *Icon              { return cacheStar.get(line.Star) }
func Tag() *Icon               { return cacheTag.get(line.Tag) }
func Terminal() *Icon          { return cacheTerminal.get(line.Terminal) }
func Trash() *Icon             { return cacheTrash.get(line.Trash) }
func Undo() *Icon              { return cacheUndo.get(line.Undo) }
func Unlink() *Icon            { return cacheUnlink.get(line.Unlink) }
func Upload() *Icon            { return cacheUpload.get(line.Upload) }
func WandSparkles() *Icon      { return cacheWandSparkles.get(line.WandSparkles) }
func Wifi() *Icon              { return cacheWifi.get(line.Wifi) }
func X() *Icon                 { return cacheX.get(line.X) }
func ZoomIn() *Icon            { return cacheZoomIn.get(line.ZoomIn) }
func ZoomOut() *Icon           { return cacheZoomOut.get(line.ZoomOut) }
