package nsapp

import (
	"fmt"
	"math"
	"strings"
	"time"

	"bowerbird/internal/i18n"
	"bowerbird/pkg/mcpserver"
	appui "bowerbird/pkg/ui"

	"github.com/owocc/bowerbird/shared/icons"

	"github.com/nsgo-dev/nsgo/base"
	nsgocore "github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/ui"
)

const (
	mcpActivityLingerDuration = 4 * time.Second
	mcpHoverCloseDelay        = 180 * time.Millisecond
	mcpWaveCycleDuration      = 1200 * time.Millisecond
	mcpMatrixGridSize         = 5
	mcpPopoverMaxRecent       = 5
)

func renderMCPActivityIndicator(cx *nsgocore.Scope, host *Host, ws *Workspace) nsgocore.Node {
	if host == nil || host.IsMobile() {
		return nil
	}
	colors := ui.ColorsOf(cx)
	visible := nsgocore.NewSignal(cx, false)
	open := nsgocore.NewSignal(cx, false)
	pinned := nsgocore.NewSignal(cx, false)
	phase := nsgocore.NewSignal(cx, 0.35)
	clockTick := nsgocore.NewSignal(cx, 0)

	var (
		disposed       bool
		hoverTrigger   bool
		hoverPopup     bool
		stopCloseTimer func() bool
		stopHideTimer  func() bool
		stopWaveAnim   func()
		stopClockTimer func() bool
	)

	cancelCloseTimer := func() {
		if stopCloseTimer != nil {
			stopCloseTimer()
			stopCloseTimer = nil
		}
	}
	cancelHideTimer := func() {
		if stopHideTimer != nil {
			stopHideTimer()
			stopHideTimer = nil
		}
	}
	stopWave := func() {
		if stopWaveAnim != nil {
			stopWaveAnim()
			stopWaveAnim = nil
		}
	}
	cancelClockTimer := func() {
		if stopClockTimer != nil {
			stopClockTimer()
			stopClockTimer = nil
		}
	}

	cx.Cleanup(func() {
		disposed = true
		cancelCloseTimer()
		cancelHideTimer()
		stopWave()
		cancelClockTimer()
	})

	scheduleHoverClose := func() {
		cancelCloseTimer()
		stopCloseTimer = cx.AfterFunc(mcpHoverCloseDelay, func() {
			stopCloseTimer = nil
			if disposed || hoverTrigger || hoverPopup || pinned.GetUntracked() {
				return
			}
			open.Set(false)
		})
	}

	cx.Effect(func() {
		snap := host.MCPActivity()
		isOpen := open.Get()
		cancelHideTimer()

		if snap.ActiveCount > 0 {
			visible.Set(true)
			return
		}
		if snap.LastUpdatedAt == 0 {
			visible.Set(false)
			if isOpen {
				pinned.Set(false)
				open.Set(false)
			}
			return
		}
		if isOpen {
			visible.Set(true)
			return
		}
		remaining := mcpActivityLingerDuration - time.Since(time.UnixMilli(snap.LastUpdatedAt))
		if remaining <= 0 {
			visible.Set(false)
			return
		}
		visible.Set(true)
		stopHideTimer = cx.AfterFunc(remaining, func() {
			stopHideTimer = nil
			if disposed {
				return
			}
			if host.MCPActivity().ActiveCount == 0 && !open.GetUntracked() {
				visible.Set(false)
			}
		})
	})

	resolveMotionMode := func() appui.MotionMode {
		if host != nil && host.prefs != nil {
			return appui.MotionMode(host.prefs.Get().MotionMode)
		}
		if ws != nil {
			return ws.MotionMode()
		}
		return appui.MotionDefault
	}

	cx.Effect(func() {
		isVisible := visible.Get()
		reduced := appui.ResolveReducedMotion(cx, resolveMotionMode, nil)
		stopWave()
		if !isVisible || reduced {
			phase.Set(0.45)
			return
		}
		var startAt time.Time
		var tick func(at time.Time)
		tick = func(at time.Time) {
			if disposed || !visible.GetUntracked() {
				stopWaveAnim = nil
				return
			}
			if startAt.IsZero() {
				startAt = at
			}
			elapsed := at.Sub(startAt)
			p := math.Mod(float64(elapsed)/float64(mcpWaveCycleDuration), 1.0)
			if p < 0 {
				p = 0
			}
			phase.Set(p)
			stopWaveAnim = cx.RequestAnimationFrame(tick)
		}
		stopWaveAnim = cx.RequestAnimationFrame(tick)
	})

	cx.Effect(func() {
		isOpen := open.Get()
		isActive := host.MCPActivity().ActiveCount > 0
		cancelClockTimer()
		if !isOpen || !isActive {
			return
		}
		var tick func()
		tick = func() {
			stopClockTimer = cx.AfterFunc(250*time.Millisecond, func() {
				stopClockTimer = nil
				if disposed || !open.GetUntracked() || host.MCPActivity().ActiveCount == 0 {
					return
				}
				clockTick.Set(clockTick.GetUntracked() + 1)
				tick()
			})
		}
		tick()
	})

	return nsgocore.Show{
		When: visible.Get,
		Then: func(cx *nsgocore.Scope) nsgocore.Node {
			return langDynamic(host, func(cx *nsgocore.Scope, tr *i18n.Bundle) nsgocore.Node {
				popTr, popOrigin, popStart, popEnd := overlayPopupMotion(cx, host, ws, nsgocore.PlaceBottom, nsgocore.AlignEnd)

				trigger := nsgocore.View{
					TestID: "header-mcp-status-trigger",
					Label:  tr.T("mcpActivity.titleActive"),
					Style: nsgocore.Style{
						Width:          nsgocore.Pt(32),
						Height:         nsgocore.Pt(32),
						AlignItems:     nsgocore.AlignCenter,
						JustifyContent: nsgocore.JustifyCenter,
					},
					OnMouseEnter: func(nsgocore.MouseEvent) {
						hoverTrigger = true
						cancelCloseTimer()
						open.Set(true)
					},
					OnMouseLeave: func(nsgocore.MouseEvent) {
						hoverTrigger = false
						scheduleHoverClose()
					},
					Children: []nsgocore.Node{
						nsgocore.Canvas{
							TestID: "header-mcp-wave-canvas",
							Style: nsgocore.Style{
								Width:  nsgocore.Pt(32),
								Height: nsgocore.Pt(32),
							},
							Draw: func(d *nsgocore.Drawing, sz nsgocore.Size) {
								p := phase.Get()
								active := host.MCPActivity().ActiveCount > 0
								drawMCPWaveMatrix(d, sz, colors.Accent(), p, active)
							},
						},
					},
				}

				popupContent := nsgocore.View{
					TestID: "header-mcp-status-popover",
					Style:  nsgocore.Style{Gap: 8},
					OnMouseEnter: func(nsgocore.MouseEvent) {
						hoverPopup = true
						cancelCloseTimer()
					},
					OnMouseLeave: func(nsgocore.MouseEvent) {
						hoverPopup = false
						scheduleHoverClose()
					},
					Children: []nsgocore.Node{
						nsgocore.Dynamic(func(cx *nsgocore.Scope) nsgocore.Node {
							_ = clockTick.Get()
							snap := host.MCPActivity()
							return renderMCPActivityPopoverBody(cx, host, tr, snap, func() {
								pinned.Set(false)
								open.Set(false)
								host.OpenSettingsCategory("mcp")
							})
						}),
					},
				}

				return base.Popover{
					TestID:    "header-mcp-status-btn",
					Open:      open.Get,
					Placement: nsgocore.PlaceBottom,
					Align:     nsgocore.AlignEnd,
					Offset:    6,
					Margin:    8,
					OnPress: func() bool {
						if pinned.GetUntracked() && open.GetUntracked() {
							pinned.Set(false)
							open.Set(false)
							return false
						}
						pinned.Set(true)
						open.Set(true)
						return false
					},
					OnOpenChange: func(v bool, _ base.Reason) {
						if !v {
							pinned.Set(false)
						}
						open.Set(v)
					},
					Style: nsgocore.Style{
						Width:          nsgocore.Pt(32),
						Height:         nsgocore.Pt(32),
						CornerRadius:   8,
						AlignItems:     nsgocore.AlignCenter,
						JustifyContent: nsgocore.JustifyCenter,
					},
					StyleFunc: func() nsgocore.Style {
						if liquidGlassEnabled(cx, host, ws) {
							return appui.GlassCapsuleStyle(cx, 8, true)
						}
						if open.Get() {
							return nsgocore.Style{Background: colors.Pressed()}
						}
						return nsgocore.Style{
							Background: nsgocore.Transparent,
							Hover:      &nsgocore.Style{Background: colors.Hover()},
						}
					},
					PopupStyle: nsgocore.Style{
						Width:           nsgocore.Pt(304),
						Padding:         nsgocore.All(10),
						CornerRadius:    12,
						BorderWidth:     1,
						TransformOrigin: popOrigin,
						Transition:      popTr,
					},
					PopupStyleFunc: func() nsgocore.Style {
						t, o, _, _ := overlayPopupMotion(cx, host, ws, nsgocore.PlaceBottom, nsgocore.AlignEnd)
						st := overlayPopupStyle(cx, host, ws, 12)
						st.TransformOrigin = o
						st.Transition = t
						return st
					},
					StartingStyle: popStart,
					EndingStyle:   popEnd,
					Trigger:       trigger,
					Children:      []nsgocore.Node{popupContent},
				}
			})
		},
	}
}

