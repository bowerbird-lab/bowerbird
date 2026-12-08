package nsapp

import (
	"fmt"
	"strconv"

	"bowerbird/internal/i18n"
	appui "bowerbird/pkg/ui"

	"github.com/owocc/bowerbird/shared/icons"

	nsgocore "github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/ui"
)

// WelcomeView renders the mobile-only connect onboarding screen: scan a pairing
// QR code, discover a computer on the LAN, or type its address and pairing
// code. It delegates state and pairing actions to welcomeController.
func WelcomeView(host *Host, ws *Workspace) func(cx *nsgocore.Scope) nsgocore.Node {
	return func(cx *nsgocore.Scope) nsgocore.Node {
		bindHostTheme(cx, host)
		ctrl := newWelcomeController(cx, host, ws)

		return langDynamic(host, func(cx *nsgocore.Scope, _ *i18n.Bundle) nsgocore.Node {
			colors := ui.ColorsOf(cx)

			return nsgocore.View{
				TestID: "welcome-view",
				Style:  ui.FillRest,
				StyleFunc: func() nsgocore.Style {
					safe := nsgocore.Insets(cx)
					return nsgocore.Style{
						Background: colors.Background(),
						Padding: nsgocore.Edges{
							Top:    safe.Top,
							Bottom: safe.Bottom,
							Left:   safe.Left,
							Right:  safe.Right,
						},
					}
				},
				Children: []nsgocore.Node{
					nsgocore.Scroll{
						Style: ui.FillRest,
						Children: []nsgocore.Node{
							nsgocore.View{
								TestID: "welcome-content",
								Style: nsgocore.Style{
									Padding: nsgocore.All(20),
									Gap:     14,
								},
								Children: []nsgocore.Node{
									ui.Text("Bowerbird", 28, ui.Bold, colors.Text),
									ui.Text("Connect to your computer", 17, ui.Semibold, colors.Text),
									ui.Text("Pair with a Bowerbird library on your computer to browse it from this device.", 13, ui.Regular, colors.Muted),

									nsgocore.Show{
										When: func() bool { return ctrl.modeSig.Get() == welcomeModeHome },
										Then: func(*nsgocore.Scope) nsgocore.Node {
											return renderWelcomeHomeActions(ctrl)
										},
									},

									nsgocore.Show{
										When: func() bool { return ctrl.modeSig.Get() == welcomeModeManual },
										Then: func(*nsgocore.Scope) nsgocore.Node {
											return renderWelcomeManual(cx, colors, ctrl)
										},
									},

									nsgocore.Show{
										When: func() bool { return ctrl.modeSig.Get() == welcomeModeDiscover },
										Then: func(*nsgocore.Scope) nsgocore.Node {
											return renderWelcomeDiscover(cx, colors, ctrl)
										},
									},

									nsgocore.Show{
										When: func() bool { return ctrl.state.statusMsgSig.Get() != "" },
										Then: func(*nsgocore.Scope) nsgocore.Node {
											return ui.Textf(ctrl.state.statusMsgSig.Get, 12, ui.Regular, colors.Muted)
										},
									},

									appui.Button(appui.ButtonSpec{
										TestID:    "welcome-skip-btn",
										Text:      "Use local library",
										Variant:   ui.ButtonGhost,
										FullWidth: true,
										Disabled:  ctrl.busy,
										OnPress: func() {
											if ws != nil {
												ws.DismissWelcome()
											}
										},
									}),
								},
							},
						},
					},
				},
			}
		})
	}
}

func renderWelcomeHomeActions(ctrl *welcomeController) nsgocore.Node {
	return nsgocore.View{
		TestID: "welcome-actions",
		Style:  nsgocore.Style{Gap: 10, Margin: nsgocore.Edges{Top: 6}},
		Children: []nsgocore.Node{
			appui.Button(appui.ButtonSpec{
				TestID:    "welcome-scan-btn",
				Text:      "Scan QR",
				Icon:      icons.ScanQrCode,
				Variant:   ui.ButtonPrimary,
				FullWidth: true,
				Disabled:  ctrl.busy,
				OnPress:   ctrl.startScan,
			}),
			appui.Button(appui.ButtonSpec{
				TestID:    "welcome-discover-btn",
				Text:      "Discover",
				Icon:      icons.Search,
				Variant:   ui.ButtonSecondary,
				FullWidth: true,
				Disabled:  ctrl.busy,
				OnPress:   ctrl.openDiscover,
			}),
			appui.Button(appui.ButtonSpec{
				TestID:    "welcome-manual-btn",
				Text:      "Enter Address",
				Icon:      icons.Keyboard,
				Variant:   ui.ButtonSecondary,
				FullWidth: true,
				Disabled:  ctrl.busy,
				OnPress:   func() { ctrl.modeSig.Set(welcomeModeManual) },
			}),
		},
	}
}

