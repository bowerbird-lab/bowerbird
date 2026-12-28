package nsapp

import (
	"context"
	"math"
	"slices"
	"strings"
	"time"

	"bowerbird/core"

	"github.com/nsgo-dev/nsgo/ui"
)

const canvasSaveDebounce = 300 * time.Millisecond

func (w *Workspace) RefreshCanvases() {
	if w == nil || w.svc == nil || w.canvases == nil || w.remoteClient != nil {
		return
	}
	run := func() {
		list, err := w.svc.ListCanvases()
		if err != nil {
			return
		}
		w.postUI(func() {
			if w.isDisposed() {
				return
			}
			w.canvases.Set(list)
			if curID := w.canvasID.Get(); curID != "" {
				found := false
				for _, s := range list {
					if s.ID == curID {
						found = true
						break
					}
				}
				if !found {
					w.canvasID.Set("")
					w.activeCanvas.Set(nil)
				}
			}
		})
	}
	if w.syncLoad {
		run()
		return
	}
	go run()
}

func (w *Workspace) isCanvasViewActive() bool {
	if w == nil || w.nav == nil {
		return false
	}
	nav := w.nav.Get()
	return nav == NavCanvases || (isPluginPageNav(nav) && w.activeCanvasEngine != nil)
}

func (w *Workspace) isCanvasViewActiveUntracked() bool {
	if w == nil || w.nav == nil {
		return false
	}
	nav := w.nav.GetUntracked()
	return nav == NavCanvases || (isPluginPageNav(nav) && w.activeCanvasEngine != nil)
}

func (w *Workspace) preferredCanvasNav() string {
	if w != nil && w.host != nil && w.host.pluginHost != nil {
		for _, pl := range w.host.pluginHost.Plugins() {
			if pl == nil || !pl.Enabled || len(pl.Manifest.UI.Pages) == 0 {
				continue
			}
			for _, cap := range pl.Manifest.Capabilities {
				if strings.EqualFold(strings.TrimSpace(cap), "canvas") {
					return pluginPageNav(pl.Manifest.ID, pl.Manifest.UI.Pages[0].ID)
				}
			}
		}
	}
	return NavCanvases
}

func (w *Workspace) OpenCanvas(id string) {
	if w == nil || w.svc == nil {
		return
	}
	id = strings.TrimSpace(id)
	if id == "" {
		return
	}
	w.FlushCanvasSave()
	w.canvasID.Set(id)
	w.ClearSelection()
	curNav := w.nav.Get()
	if curNav != NavCanvases && !isPluginPageNav(curNav) {
		w.nav.Set(w.preferredCanvasNav())
		w.folderID.Set("")
		w.previewOpen.Set(false)
		if !w.restoring {
			w.recordHistory()
		}
	}
	w.CloseMobileSidebar()
	run := func() {
		c, err := w.svc.GetCanvas(id)
		if err != nil {
			w.postUI(func() {
				if w.isDisposed() {
					return
				}
				w.Toast(ui.ToastError, err.Error())
			})
			return
		}
		w.postUI(func() {
			if w.isDisposed() || w.canvasID.Get() != id {
				return
			}
			w.activeCanvas.Set(c)
			w.bumpCanvasRev()
		})
	}
	if w.syncLoad {
		run()
		return
	}
	go run()
}

func (w *Workspace) CreateAndOpenCanvas(name string, itemIDs ...string) {
	if w == nil || w.svc == nil {
		return
	}
	c, err := w.svc.CreateCanvas(name, itemIDs...)
	if err != nil {
		w.Toast(ui.ToastError, err.Error())
		return
	}
	w.RefreshCanvases()
	w.FlushCanvasSave()
	w.canvasID.Set(c.ID)
	w.activeCanvas.Set(c)
	w.ClearSelection()
	curNav := w.nav.Get()
	if curNav != NavCanvases && !isPluginPageNav(curNav) {
		w.nav.Set(w.preferredCanvasNav())
		w.folderID.Set("")
		w.previewOpen.Set(false)
		if !w.restoring {
			w.recordHistory()
		}
	}
	w.bumpCanvasRev()
}