func drawMCPWaveMatrix(d *nsgocore.Drawing, sz nsgocore.Size, accent nsgocore.Color, phase float64, active bool) {
	w, h := float32(sz.Width), float32(sz.Height)
	if w <= 0 || h <= 0 {
		return
	}
	const (
		n        = mcpMatrixGridSize
		cellBase = float32(2.8)
		gap      = float32(1.0)
	)
	total := float32(n)*cellBase + float32(n-1)*gap
	originX := (w - total) * 0.5
	originY := (h - total) * 0.5
	white := nsgocore.RGB(0xFFFFFF)

	for row := 0; row < n; row++ {
		for col := 0; col < n; col++ {
			diag := float64(row+col) / float64(2*(n-1))
			theta := 2 * math.Pi * (phase - diag*0.85)
			wave := 0.5 + 0.5*math.Cos(theta)
			intensity := math.Pow(wave, 1.45)

			var alpha, scale, glowAlpha, glowBlur float64
			if active {
				alpha = 0.14 + 0.86*intensity
				scale = 0.56 + 0.44*intensity
				if intensity > 0.25 {
					glowAlpha = 0.60 * intensity
					glowBlur = 3.8 * intensity
				}
			} else {
				alpha = 0.18 + 0.78*intensity
				scale = 0.62 + 0.38*intensity
				if intensity > 0.30 {
					glowAlpha = 0.46 * intensity
					glowBlur = 3.0 * intensity
				}
			}

			cellColor := accent
			if intensity > 0.62 {
				lift := float32((intensity - 0.62) / 0.38 * 0.24)
				cellColor = white.Faded(lift).Over(accent)
			}
			cellColor = cellColor.Faded(float32(alpha))

			s := cellBase * float32(scale)
			cxPos := originX + float32(col)*(cellBase+gap) + (cellBase-s)*0.5
			cyPos := originY + float32(row)*(cellBase+gap) + (cellBase-s)*0.5
			r := s * 0.26

			d.Save()
			if glowBlur > 0.1 {
				d.SetShadow(accent.Faded(float32(glowAlpha)), 0, 0, float32(glowBlur))
			}
			d.SetFillColor(cellColor)
			d.BeginPath()
			d.RoundRect(cxPos, cyPos, s, s, r)
			d.Fill()
			d.Restore()
		}
	}
}

