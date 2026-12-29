package nsapp

import (
	"context"
	"fmt"
	"strconv"
	"strings"
	"time"

	"bowerbird/core"
	"bowerbird/internal/i18n"
	"bowerbird/pkg/connect"
	"bowerbird/pkg/peerserver"
	appui "bowerbird/pkg/ui"

	"github.com/nsgo-dev/nsgo/base"
	nsgocore "github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/ui"
	"github.com/owocc/bowerbird/shared/icons"
)

type peerViewState struct {
	addressSig    *nsgocore.Signal[string]
	codeSig       *nsgocore.Signal[string]
	statusMsgSig  *nsgocore.Signal[string]
	busySig       *nsgocore.Signal[bool]
	discoveredSig *nsgocore.Signal[[]connect.Service]
	revSig        *nsgocore.Signal[int]
	postUI        func(func())
	postApp       func(func())
	host          *Host
	ws            *Workspace
	svc           *core.Service
}

func newPeerViewState(cx *nsgocore.Scope, host *Host, ws *Workspace) *peerViewState {
	var svc *core.Service
	var postUI func(func())
	var postApp func(func())
	if ws != nil {
		svc = ws.svc
		postUI = ws.postUI
		postApp = ws.postMain
	}
	if svc == nil && host != nil {
		svc = host.svc
	}
	if postApp == nil && host != nil {
		postApp = host.Post
	}
	if cx != nil {
		postUI = cx.Post
		if postApp == nil {
			postApp = cx.Post
		}
	}
	return &peerViewState{
		addressSig:    nsgocore.NewSignal(cx, ""),
		codeSig:       nsgocore.NewSignal(cx, ""),
		statusMsgSig:  nsgocore.NewSignal(cx, ""),
		busySig:       nsgocore.NewSignal(cx, false),
		discoveredSig: nsgocore.NewSignalFunc(cx, []connect.Service(nil), nil),
		revSig:        nsgocore.NewSignal(cx, 1),
		postUI:        postUI,
		postApp:       postApp,
		host:          host,
		ws:            ws,
		svc:           svc,
	}
}

func (s *peerViewState) bump() {
	s.revSig.Set(s.revSig.Get() + 1)
}

func (s *peerViewState) pairAndSave(targetAddr, code string) {
	if s.busySig.Get() {
		return
	}
	s.busySig.Set(true)
	s.statusMsgSig.Set("Connecting...")
	go func() {
		defer s.postUI(func() { s.busySig.Set(false) })
		ctx, cancel := context.WithTimeout(context.Background(), 12*time.Second)
		defer cancel()

		payload, err := connect.ParsePairingPayload(targetAddr)
		if err != nil {
			s.postUI(func() { s.statusMsgSig.Set(err.Error()) })
			return
		}
		if strings.TrimSpace(code) != "" {
			payload.Code = strings.TrimSpace(code)
		}
		devName := ""
		if s.host != nil {
			devName = s.host.PeerEnv().Device.Name
		}
		client := connect.New(connect.Config{DeviceName: devName})
		probe, err := connect.ProbePairingCandidates(ctx, client, payload.CandidateURLs())
		if err != nil {
			s.postUI(func() { s.statusMsgSig.Set("Peer unreachable: " + err.Error()) })
			return
		}
		client.SetSession(probe.BaseURL, "")
		token := payload.Token
		if token == "" && probe.Status.PairingRequired {
			if payload.Code == "" {
				s.postUI(func() { s.statusMsgSig.Set("Pairing code required") })
				return
			}
			pr, err := client.Pair(ctx, payload.Code)
			if err != nil {
				s.postUI(func() { s.statusMsgSig.Set("Pairing failed: " + err.Error()) })
				return
			}
			token = pr.Token
		}
		name := strings.TrimSpace(probe.Status.HostName)
		if name == "" {
			name = strings.TrimSpace(probe.Status.Name)
		}
		if name == "" {
			name = strings.TrimSpace(payload.Name)
		}
		rec := connect.PeerRecord{
			ID:          probe.Status.DeviceID,
			BaseURL:     probe.BaseURL,
			Token:       token,
			Name:        name,
			Platform:    probe.Status.Platform,
			LibraryName: probe.Status.Name,
		}
		if rec.ID == "" {
			rec.ID = rec.BaseURL
		}
		rec.LastUsedAt = time.Now().UnixMilli()
		if s.host != nil && s.host.PeerStore() != nil {
			_ = s.host.PeerStore().Upsert(rec)
			_ = s.host.PeerStore().SetActive(rec.ID)
		}
		s.postUI(func() {
			s.addressSig.Set("")
			s.codeSig.Set("")
			s.statusMsgSig.Set("Paired with " + probe.BaseURL)
			s.bump()
		})
		if s.ws != nil {
			postApp := s.postApp
			if postApp == nil {
				postApp = s.ws.postMain
			}
			postApp(func() {
				s.ws.ConnectRemotePeer(rec)
				if s.ws.peersOpen != nil {
					s.ws.peersOpen.Set(false)
				}
			})
		}
	}()
}