func (w *Workspace) RenameCanvasByID(id, name string) {
	if w == nil || w.svc == nil {
		return
	}
	if err := w.svc.RenameCanvas(id, name); err != nil {
		w.Toast(ui.ToastError, err.Error())
		return
	}
	if cur := w.activeCanvas.Get(); cur != nil && cur.ID == id {
		cp := *cur
		cp.Name = strings.TrimSpace(name)
		w.activeCanvas.Set(&cp)
	}
	w.RefreshCanvases()
}

func (w *Workspace) DuplicateCanvasByID(id string) {
	if w == nil || w.svc == nil {
		return
	}
	dup, err := w.svc.DuplicateCanvas(id, "")
	if err != nil {
		w.Toast(ui.ToastError, err.Error())
		return
	}
	w.RefreshCanvases()
	w.OpenCanvas(dup.ID)
}

func (w *Workspace) DeleteCanvasByID(id string) {
	if w == nil || w.svc == nil {
		return
	}
	if w.canvasID.Get() == id {
		w.cancelPendingCanvasSave(id)
	}
	if err := w.svc.DeleteCanvas(id); err != nil {
		w.Toast(ui.ToastError, err.Error())
		return
	}
	if w.canvasID.Get() == id {
		w.canvasID.Set("")
		w.activeCanvas.Set(nil)
	}
	w.RefreshCanvases()
}

func (w *Workspace) AddItemsToCanvasAt(canvasID string, itemIDs []string, worldX, worldY float64) {
	if w == nil || w.svc == nil || strings.TrimSpace(canvasID) == "" || len(itemIDs) == 0 {
		return
	}
	if w.canvasID.Get() == canvasID {
		w.FlushCanvasSave()
	}
	updated, err := w.svc.AddItemsToCanvasAt(canvasID, itemIDs, worldX, worldY)
	if err != nil {
		w.Toast(ui.ToastError, err.Error())
		return
	}
	if cur := w.activeCanvas.Get(); cur != nil && cur.ID == canvasID {
		w.activeCanvas.Set(updated)
		w.bumpCanvasRev()
	}
	w.RefreshCanvases()
}

func (w *Workspace) AddItemsToCanvasByID(canvasID string, itemIDs []string) {
	if w == nil || w.svc == nil || strings.TrimSpace(canvasID) == "" || len(itemIDs) == 0 {
		return
	}
	if w.canvasID.Get() == canvasID {
		w.FlushCanvasSave()
	}
	updated, err := w.svc.AddItemsToCanvas(canvasID, itemIDs)
	if err != nil {
		w.Toast(ui.ToastError, err.Error())
		return
	}
	if w.activeCanvas.Get() != nil && w.activeCanvas.Get().ID == canvasID {
		w.activeCanvas.Set(updated)
		w.bumpCanvasRev()
	}
	w.RefreshCanvases()
	if w.host != nil {
		tr := w.host.Translator()
		w.Toast(ui.ToastSuccess, tr.Tf("canvas.addedToCanvas", map[string]any{
			"count": len(itemIDs),
			"name":  updated.Name,
		}))
	}
}

func (w *Workspace) bumpCanvasRev() {
	if w != nil && w.canvasRev != nil {
		w.canvasRev.Set(w.canvasRev.Get() + 1)
	}
}

func (w *Workspace) MutateActiveCanvas(fn func(d *core.CanvasData), persist bool) {
	if w == nil || w.activeCanvas == nil {
		return
	}
	cur := w.activeCanvas.Get()
	if cur == nil {
		return
	}
	w.canvasEditMu.Lock()
	cp := *cur
	cp.Data = cloneCanvasData(cur.Data)
	fn(&cp.Data)
	cp.ItemCount = len(cp.Data.Nodes)
	cp.StrokeCount = len(cp.Data.Strokes)
	cp.UpdatedAt = time.Now().UnixMilli()
	w.activeCanvas.Set(&cp)
	w.canvasEditMu.Unlock()
	w.bumpCanvasRev()
	if persist {
		w.ScheduleSaveCanvas(cp.ID, cp.Data)
		w.syncCanvasSummaryCounts(cp.ID, cp.ItemCount, cp.StrokeCount)
	}
}