// renderWelcomeManual renders the typed-address panel: IP with automatic dots,
// an optional port that defaults to 17878, and the pairing code.
func renderWelcomeManual(_ *nsgocore.Scope, colors ui.Colors, ctrl *welcomeController) nsgocore.Node {
	return nsgocore.View{
		TestID: "welcome-manual-panel",
		Style:  nsgocore.Style{Gap: 10, Margin: nsgocore.Edges{Top: 6}},
		Children: []nsgocore.Node{
			appui.OutlineButton("welcome-back-btn", "Back", icons.ChevronLeft, func() {
				ctrl.modeSig.Set(welcomeModeHome)
			}),
			ui.Text("IP address", 12, ui.Medium, colors.Muted),
			ui.Input{
				TestID:      "welcome-ip-input",
				Placeholder: "192.168.1.8",
				Value:       ctrl.ipSig.Get,
				OnChange: func(next string) {
					ctrl.ipSig.Set(formatAutoIP(ctrl.ipSig.Get(), next))
				},
				OnSubmit: func(string) { ctrl.submitManual() },
				Style:    nsgocore.Style{Width: nsgocore.Pct(100)},
			},
			ui.Text("Port", 12, ui.Medium, colors.Muted),
			ui.Input{
				TestID:      "welcome-port-input",
				Placeholder: defaultPeerPort,
				Value:       ctrl.portSig.Get,
				OnChange:    ctrl.portSig.Set,
				OnSubmit:    func(string) { ctrl.submitManual() },
				Style:       nsgocore.Style{Width: nsgocore.Pct(100)},
			},
			ui.Text("Pairing code", 12, ui.Medium, colors.Muted),
			ui.Input{
				TestID:      "welcome-code-input",
				Placeholder: "6-digit code shown on your computer",
				Value:       ctrl.state.codeSig.Get,
				OnChange:    ctrl.state.codeSig.Set,
				OnSubmit:    func(string) { ctrl.submitManual() },
				Style:       nsgocore.Style{Width: nsgocore.Pct(100)},
			},
			appui.Button(appui.ButtonSpec{
				TestID:    "welcome-connect-btn",
				Text:      "Pair & Connect",
				Icon:      icons.ArrowRight,
				Variant:   ui.ButtonPrimary,
				FullWidth: true,
				Disabled:  ctrl.busy,
				OnPress:   ctrl.submitManual,
			}),
		},
	}
}

// renderWelcomeDiscover renders the LAN panel: the computers found on the
// network, each of which fills the address form for pairing.
func renderWelcomeDiscover(_ *nsgocore.Scope, colors ui.Colors, ctrl *welcomeController) nsgocore.Node {
	rows := make([]nsgocore.Node, 0, len(ctrl.state.discoveredSig.Get()))
	for i, item := range ctrl.state.discoveredSig.Get() {
		if len(item.Hosts) == 0 {
			continue
		}
		svc := item
		label := svc.Name
		if svc.Platform != "" {
			label += " · " + svc.Platform
		}
		rows = append(rows, nsgocore.View{
			TestID: fmt.Sprintf("welcome-service-%d", i),
			Style: nsgocore.Style{
				Direction:  nsgocore.Row,
				AlignItems: nsgocore.AlignCenter,
				Gap:        8,
			},
			Children: []nsgocore.Node{
				nsgocore.View{
					Style: nsgocore.Style{FlexGrow: 1},
					Children: []nsgocore.Node{
						ui.Text(label, 13, ui.Medium, colors.Text),
						ui.Text(fmt.Sprintf("%s:%d", svc.Hosts[0], svc.Port), 11, ui.Regular, colors.Muted),
					},
				},
				appui.SecondaryButton(fmt.Sprintf("welcome-use-%d", i), "Use", nil, func() {
					ctrl.ipSig.Set(svc.Hosts[0])
					ctrl.portSig.Set(strconv.Itoa(svc.Port))
					ctrl.state.statusMsgSig.Set("Enter the pairing code shown on " + svc.Name)
					ctrl.modeSig.Set(welcomeModeManual)
				}),
			},
		})
	}

	children := []nsgocore.Node{
		nsgocore.View{
			Style: nsgocore.Style{Direction: nsgocore.Row, AlignItems: nsgocore.AlignCenter, Gap: 8},
			Children: []nsgocore.Node{
				appui.OutlineButton("welcome-back-btn", "Back", icons.ChevronLeft, func() {
					ctrl.modeSig.Set(welcomeModeHome)
				}),
				appui.OutlineButton("welcome-refresh-btn", "Refresh", icons.RefreshCw, func() {
					ctrl.startDiscover()
				}),
			},
		},
		nsgocore.Show{
			When: func() bool { return ctrl.discoveringSig.Get() },
			Then: func(*nsgocore.Scope) nsgocore.Node {
				return ui.Text("Searching for computers on this network...", 12, ui.Regular, colors.Muted)
			},
		},
	}
	if len(rows) == 0 {
		children = append(children, ui.Text("No computers found yet. Make sure Bowerbird is running on the same network.", 12, ui.Regular, colors.Muted))
	}
	children = append(children, nsgocore.View{
		TestID:   "welcome-service-list",
		Style:    nsgocore.Style{Gap: 8},
		Children: rows,
	})

	return nsgocore.View{
		TestID:   "welcome-discover-panel",
		Style:    nsgocore.Style{Gap: 10, Margin: nsgocore.Edges{Top: 6}},
		Children: children,
	}
}