func renderMCPActivityPopoverBody(
	cx *nsgocore.Scope,
	host *Host,
	tr *i18n.Bundle,
	snap mcpserver.ActivitySnapshot,
	onOpenSettings func(),
) nsgocore.Node {
	colors := ui.ColorsOf(cx)
	isActive := snap.ActiveCount > 0

	titleText := tr.T("mcpActivity.titleRecent")
	badgeText := tr.T("mcpActivity.statusIdle")
	if isActive {
		titleText = tr.T("mcpActivity.titleActive")
		badgeText = tr.Tf("mcpActivity.runningCount", map[string]any{"count": snap.ActiveCount})
	}

	clientName := latestMCPClientName(snap)

	headerRow := nsgocore.View{
		Style: nsgocore.Style{
			Direction:      nsgocore.Row,
			AlignItems:     nsgocore.AlignCenter,
			JustifyContent: nsgocore.JustifySpaceBetween,
			Gap:            8,
		},
		Children: []nsgocore.Node{
			nsgocore.View{
				Style: nsgocore.Style{
					Direction:  nsgocore.Row,
					AlignItems: nsgocore.AlignCenter,
					Gap:        7,
					FlexGrow:   1,
					MinWidth:   nsgocore.Pt(0),
				},
				Children: []nsgocore.Node{
					nsgocore.View{
						Style: nsgocore.Style{
							Width:        nsgocore.Pt(7),
							Height:       nsgocore.Pt(7),
							CornerRadius: 4,
							FlexShrink:   nsgocore.NoShrink,
						},
						StyleFunc: func() nsgocore.Style {
							if isActive {
								return nsgocore.Style{Background: colors.Accent()}
							}
							return nsgocore.Style{Background: settingsSuccessColor(cx)}
						},
					},
					nsgocore.Text{
						Content:   titleText,
						MaxLines:  1,
						Style:     nsgocore.Style{FontSize: 12.5, FontWeight: ui.Semibold, FlexShrink: nsgocore.Shrink(1)},
						StyleFunc: appui.Colored(colors.Text),
					},
				},
			},
			nsgocore.View{
				Style: nsgocore.Style{
					Padding:      nsgocore.Symmetric(2, 7),
					CornerRadius: 99,
					FlexShrink:   nsgocore.NoShrink,
				},
				StyleFunc: func() nsgocore.Style {
					if isActive {
						return nsgocore.Style{Background: ui.Alpha(colors.Accent(), 0.16)}
					}
					return nsgocore.Style{Background: colors.Hover()}
				},
				Children: []nsgocore.Node{
					nsgocore.Text{
						Content:  badgeText,
						MaxLines: 1,
						Style:    nsgocore.Style{FontSize: 10.5, FontWeight: ui.Medium},
						StyleFunc: func() nsgocore.Style {
							if isActive {
								return nsgocore.Style{Color: colors.Accent()}
							}
							return nsgocore.Style{Color: colors.Muted()}
						},
					},
				},
			},
		},
	}

	children := []nsgocore.Node{headerRow}

	if clientName != "" {
		children = append(children, nsgocore.Text{
			Content:   tr.Tf("mcpActivity.clientLabel", map[string]any{"client": clientName}),
			MaxLines:  1,
			Style:     nsgocore.Style{FontSize: 11},
			StyleFunc: appui.Colored(colors.Muted),
		})
	}

	if len(snap.Active) > 0 {
		children = append(children,
			appui.HairlineDivider(cx, nsgocore.Symmetric(2, 0)),
			nsgocore.Text{
				Content:   tr.T("mcpActivity.runningSection"),
				MaxLines:  1,
				Style:     nsgocore.Style{FontSize: 10.5, FontWeight: ui.Semibold},
				StyleFunc: appui.Colored(colors.Muted),
			},
		)
		for _, call := range snap.Active {
			children = append(children, renderMCPCallRow(cx, tr, call, true))
		}
	}

	if len(snap.Recent) > 0 {
		children = append(children,
			appui.HairlineDivider(cx, nsgocore.Symmetric(2, 0)),
			nsgocore.Text{
				Content:   tr.T("mcpActivity.recentSection"),
				MaxLines:  1,
				Style:     nsgocore.Style{FontSize: 10.5, FontWeight: ui.Semibold},
				StyleFunc: appui.Colored(colors.Muted),
			},
		)
		limit := min(len(snap.Recent), mcpPopoverMaxRecent)
		for i := 0; i < limit; i++ {
			children = append(children, renderMCPCallRow(cx, tr, snap.Recent[i], false))
		}
	}

	if len(snap.Active) == 0 && len(snap.Recent) == 0 {
		children = append(children,
			appui.HairlineDivider(cx, nsgocore.Symmetric(2, 0)),
			nsgocore.Text{
				Content:   tr.T("mcpActivity.empty"),
				MaxLines:  2,
				Style:     nsgocore.Style{FontSize: 11.5},
				StyleFunc: appui.Colored(colors.Muted),
			},
		)
	}

	if host != nil && onOpenSettings != nil {
		children = append(children,
			appui.HairlineDivider(cx, nsgocore.Symmetric(2, 0)),
			nsgocore.View{
				TestID: "header-mcp-open-settings",
				Label:  tr.T("mcpActivity.openSettings"),
				Role:   nsgocore.RoleButton,
				Style: nsgocore.Style{
					Direction:      nsgocore.Row,
					AlignItems:     nsgocore.AlignCenter,
					JustifyContent: nsgocore.JustifySpaceBetween,
					Height:         nsgocore.Pt(26),
					Padding:        nsgocore.Symmetric(0, 6),
					CornerRadius:   6,
				},
				StyleFunc: func() nsgocore.Style {
					return nsgocore.Style{
						Background: nsgocore.Transparent,
						Hover:      &nsgocore.Style{Background: colors.Hover()},
					}
				},
				OnPress: func(nsgocore.PressEvent) {
					onOpenSettings()
				},
				Children: []nsgocore.Node{
					nsgocore.Text{
						Content:   tr.T("mcpActivity.openSettings"),
						MaxLines:  1,
						Style:     nsgocore.Style{FontSize: 11.5, FontWeight: ui.Medium},
						StyleFunc: appui.Colored(colors.Muted),
					},
					icons.Node(icons.ChevronRight, 13, colors.Muted),
				},
			},
		)
	}

	return nsgocore.View{
		Style:    nsgocore.Style{Gap: 6},
		Children: children,
	}
}