func (w *Workspace) syncCanvasSummaryCounts(id string, itemCount, strokeCount int) {
	if w == nil || w.canvases == nil {
		return
	}
	list := w.canvases.Get()
	for i := range list {
		if list[i].ID == id {
			if list[i].ItemCount == itemCount && list[i].StrokeCount == strokeCount {
				return
			}
			next := slices.Clone(list)
			next[i].ItemCount = itemCount
			next[i].StrokeCount = strokeCount
			next[i].UpdatedAt = time.Now().UnixMilli()
			w.canvases.Set(next)
			return
		}
	}
}

func cloneCanvasData(src core.CanvasData) core.CanvasData {
	out := src
	if src.ToolState != nil {
		ts := *src.ToolState
		out.ToolState = &ts
	}
	if src.Nodes != nil {
		out.Nodes = slices.Clone(src.Nodes)
	} else {
		out.Nodes = []core.CanvasNode{}
	}
	if src.Groups != nil {
		out.Groups = slices.Clone(src.Groups)
	} else {
		out.Groups = []core.CanvasGroup{}
	}
	if src.Edges != nil {
		out.Edges = slices.Clone(src.Edges)
	} else {
		out.Edges = []core.CanvasEdge{}
	}
	if src.Strokes != nil {
		out.Strokes = slices.Clone(src.Strokes)
	} else {
		out.Strokes = []core.CanvasStroke{}
	}
	return out
}

func (w *Workspace) cancelPendingCanvasSave(id string) {
	w.canvasSaveMu.Lock()
	if w.canvasPendingSaveID == id {
		if w.canvasSaveTimer != nil {
			w.canvasSaveTimer.Stop()
			w.canvasSaveTimer = nil
		}
		w.canvasPendingSaveID = ""
		w.canvasPendingSaveData = nil
	}
	w.canvasSaveMu.Unlock()
}

func (w *Workspace) ScheduleSaveCanvas(id string, data core.CanvasData) {
	if w == nil || w.svc == nil || id == "" {
		return
	}
	cloned := cloneCanvasData(data)
	if w.syncLoad {
		_ = w.svc.SaveCanvasData(id, cloned)
		return
	}
	w.canvasSaveMu.Lock()
	w.canvasPendingSaveID = id
	w.canvasPendingSaveData = &cloned
	if w.canvasSaveTimer != nil {
		w.canvasSaveTimer.Stop()
	}
	w.canvasSaveTimer = time.AfterFunc(canvasSaveDebounce, func() {
		w.FlushCanvasSave()
	})
	w.canvasSaveMu.Unlock()
}

func (w *Workspace) FlushCanvasSave() {
	if w == nil || w.svc == nil {
		return
	}
	w.canvasSaveMu.Lock()
	if w.canvasSaveTimer != nil {
		w.canvasSaveTimer.Stop()
		w.canvasSaveTimer = nil
	}
	id := w.canvasPendingSaveID
	data := w.canvasPendingSaveData
	w.canvasPendingSaveID = ""
	w.canvasPendingSaveData = nil
	w.canvasSaveMu.Unlock()
	if id != "" && data != nil {
		_ = w.svc.SaveCanvasData(id, *data)
	}
}

func (w *Workspace) InvalidateCanvasItemCache() {
	if w == nil {
		return
	}
	w.canvasItemCacheMu.Lock()
	w.canvasItemCache = nil
	w.canvasItemCacheMu.Unlock()
}