func renderPeerServerNodes(cx *nsgocore.Scope, s *peerViewState) []nsgocore.Node {
	_ = s.revSig.Get()
	colors := ui.ColorsOf(cx)

	var srvStatus *core.MobileServerStatus
	var pairingURL string
	if s.svc != nil {
		srvStatus, _ = s.svc.GetMobileServerStatus()
		pairingURL, _ = s.svc.GetMobilePairingURL()
	}

	nodes := []nsgocore.Node{
		appui.Text("This Device (Peer Server)", 13, ui.Semibold, colors.Text),
	}
	if srvStatus == nil {
		return nodes
	}

	stateText := "Stopped"
	if srvStatus.Running {
		stateText = fmt.Sprintf("Listening on port %d · Code: %s", srvStatus.Port, srvStatus.PairingCode)
	}
	nodes = append(nodes,
		appui.Text(stateText, 12, ui.Regular, colors.Muted),
		nsgocore.View{
			Style: nsgocore.Style{Direction: nsgocore.Row, Gap: 8},
			Children: []nsgocore.Node{
				appui.SecondaryButton("peers-toggle-server", func() string {
					if srvStatus.Running {
						return "Stop Server"
					}
					return "Start Server"
				}(), nil, func() {
					if s.svc != nil {
						_ = s.svc.SetMobileServerEnabled(!srvStatus.Running)
						s.bump()
					}
				}),
				appui.OutlineButton("peers-regen-code", "New Code", icons.RefreshCw, func() {
					if s.svc != nil {
						_, _ = s.svc.RegenerateMobilePairingCode()
						s.bump()
					}
				}),
			},
		},
	)
	if srvStatus.Running && pairingURL != "" {
		if matrix, err := peerserver.QRCodeMatrix(pairingURL); err == nil {
			nodes = append(nodes, renderQRMatrix(cx, matrix, 3))
		}
	}
	for _, dev := range srvStatus.Devices {
		d := dev
		label := d.Name
		if d.Platform != "" {
			label += " (" + d.Platform + ")"
		}
		if d.Connected {
			label += " · Online"
		}
		nodes = append(nodes, nsgocore.View{
			Style: nsgocore.Style{Direction: nsgocore.Row, AlignItems: nsgocore.AlignCenter, Gap: 8},
			Children: []nsgocore.Node{
				nsgocore.View{Style: nsgocore.Style{FlexGrow: 1}, Children: []nsgocore.Node{
					appui.Text(label, 12, ui.Regular, colors.Text),
				}},
				appui.OutlineButton("", "Revoke", nil, func() {
					if s.svc != nil {
						_ = s.svc.RevokeMobileDevice(d.ID)
						s.bump()
					}
				}),
			},
		})
	}
	return nodes
}