func renderMCPCallRow(cx *nsgocore.Scope, tr *i18n.Bundle, call mcpserver.ActivityCall, running bool) nsgocore.Node {
	colors := ui.ColorsOf(cx)
	isErr := call.Status == mcpserver.ActivityStatusError

	var rightMeta string
	if running {
		elapsed := max(time.Now().UnixMilli()-call.StartedAt, 0)
		rightMeta = formatMCPDurationMs(elapsed)
	} else {
		rightMeta = formatMCPDurationMs(call.DurationMs)
	}

	dotColor := func() nsgocore.Color {
		if running {
			return colors.Accent()
		}
		if isErr {
			return colors.Danger()
		}
		return settingsSuccessColor(cx)
	}

	topRow := nsgocore.View{
		Style: nsgocore.Style{
			Direction:      nsgocore.Row,
			AlignItems:     nsgocore.AlignCenter,
			JustifyContent: nsgocore.JustifySpaceBetween,
			Gap:            6,
		},
		Children: []nsgocore.Node{
			nsgocore.View{
				Style: nsgocore.Style{
					Direction:  nsgocore.Row,
					AlignItems: nsgocore.AlignCenter,
					Gap:        6,
					FlexGrow:   1,
					MinWidth:   nsgocore.Pt(0),
				},
				Children: []nsgocore.Node{
					nsgocore.View{
						Style: nsgocore.Style{
							Width:        nsgocore.Pt(6),
							Height:       nsgocore.Pt(6),
							CornerRadius: 3,
							FlexShrink:   nsgocore.NoShrink,
						},
						StyleFunc: func() nsgocore.Style {
							return nsgocore.Style{Background: dotColor()}
						},
					},
					nsgocore.Text{
						Content:   call.Name,
						MaxLines:  1,
						Style:     nsgocore.Style{FontSize: 11.5, FontWeight: ui.Medium, FontFamily: ui.Mono, FlexShrink: nsgocore.Shrink(1)},
						StyleFunc: appui.Colored(colors.Text),
					},
				},
			},
			nsgocore.Text{
				Content:   rightMeta,
				MaxLines:  1,
				Style:     nsgocore.Style{FontSize: 10.5, FontFamily: ui.Mono, FlexShrink: nsgocore.NoShrink},
				StyleFunc: appui.Colored(colors.Faint),
			},
		},
	}

	rowChildren := []nsgocore.Node{topRow}
	if isErr && strings.TrimSpace(call.Error) != "" {
		rowChildren = append(rowChildren, nsgocore.Text{
			Content:   call.Error,
			MaxLines:  2,
			Style:     nsgocore.Style{FontSize: 10.5, Padding: nsgocore.Edges{Left: 12}},
			StyleFunc: appui.Colored(colors.Danger),
		})
	} else if strings.TrimSpace(call.Summary) != "" {
		rowChildren = append(rowChildren, nsgocore.Text{
			Content:   call.Summary,
			MaxLines:  1,
			Style:     nsgocore.Style{FontSize: 10.5, Padding: nsgocore.Edges{Left: 12}},
			StyleFunc: appui.Colored(colors.Muted),
		})
	} else if running {
		rowChildren = append(rowChildren, nsgocore.Text{
			Content:   tr.T("mcpActivity.executing"),
			MaxLines:  1,
			Style:     nsgocore.Style{FontSize: 10.5, Padding: nsgocore.Edges{Left: 12}},
			StyleFunc: appui.Colored(colors.Muted),
		})
	}

	bgFunc := func() nsgocore.Style {
		if running {
			return nsgocore.Style{Background: ui.Alpha(colors.Accent(), 0.08)}
		}
		return nsgocore.Style{Background: nsgocore.Transparent}
	}

	return nsgocore.View{
		Style: nsgocore.Style{
			Padding:      nsgocore.Symmetric(5, 6),
			CornerRadius: 7,
			Gap:          2,
		},
		StyleFunc: bgFunc,
		Children:  rowChildren,
	}
}

func latestMCPClientName(snap mcpserver.ActivitySnapshot) string {
	for _, c := range snap.Active {
		if strings.TrimSpace(c.ClientName) != "" {
			return strings.TrimSpace(c.ClientName)
		}
	}
	for _, c := range snap.Recent {
		if strings.TrimSpace(c.ClientName) != "" {
			return strings.TrimSpace(c.ClientName)
		}
	}
	return ""
}

func formatMCPDurationMs(ms int64) string {
	if ms < 0 {
		ms = 0
	}
	if ms < 1000 {
		return fmt.Sprintf("%dms", ms)
	}
	return fmt.Sprintf("%.1fs", float64(ms)/1000.0)
}
