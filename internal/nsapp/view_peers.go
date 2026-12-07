package nsapp

import (
	"context"
	"fmt"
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

func renderPeersModal(cx *nsgocore.Scope, host *Host, ws *Workspace) nsgocore.Node {
	if ws == nil || ws.peersOpen == nil {
		return nil
	}
	addressSig := nsgocore.NewSignal(cx, "")
	codeSig := nsgocore.NewSignal(cx, "")
	statusMsgSig := nsgocore.NewSignal(cx, "")
	busySig := nsgocore.NewSignal(cx, false)
	discoveredSig := nsgocore.NewSignalFunc(cx, []connect.Service(nil), nil)
	revSig := nsgocore.NewSignal(cx, 1)

	bump := func() { revSig.Set(revSig.Get() + 1) }

	postUI := ws.postUI
	if cx != nil {
		postUI = cx.Post
	}
	pairAndSave := func(targetAddr, code string) {
		if busySig.Get() {
			return
		}
		busySig.Set(true)
		statusMsgSig.Set("Connecting...")
		go func() {
			defer postUI(func() { busySig.Set(false) })
			ctx, cancel := context.WithTimeout(context.Background(), 12*time.Second)
			defer cancel()

			payload, err := connect.ParsePairingPayload(targetAddr)
			if err != nil {
				postUI(func() { statusMsgSig.Set(err.Error()) })
				return
			}
			if strings.TrimSpace(code) != "" {
				payload.Code = strings.TrimSpace(code)
			}
			devName := ""
			if host != nil {
				devName = host.PeerEnv().Device.Name
			}
			client := connect.New(connect.Config{DeviceName: devName})
			probe, err := connect.ProbePairingCandidates(ctx, client, payload.CandidateURLs())
			if err != nil {
				postUI(func() { statusMsgSig.Set("Peer unreachable: " + err.Error()) })
				return
			}
			client.SetSession(probe.BaseURL, "")
			token := payload.Token
			if token == "" && probe.Status.PairingRequired {
				if payload.Code == "" {
					postUI(func() { statusMsgSig.Set("Pairing code required") })
					return
				}
				pr, err := client.Pair(ctx, payload.Code)
				if err != nil {
					postUI(func() { statusMsgSig.Set("Pairing failed: " + err.Error()) })
					return
				}
				token = pr.Token
			}
			if host != nil && host.PeerStore() != nil {
				name := probe.Status.Name
				if name == "" {
					name = payload.Name
				}
				_ = host.PeerStore().Upsert(connect.PeerRecord{
					ID:          probe.Status.DeviceID,
					BaseURL:     probe.BaseURL,
					Token:       token,
					Name:        name,
					Platform:    probe.Status.Platform,
					LibraryName: probe.Status.Name,
				})
			}
			postUI(func() {
				addressSig.Set("")
				codeSig.Set("")
				statusMsgSig.Set("Paired with " + probe.BaseURL)
				bump()
			})
		}()
	}

	return langDynamic(host, func(cx *nsgocore.Scope, tr *i18n.Bundle) nsgocore.Node {
		return appDialog(cx, host, ws, appui.DialogSpec{
			TestID:       "peers-modal",
			Title:        "Peers & LAN Connect",
			Open:         ws.peersOpen.Get,
			OnOpenChange: func(v bool, _ base.Reason) { ws.peersOpen.Set(v) },
			Children: []nsgocore.Node{
				nsgocore.Dynamic(func(cx *nsgocore.Scope) nsgocore.Node {
					_ = revSig.Get()
					colors := ui.ColorsOf(cx)

					var srvStatus *core.MobileServerStatus
					var pairingURL string
					if ws.svc != nil {
						srvStatus, _ = ws.svc.GetMobileServerStatus()
						pairingURL, _ = ws.svc.GetMobilePairingURL()
					}

					serverChildren := []nsgocore.Node{
						ui.Text("This Device (Peer Server)", 13, ui.Semibold, colors.Text),
					}
					if srvStatus != nil {
						stateText := "Stopped"
						if srvStatus.Running {
							stateText = fmt.Sprintf("Listening on port %d · Code: %s", srvStatus.Port, srvStatus.PairingCode)
						}
						serverChildren = append(serverChildren,
							ui.Text(stateText, 12, ui.Regular, colors.Muted),
							nsgocore.View{
								Style: nsgocore.Style{Direction: nsgocore.Row, Gap: 8},
								Children: []nsgocore.Node{
									appui.SecondaryButton("peers-toggle-server", func() string {
										if srvStatus.Running {
											return "Stop Server"
										}
										return "Start Server"
									}(), nil, func() {
										if ws.svc != nil {
											_ = ws.svc.SetMobileServerEnabled(!srvStatus.Running)
											bump()
										}
									}),
									appui.OutlineButton("peers-regen-code", "New Code", icons.RefreshCw, func() {
										if ws.svc != nil {
											_, _ = ws.svc.RegenerateMobilePairingCode()
											bump()
										}
									}),
								},
							},
						)
						if srvStatus.Running && pairingURL != "" {
							if matrix, err := peerserver.QRCodeMatrix(pairingURL); err == nil {
								serverChildren = append(serverChildren, renderQRMatrix(cx, matrix, 3))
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
							serverChildren = append(serverChildren, nsgocore.View{
								Style: nsgocore.Style{Direction: nsgocore.Row, AlignItems: nsgocore.AlignCenter, Gap: 8},
								Children: []nsgocore.Node{
									nsgocore.View{Style: nsgocore.Style{FlexGrow: 1}, Children: []nsgocore.Node{
										ui.Text(label, 12, ui.Regular, colors.Text),
									}},
									appui.OutlineButton("", "Revoke", nil, func() {
										if ws.svc != nil {
											_ = ws.svc.RevokeMobileDevice(d.ID)
											bump()
										}
									}),
								},
							})
						}
					}

					connectChildren := []nsgocore.Node{
						ui.Text("Connect to Remote Peer", 13, ui.Semibold, colors.Text),
						ui.Input{
							TestID:      "peers-address-input",
							Placeholder: "192.168.1.8:17878 or bowerbird://pair?data=...",
							Value:       addressSig.Get,
							OnChange:    addressSig.Set,
						},
						ui.Input{
							TestID:      "peers-code-input",
							Placeholder: "6-digit pairing code (optional for QR link)",
							Value:       codeSig.Get,
							OnChange:    codeSig.Set,
						},
						nsgocore.View{
							Style: nsgocore.Style{Direction: nsgocore.Row, Gap: 8},
							Children: []nsgocore.Node{
								appui.PrimaryButton("peers-connect-btn", "Pair & Connect", nil, func() {
									pairAndSave(addressSig.Get(), codeSig.Get())
								}),
								appui.SecondaryButton("peers-discover-btn", "Discover", nil, func() {
									if host == nil || host.PeerEnv().Discovery == nil {
										statusMsgSig.Set("LAN discovery unavailable on this host")
										return
									}
									statusMsgSig.Set("Scanning LAN...")
									host.PeerEnv().Discovery.Browse(context.Background(), func(svcs []connect.Service, err error) {
										postUI(func() {
											if err != nil {
												statusMsgSig.Set("Discovery error: " + err.Error())
												return
											}
											discoveredSig.Set(svcs)
											statusMsgSig.Set(fmt.Sprintf("Found %d peer(s)", len(svcs)))
										})
									})
								}),
								nsgocore.Show{
									When: func() bool { return host != nil && host.PeerEnv().Scanner != nil },
									Then: func(*nsgocore.Scope) nsgocore.Node {
										return appui.SecondaryButton("peers-scan-btn", "Scan QR", icons.ScanQrCode, func() {
											host.PeerEnv().Scanner.Scan(func(payload string, cancelled bool, err error) {
												postUI(func() {
													if err != nil {
														statusMsgSig.Set("Scan error: " + err.Error())
														return
													}
													if !cancelled && payload != "" {
														pairAndSave(payload, "")
													}
												})
											})
										})
									},
								},
							},
						},
						nsgocore.Show{
							When: func() bool { return statusMsgSig.Get() != "" },
							Then: func(*nsgocore.Scope) nsgocore.Node {
								return ui.Text(statusMsgSig.Get(), 12, ui.Regular, colors.Muted)
							},
						},
					}

					for _, svc := range discoveredSig.Get() {
						s := svc
						if len(s.Hosts) == 0 {
							continue
						}
						target := fmt.Sprintf("http://%s:%d", s.Hosts[0], s.Port)
						connectChildren = append(connectChildren, nsgocore.View{
							Style: nsgocore.Style{Direction: nsgocore.Row, AlignItems: nsgocore.AlignCenter, Gap: 8},
							Children: []nsgocore.Node{
								nsgocore.View{Style: nsgocore.Style{FlexGrow: 1}, Children: []nsgocore.Node{
									ui.Text(fmt.Sprintf("%s (%s)", s.Name, target), 12, ui.Regular, colors.Text),
								}},
								appui.OutlineButton("", "Fill", nil, func() {
									addressSig.Set(target)
								}),
							},
						})
					}

					if host != nil && host.PeerStore() != nil {
						for _, p := range host.PeerStore().List() {
							rec := p
							connectChildren = append(connectChildren, nsgocore.View{
								Style: nsgocore.Style{Direction: nsgocore.Row, AlignItems: nsgocore.AlignCenter, Gap: 8},
								Children: []nsgocore.Node{
									nsgocore.View{Style: nsgocore.Style{FlexGrow: 1}, Children: []nsgocore.Node{
										ui.Text(fmt.Sprintf("%s · %s", rec.Name, rec.BaseURL), 12, ui.Regular, colors.Text),
									}},
									appui.OutlineButton("", "Remove", nil, func() {
										_ = host.PeerStore().Remove(rec.BaseURL)
										bump()
									}),
								},
							})
						}
					}

					return nsgocore.Scroll{
						Style: nsgocore.Style{MaxHeight: nsgocore.Pt(460)},
						Children: []nsgocore.Node{
							nsgocore.View{
								Style:    nsgocore.Style{Gap: 14},
								Children: append(serverChildren, connectChildren...),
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