func renderPeerConnectNodes(cx *nsgocore.Scope, s *peerViewState, tr *i18n.Bundle) []nsgocore.Node {
	_ = s.revSig.Get()
	colors := ui.ColorsOf(cx)
	t := func(key, fallback string) string {
		if tr != nil {
			if v := tr.T(key); v != "" && v != key {
				return v
			}
		}
		return fallback
	}

	nodes := []nsgocore.Node{
		appui.Text(t("settings.mobile.connectOtherTitle", "Connect to Another Device"), 13, ui.Semibold, colors.Text),
		appui.Input(appui.InputSpec{
			TestID:      "peers-address-input",
			Placeholder: "192.168.1.8:17878 or bowerbird://pair?data=...",
			Value:       s.addressSig.Get,
			OnChange:    s.addressSig.Set,
			FullWidth:   true,
		}),
		appui.Input(appui.InputSpec{
			TestID:      "peers-code-input",
			Placeholder: "6-digit pairing code (optional for QR link)",
			Value:       s.codeSig.Get,
			OnChange:    s.codeSig.Set,
			FullWidth:   true,
		}),
		nsgocore.View{
			Style: nsgocore.Style{Direction: nsgocore.Row, Gap: 8},
			Children: []nsgocore.Node{
				appui.PrimaryButton("peers-connect-btn", "Pair & Connect", nil, func() {
					s.pairAndSave(s.addressSig.Get(), s.codeSig.Get())
				}),
				appui.SecondaryButton("peers-discover-btn", "Discover", nil, func() {
					if s.host == nil || s.host.PeerEnv().Discovery == nil {
						s.statusMsgSig.Set("LAN discovery unavailable on this host")
						return
					}
					s.statusMsgSig.Set("Scanning LAN...")
					s.host.PeerEnv().Discovery.Browse(context.Background(), func(svcs []connect.Service, err error) {
						s.postUI(func() {
							if err != nil {
								s.statusMsgSig.Set("Discovery error: " + err.Error())
								return
							}
							s.discoveredSig.Set(svcs)
							s.statusMsgSig.Set(fmt.Sprintf("Found %d peer(s)", len(svcs)))
						})
					})
				}),
				nsgocore.Show{
					When: func() bool { return s.host != nil && s.host.PeerEnv().Scanner != nil },
					Then: func(*nsgocore.Scope) nsgocore.Node {
						return appui.SecondaryButton("peers-scan-btn", "Scan QR", icons.ScanQrCode, func() {
							s.host.PeerEnv().Scanner.Scan(func(payload string, cancelled bool, err error) {
								s.postUI(func() {
									if err != nil {
										s.statusMsgSig.Set("Scan error: " + err.Error())
										return
									}
									if !cancelled && payload != "" {
										s.pairAndSave(payload, "")
									}
								})
							})
						})
					},
				},
			},
		},
		nsgocore.Show{
			When: func() bool { return s.statusMsgSig.Get() != "" },
			Then: func(*nsgocore.Scope) nsgocore.Node {
				return appui.Text(s.statusMsgSig.Get(), 12, ui.Regular, colors.Muted)
			},
		},
	}

	for _, svc := range s.discoveredSig.Get() {
		item := svc
		if len(item.Hosts) == 0 {
			continue
		}
		target := fmt.Sprintf("http://%s:%d", item.Hosts[0], item.Port)
		nodes = append(nodes, nsgocore.View{
			Style: nsgocore.Style{Direction: nsgocore.Row, AlignItems: nsgocore.AlignCenter, Gap: 8},
			Children: []nsgocore.Node{
				nsgocore.View{Style: nsgocore.Style{FlexGrow: 1}, Children: []nsgocore.Node{
					appui.Text(fmt.Sprintf("%s (%s)", item.Name, target), 12, ui.Regular, colors.Text),
				}},
				appui.OutlineButton("", "Fill", nil, func() {
					s.addressSig.Set(target)
				}),
			},
		})
	}

	if s.host != nil && s.host.PeerStore() != nil {
		saved := s.host.PeerStore().List()
		if len(saved) > 0 {
			nodes = append(nodes, appui.SectionHeader(cx, t("settings.mobile.savedDevicesTitle", "Saved Devices"), nil))
		}
		var activePeer *connect.PeerRecord
		if s.ws != nil {
			activePeer = s.ws.RemotePeer()
		}
		for _, p := range saved {
			rec := p
			isActive := activePeer != nil && ((rec.ID != "" && activePeer.ID == rec.ID) || (rec.BaseURL != "" && activePeer.BaseURL == rec.BaseURL))
			label := rec.Name
			if rec.Platform != "" {
				label += " (" + rec.Platform + ")"
			}
			label += " · " + rec.BaseURL
			rowChildren := []nsgocore.Node{
				nsgocore.View{Style: nsgocore.Style{FlexGrow: 1, FlexShrink: nsgocore.Shrink(1)}, Children: []nsgocore.Node{
					appui.Text(label, 12, ui.Regular, colors.Text),
				}},
			}
			if isActive {
				rowChildren = append(rowChildren,
					appui.Badge(t("settings.mobile.connectedBadge", "Active"), ui.BadgeSuccess),
					appui.OutlineButton("peers-disconnect-"+rec.ID, t("settings.mobile.disconnect", "Disconnect"), nil, func() {
						if s.ws != nil {
							s.ws.DisconnectRemotePeer()
						}
						s.bump()
					}),
				)
			} else {
				rowChildren = append(rowChildren,
					appui.SecondaryButton("peers-open-"+rec.ID, t("settings.mobile.connect", "Connect"), nil, func() {
						if s.ws != nil {
							s.ws.ConnectRemotePeer(rec)
							if s.ws.peersOpen != nil {
								s.ws.peersOpen.Set(false)
							}
						}
						s.bump()
					}),
				)
			}
			removeKey := rec.ID
			if removeKey == "" {
				removeKey = rec.BaseURL
			}
			rowChildren = append(rowChildren, appui.OutlineButton("", t("settings.mobile.remove", "Remove"), nil, func() {
				_ = s.host.PeerStore().Remove(removeKey)
				if isActive && s.ws != nil {
					s.ws.DisconnectRemotePeer()
				}
				s.bump()
			}))
			nodes = append(nodes, appui.SurfaceBox(cx, appui.SurfaceBoxSpec{
				Style: nsgocore.Style{
					Direction:    nsgocore.Row,
					AlignItems:   nsgocore.AlignCenter,
					Gap:          8,
					Padding:      nsgocore.Symmetric(6, 10),
					CornerRadius: 8,
				},
				Children: rowChildren,
			}))
		}
	}

	return nodes
}