func (w *Workspace) CanvasItemByID(itemID string) (core.Item, bool) {
	if w == nil || itemID == "" {
		return core.Item{}, false
	}
	w.canvasItemCacheMu.RLock()
	if w.canvasItemCache != nil {
		if it, ok := w.canvasItemCache[itemID]; ok {
			w.canvasItemCacheMu.RUnlock()
			return it, true
		}
	}
	w.canvasItemCacheMu.RUnlock()

	if w.items != nil {
		w.itemIndexMu.RLock()
		idx, ok := w.itemIndexByID[itemID]
		w.itemIndexMu.RUnlock()
		if ok {
			list := w.items.Get()
			if idx >= 0 && idx < len(list) && list[idx].ID == itemID {
				it := list[idx]
				if (!it.HasThumbnail || it.DominantColor == "") && !w.syncLoad && w.thumbQueue != nil {
					w.thumbQueue.Backfill([]core.Item{it})
				}
				return it, true
			}
		}
	}
	if w.svc == nil {
		return core.Item{}, false
	}
	it, err := w.svc.GetItem(itemID)
	if err != nil || it == nil {
		return core.Item{}, false
	}
	w.canvasItemCacheMu.Lock()
	if w.canvasItemCache == nil {
		w.canvasItemCache = make(map[string]core.Item)
	}
	w.canvasItemCache[itemID] = *it
	w.canvasItemCacheMu.Unlock()
	if (!it.HasThumbnail || it.DominantColor == "") && !w.syncLoad && w.thumbQueue != nil {
		w.thumbQueue.Backfill([]core.Item{*it})
	}
	return *it, true
}

func (w *Workspace) RunCanvasAIGeneration(canvasID, nodeID string, req core.AIImageGenerateRequest) {
	if w == nil || w.svc == nil {
		return
	}
	run := func() {
		res, err := w.svc.GenerateAIImage(context.Background(), req)
		w.postUI(func() {
			if w.isDisposed() {
				return
			}
			w.applyCanvasAIResult(canvasID, nodeID, res, err)
		})
	}
	if w.syncLoad {
		run()
		return
	}
	go run()
}

func (w *Workspace) applyCanvasAIResult(canvasID, nodeID string, res *core.AIImageGenerateResult, genErr error) {
	if res != nil && res.Item != nil {
		w.canvasItemCacheMu.Lock()
		if w.canvasItemCache == nil {
			w.canvasItemCache = make(map[string]core.Item)
		}
		w.canvasItemCache[res.Item.ID] = *res.Item
		w.canvasItemCacheMu.Unlock()
	}

	updateData := func(d *core.CanvasData) bool {
		for i := range d.Nodes {
			if d.Nodes[i].ID != nodeID {
				continue
			}
			if genErr != nil {
				d.Nodes[i].Status = core.CanvasNodeStatusError
				d.Nodes[i].Error = genErr.Error()
				return true
			}
			if res != nil && res.Item != nil {
				d.Nodes[i].Kind = core.CanvasNodeKindItem
				d.Nodes[i].ItemID = res.Item.ID
				if res.MediaKind == "video" || MediaKind(*res.Item) == "video" {
					d.Nodes[i].MediaType = "video"
				} else {
					d.Nodes[i].MediaType = "image"
				}
				d.Nodes[i].Status = core.CanvasNodeStatusDone
				d.Nodes[i].Error = ""
				d.Nodes[i].Prompt = res.Prompt
				d.Nodes[i].Model = res.Model
				if res.Item.Width > 0 && res.Item.Height > 0 {
					ratio := float64(res.Item.Width) / float64(res.Item.Height)
					if ratio > 0.2 && ratio < 5 {
						d.Nodes[i].H = math.Round(d.Nodes[i].W / ratio)
					}
				}
				return true
			}
		}
		return false
	}

	if cur := w.activeCanvas.Get(); cur != nil && cur.ID == canvasID {
		w.MutateActiveCanvas(func(d *core.CanvasData) {
			updateData(d)
		}, true)
	} else {
		if c, err := w.svc.GetCanvas(canvasID); err == nil && c != nil {
			if updateData(&c.Data) {
				_ = w.svc.SaveCanvasData(canvasID, c.Data)
			}
		}
	}

	if genErr != nil {
		w.Toast(ui.ToastError, genErr.Error())
		return
	}
	w.ScheduleRefreshAll()
	if w.host != nil {
		w.Toast(ui.ToastSuccess, w.host.Translator().T("canvas.aiGeneratedToast"))
	}
}
