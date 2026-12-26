package nsapp

import (
	"strings"

	"bowerbird/internal/i18n"
	appui "bowerbird/pkg/ui"

	"github.com/nsgo-dev/nsgo/base"
	nsgocore "github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/ui"
)

func renderCanvasModals(cx *nsgocore.Scope, host *Host, ws *Workspace, tr *i18n.Bundle) nsgocore.Node {
	createCanvas := func() {
		name := strings.TrimSpace(ws.canvasNameDraft.Get())
		if name == "" {
			name = tr.T("canvas.newCanvas")
		}
		itemIDs := ws.createCanvasItemIDs.Get()
		ws.createCanvasOpen.Set(false)
		ws.canvasNameDraft.Set("")
		ws.createCanvasItemIDs.Set(nil)
		ws.CreateAndOpenCanvas(name, itemIDs...)
	}

	renameCanvas := func() {
		id := strings.TrimSpace(ws.renameCanvasID.Get())
		name := strings.TrimSpace(ws.canvasNameDraft.Get())
		if id == "" || name == "" {
			return
		}
		ws.renameCanvasOpen.Set(false)
		ws.renameCanvasID.Set("")
		ws.canvasNameDraft.Set("")
		ws.RenameCanvasByID(id, name)
	}

	return nsgocore.Group{
		promptDialog(cx, host, ws, appui.PromptDialogSpec{
			TestID:       "create-canvas-dialog",
			InputTestID:  "create-canvas-name",
			SubmitTestID: "create-canvas-submit",
			Title:        tr.T("canvas.newCanvas"),
			Placeholder:  tr.T("canvas.canvasName"),
			CancelText:   tr.T("common.cancel"),
			SubmitText:   tr.T("common.create"),
			Open:         ws.createCanvasOpen.Get,
			OnClose: func() {
				ws.createCanvasOpen.Set(false)
				ws.createCanvasItemIDs.Set(nil)
			},
			Value:    ws.canvasNameDraft.Get,
			OnChange: ws.canvasNameDraft.Set,
			OnSubmit: createCanvas,
		}),
		promptDialog(cx, host, ws, appui.PromptDialogSpec{
			TestID:       "rename-canvas-dialog",
			InputTestID:  "rename-canvas-name",
			SubmitTestID: "rename-canvas-submit",
			Title:        tr.T("canvas.renameCanvas"),
			Placeholder:  tr.T("canvas.canvasName"),
			CancelText:   tr.T("common.cancel"),
			SubmitText:   tr.T("common.save"),
			Open:         ws.renameCanvasOpen.Get,
			OnClose:      func() { ws.renameCanvasOpen.Set(false) },
			Value:        ws.canvasNameDraft.Get,
			OnChange:     ws.canvasNameDraft.Set,
			OnSubmit:     renameCanvas,
		}),
		appui.AlertDialog(appui.AlertDialogSpec{
			TestID: "delete-canvas-dialog",
			Open:   func() bool { return ws.deleteCanvasTarget.Get() != nil },
			OnOpenChange: func(v bool, _ base.Reason) {
				if !v {
					ws.deleteCanvasTarget.Set(nil)
				}
			},
			Title: tr.T("canvas.deleteCanvasConfirmTitle"),
			DescriptionFunc: func() string {
				if t := ws.deleteCanvasTarget.Get(); t != nil {
					return tr.Tf("canvas.deleteCanvasConfirmMessage", map[string]any{"name": t.Name})
				}
				return ""
			},
			Actions: []ui.AlertAction{
				{Text: tr.T("common.cancel"), Variant: ui.ButtonOutline, Role: nsgocore.AlertCancel},
				{
					TestID:  "delete-canvas-confirm",
					Text:    tr.T("canvas.deleteCanvas"),
					Variant: ui.ButtonDanger,
					Role:    nsgocore.AlertDestructive,
					OnPress: func() {
						if t := ws.deleteCanvasTarget.Get(); t != nil {
							ws.deleteCanvasTarget.Set(nil)
							ws.DeleteCanvasByID(t.ID)
						}
					},
				},
			},
		}),
	}
}