func renderPeersModal(cx *nsgocore.Scope, host *Host, ws *Workspace) nsgocore.Node {
	if ws == nil || ws.peersOpen == nil {
		return nil
	}
	state := newPeerViewState(cx, host, ws)

	return langDynamic(host, func(cx *nsgocore.Scope, tr *i18n.Bundle) nsgocore.Node {
		return appDialog(cx, host, ws, appui.DialogSpec{
			TestID:       "peers-modal",
			Title:        tr.T("settings.mobile.title"),
			Open:         ws.peersOpen.Get,
			OnOpenChange: func(v bool, _ base.Reason) { ws.peersOpen.Set(v) },
			Children: []nsgocore.Node{
				nsgocore.Dynamic(func(cx *nsgocore.Scope) nsgocore.Node {
					children := append(renderPeerServerNodes(cx, state), renderPeerConnectNodes(cx, state, tr)...)
					return nsgocore.Scroll{
						Style: nsgocore.Style{MaxHeight: nsgocore.Pt(460)},
						Children: []nsgocore.Node{
							nsgocore.View{
								Style:    nsgocore.Style{Gap: 14},
								Children: children,
							},
						},
					}
				}),
			},
			Footer: []nsgocore.Node{
				appui.OutlineButton("peers-close-btn", tr.T("common.cancel"), nil, func() {
					ws.peersOpen.Set(false)
				}),
			},
		})
	})
}

func renderQRMatrix(cx *nsgocore.Scope, matrix [][]bool, cellSize int) nsgocore.Node {
	if len(matrix) == 0 {
		return nil
	}
	colors := ui.ColorsOf(cx)
	total := nsgocore.Points(len(matrix) * cellSize)
	return nsgocore.View{
		TestID: "peers-qr-matrix",
		Style: nsgocore.Style{
			Padding:      nsgocore.All(6),
			CornerRadius: 8,
			Background:   colors.Surface(),
			AlignSelf:    nsgocore.AlignStart,
		},
		Children: []nsgocore.Node{
			nsgocore.Canvas{
				Style: nsgocore.Style{
					Width:  nsgocore.Pt(total),
					Height: nsgocore.Pt(total),
				},
				Draw: func(d *nsgocore.Drawing, _ nsgocore.Size) {
					d.SetFillColor(colors.Surface())
					d.FillRect(0, 0, float32(total), float32(total))
					d.SetFillColor(colors.Text())
					cs := float32(cellSize)
					for r, row := range matrix {
						for c, dark := range row {
							if dark {
								d.FillRect(float32(c)*cs, float32(r)*cs, cs, cs)
							}
						}
					}
				},
			},
		},
	}
}

func renderMobileSettingsCategory(cx *nsgocore.Scope, host *Host, ws *Workspace, tr *i18n.Bundle) ui.SettingsCategory {
	state := newPeerViewState(cx, host, ws)
	svc := state.svc
	portDraft := nsgocore.NewSignal(cx, "")
	if svc != nil {
		if st, err := svc.GetMobileServerStatus(); err == nil && st != nil && st.Port > 0 {
			portDraft.Set(strconv.Itoa(st.Port))
		}
	}

	return ui.SettingsCategory{
		ID:    "mobile",
		Title: tr.T("settings.nav.mobile"),
		Icon:  settingsCatIcon(icons.ScanQrCode),
		Groups: []ui.SettingsGroup{
			{
				ID:    "mobile-server",
				Title: tr.T("settings.mobile.server"),
				Items: []ui.SettingsItem{
					{
						ID:          "mobile-server-enabled",
						Title:       tr.T("settings.mobile.enabled"),
						Description: tr.T("settings.mobile.enabledHelp"),
						Control: appSwitch(cx, host, ws, "settings-mobile-enabled", func() bool {
							_ = state.revSig.Get()
							if svc == nil {
								return false
							}
							st, err := svc.GetMobileServerStatus()
							return err == nil && st != nil && st.Enabled
						}, func(v bool) {
							if svc == nil {
								return
							}
							if err := svc.SetMobileServerEnabled(v); err != nil {
								state.statusMsgSig.Set(err.Error())
							}
							if st, err := svc.GetMobileServerStatus(); err == nil && st != nil && st.Port > 0 {
								portDraft.Set(strconv.Itoa(st.Port))
							}
							state.bump()
						}),
					},
					{
						ID:          "mobile-share-notify",
						Title:       tr.T("settings.mobile.shareNotify"),
						Description: tr.T("settings.mobile.shareNotifyHelp"),
						Control: appSwitch(cx, host, ws, "settings-mobile-share-notify", func() bool {
							_ = state.revSig.Get()
							return svc != nil && svc.IsMobileShareNotifyEnabled()
						}, func(v bool) {
							if svc != nil {
								_ = svc.SetMobileShareNotifyEnabled(v)
								state.bump()
							}
						}),
					},
					{
						ID:          "mobile-server-port",
						Title:       tr.T("settings.mobile.port"),
						Description: tr.T("settings.mobile.portHelp"),
						Control: nsgocore.View{
							Style: nsgocore.Style{Direction: nsgocore.Row, AlignItems: nsgocore.AlignCenter, Gap: 8},
							Children: []nsgocore.Node{
								ui.Input{
									TestID:      "settings-mobile-port-input",
									Placeholder: "17878",
									Style:       nsgocore.Style{Width: nsgocore.Pt(96)},
									Value:       portDraft.Get,
									OnChange:    portDraft.Set,
								},
								appui.OutlineButton("settings-mobile-port-apply", tr.T("settings.mobile.applyPort"), nil, func() {
									if svc == nil {
										return
									}
									port, err := strconv.Atoi(strings.TrimSpace(portDraft.Get()))
									if err != nil || port < 1 || port > 65535 {
										state.statusMsgSig.Set(tr.T("settings.mobile.portInvalid"))
										return
									}
									if err := svc.SetMobileServerPort(port); err != nil {
										state.statusMsgSig.Set(err.Error())
										return
									}
									state.statusMsgSig.Set(tr.Tf("settings.mobile.portChanged", map[string]any{"port": port}))
									state.bump()
								}),
							},
						},
					},
					{
						ID:          "mobile-pairing-qr",
						Title:       tr.T("settings.mobile.qrTitle"),
						Description: tr.T("settings.mobile.qrDesc"),
						Stacked:     true,
						Content: nsgocore.Dynamic(func(cx *nsgocore.Scope) nsgocore.Node {
							_ = state.revSig.Get()
							colors := ui.ColorsOf(cx)
							if svc == nil {
								return appui.Text(tr.T("settings.mobile.qrUnavailable"), 12, ui.Regular, colors.Muted)
							}
							st, err := svc.GetMobileServerStatus()
							if err != nil || st == nil || !st.Running {
								return appui.Text(tr.T("settings.mobile.qrUnavailable"), 12, ui.Regular, colors.Muted)
							}
							pairingURL, _ := svc.GetMobilePairingURL()
							nodes := []nsgocore.Node{
								nsgocore.View{
									Style: nsgocore.Style{Direction: nsgocore.Row, AlignItems: nsgocore.AlignCenter, Gap: 14},
									Children: []nsgocore.Node{
										func() nsgocore.Node {
											if pairingURL == "" {
												return nil
											}
											if matrix, err := peerserver.QRCodeMatrix(pairingURL); err == nil {
												return renderQRMatrix(cx, matrix, 3)
											}
											return nil
										}(),
										nsgocore.View{
											Style: nsgocore.Style{Gap: 8, AlignItems: nsgocore.AlignStart},
											Children: []nsgocore.Node{
												appui.Text(tr.T("settings.mobile.pairingCode"), 11.5, ui.Regular, colors.Muted),
												nsgocore.View{
													Style: nsgocore.Style{Direction: nsgocore.Row, AlignItems: nsgocore.AlignCenter, Gap: 8},
													Children: []nsgocore.Node{
														nsgocore.View{
															Style: nsgocore.Style{
																Padding:      nsgocore.Symmetric(4, 10),
																CornerRadius: 8,
																BorderWidth:  1,
															},
															StyleFunc: func() nsgocore.Style {
																return nsgocore.Style{
																	Background:  settingsInnerBg(cx),
																	BorderColor: settingsBorderColor(cx),
																}
															},
															Children: []nsgocore.Node{
																nsgocore.Text{
																	Content:   st.PairingCode,
																	Style:     nsgocore.Style{FontSize: 17, FontWeight: ui.Bold, FontFamily: ui.Mono, LetterSpacing: 2},
																	StyleFunc: appui.Colored(colors.Text),
																},
															},
														},
														appui.OutlineButton("peers-regen-code", tr.T("settings.mobile.regenerate"), icons.RefreshCw, func() {
															_, _ = svc.RegenerateMobilePairingCode()
															state.bump()
														}),
													},
												},
											},
										},
									},
								},
							}
							return nsgocore.View{Style: nsgocore.Style{Gap: 10}, Children: nodes}
						}),
					},
					{
						ID:          "mobile-discovery-networks",
						Title:       tr.T("settings.mobile.discoveryNetworks"),
						Description: tr.T("settings.mobile.discoveryNetworksDesc"),
						Stacked:     true,
						Content: nsgocore.Dynamic(func(cx *nsgocore.Scope) nsgocore.Node {
							_ = state.revSig.Get()
							colors := ui.ColorsOf(cx)
							if svc == nil {
								return appui.Text(tr.T("settings.mobile.noNetworksFound"), 12, ui.Regular, colors.Muted)
							}
							st, err := svc.GetMobileServerStatus()
							if err != nil || st == nil || len(st.AvailableNetworks) == 0 {
								return appui.Text(tr.T("settings.mobile.noNetworksFound"), 12, ui.Regular, colors.Muted)
							}
							rows := make([]nsgocore.Node, 0, len(st.AvailableNetworks)+1)
							anySelected := false
							for _, iface := range st.AvailableNetworks {
								n := iface
								if n.Selected {
									anySelected = true
								}
								typeLabel := tr.T("settings.mobile.netOther")
								badgeVariant := ui.BadgeNeutral
								switch n.Type {
								case "lan":
									typeLabel = tr.T("settings.mobile.netLan")
									badgeVariant = ui.BadgeAccent
								case "tailscale":
									typeLabel = tr.T("settings.mobile.netTailscale")
									badgeVariant = ui.BadgeAccent
								}
								rows = append(rows, nsgocore.View{
									Style: nsgocore.Style{
										Direction:      nsgocore.Row,
										AlignItems:     nsgocore.AlignCenter,
										JustifyContent: nsgocore.JustifySpaceBetween,
										Gap:            8,
										Padding:        nsgocore.Symmetric(9, 12),
										CornerRadius:   9,
										BorderWidth:    1,
									},
									StyleFunc: func() nsgocore.Style {
										return nsgocore.Style{
											Background:  settingsInnerBg(cx),
											BorderColor: settingsBorderColor(cx),
										}
									},
									Children: []nsgocore.Node{
										nsgocore.View{
											Style: nsgocore.Style{FlexGrow: 1, Gap: 1},
											Children: []nsgocore.Node{
												appui.Text(n.Name, 13, ui.Medium, colors.Text),
												nsgocore.Text{
													Content:   strings.Join(n.IPs, ", "),
													Style:     nsgocore.Style{FontSize: 11, FontFamily: ui.Mono},
													StyleFunc: appui.Colored(colors.Muted),
												},
											},
										},
										appui.Badge(typeLabel, badgeVariant),
										appSwitch(cx, host, ws, "settings-mobile-net-"+n.ID, func() bool { return n.Selected }, func(checked bool) {
											next := make([]string, 0, len(st.AvailableNetworks))
											for _, cand := range st.AvailableNetworks {
												keep := cand.Selected
												if cand.ID == n.ID {
													keep = checked
												}
												if keep {
													next = append(next, cand.ID)
												}
											}
											if err := svc.SetMobileAllowedNetworks(next); err != nil {
												state.statusMsgSig.Set(err.Error())
											}
											state.bump()
										}),
									},
								})
							}
							if !anySelected {
								rows = append(rows, appui.Text(tr.T("settings.mobile.noNetworksSelected"), 12, ui.Regular, colors.Muted))
							}
							return nsgocore.View{Style: nsgocore.Style{Gap: 8}, Children: rows}
						}),
					},
				},
			},
			{
				ID:    "mobile-connect",
				Title: tr.T("settings.mobile.title"),
				Items: []ui.SettingsItem{
					{
						ID:      "mobile-peer-connect",
						Title:   tr.T("settings.mobile.sourcePairing"),
						Stacked: true,
						Content: nsgocore.Dynamic(func(cx *nsgocore.Scope) nsgocore.Node {
							return nsgocore.View{
								Style:    nsgocore.Style{Gap: 10},
								Children: renderPeerConnectNodes(cx, state, tr),
							}
						}),
					},
				},
			},
			{
				ID:    "mobile-devices",
				Title: tr.T("settings.mobile.devices"),
				Items: []ui.SettingsItem{
					{
						ID:          "mobile-devices-list",
						Title:       tr.T("settings.mobile.connectedDevicesTitle"),
						Description: tr.T("settings.mobile.connectedDevicesDesc"),
						Stacked:     true,
						Content: nsgocore.Dynamic(func(cx *nsgocore.Scope) nsgocore.Node {
							_ = state.revSig.Get()
							colors := ui.ColorsOf(cx)
							if svc == nil {
								return appui.Text(tr.T("settings.mobile.noDevices"), 12, ui.Regular, colors.Muted)
							}
							st, err := svc.GetMobileServerStatus()
							if err != nil || st == nil || len(st.Devices) == 0 {
								return appui.Text(tr.T("settings.mobile.noDevices"), 12, ui.Regular, colors.Muted)
							}
							rows := make([]nsgocore.Node, 0, len(st.Devices))
							for _, dev := range st.Devices {
								d := dev
								label := d.Name
								if d.Platform != "" {
									label += " (" + d.Platform + ")"
								}
								if d.Connected {
									label += " · " + tr.T("settings.mobile.online")
								} else {
									label += " · " + tr.T("settings.mobile.offline")
								}
								rows = append(rows, nsgocore.View{
									Style: nsgocore.Style{Direction: nsgocore.Row, AlignItems: nsgocore.AlignCenter, Gap: 8},
									Children: []nsgocore.Node{
										nsgocore.View{Style: nsgocore.Style{FlexGrow: 1}, Children: []nsgocore.Node{
											appui.Text(label, 12, ui.Regular, colors.Text),
										}},
										appui.OutlineButton("", tr.T("settings.mobile.revoke"), nil, func() {
											_ = svc.RevokeMobileDevice(d.ID)
											state.bump()
										}),
									},
								})
							}
							return nsgocore.View{Style: nsgocore.Style{Gap: 6}, Children: rows}
						}),
					},
				},
			},
		},
	}
}
