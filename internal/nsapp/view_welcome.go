package nsapp

import (
	"context"
	"fmt"
	"strconv"
	"strings"

	"bowerbird/internal/i18n"
	"bowerbird/pkg/connect"
	appui "bowerbird/pkg/ui"

	"github.com/owocc/bowerbird/shared/icons"

	nsgocore "github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/ui"
)

// Welcome screen modes. The home mode lists the three ways to reach a
// computer; the other two open the panel that entry needs.
const (
	welcomeModeHome     = ""
	welcomeModeDiscover = "discover"
	welcomeModeManual   = "manual"
)

// defaultPeerPort is the port a Bowerbird peer server listens on unless the
// user changed it, used when the address field leaves it out.
const defaultPeerPort = "17878"

// formatAutoIP automatically inserts '.' after every 3 digits while typing an
// IPv4 address, allows typing '.' after 1-2 digits to advance to the next
// octet, and collapses accidental '..'.
func formatAutoIP(prev, next string) string {
	trimmed := strings.TrimSpace(next)
	if strings.HasPrefix(trimmed, "http://") || strings.HasPrefix(trimmed, "https://") {
		return trimmed
	}
	var clean strings.Builder
	lastDot := false
	for i := 0; i < len(next); i++ {
		ch := next[i]
		if ch >= '0' && ch <= '9' {
			clean.WriteByte(ch)
			lastDot = false
		} else if ch == '.' && clean.Len() > 0 && !lastDot {
			clean.WriteByte('.')
			lastDot = true
		}
	}
	cleaned := clean.String()
	if len(cleaned) < len(prev) {
		return cleaned
	}
	parts := strings.Split(cleaned, ".")
	if len(parts) > 4 {
		parts = parts[:4]
	}
	var out []string
	for i, part := range parts {
		for len(part) > 3 && len(out) < 3 {
			out = append(out, part[:3])
			part = part[3:]
		}
		if len(out) == 3 && len(part) > 3 {
			part = part[:3]
		}
		out = append(out, part)
		if i == len(parts)-1 && len(part) == 3 && len(out) < 4 {
			out = append(out, "")
		}
	}
	if len(out) > 4 {
		out = out[:4]
	}
	return strings.Join(out, ".")
}

// buildAddressFromIPPort joins a typed IP and port into an address the pairing
// payload parser accepts, defaulting the port to 17878.
func buildAddressFromIPPort(ipRaw, portRaw string) string {
	ip := strings.TrimSpace(ipRaw)
	if ip == "" {
		return ""
	}
	if strings.HasPrefix(ip, "http://") || strings.HasPrefix(ip, "https://") {
		return ip
	}
	parts := strings.Split(ip, ".")
	var cleanParts []string
	for _, p := range parts {
		p = strings.TrimSpace(p)
		if p == "" {
			continue
		}
		if n, err := strconv.Atoi(p); err == nil {
			cleanParts = append(cleanParts, strconv.Itoa(n))
		} else {
			cleanParts = append(cleanParts, p)
		}
	}
	host := strings.Join(cleanParts, ".")
	if host == "" {
		return ""
	}
	if strings.Contains(host, ":") {
		return host
	}
	port := strings.TrimSpace(portRaw)
	if port == "" {
		port = defaultPeerPort
	}
	return host + ":" + port
}

// mobileWelcomeVisible reports whether the mobile connect onboarding screen
// takes over the main view: on mobile, until a peer has been paired or the
// user leaves the screen. Desktop never shows it, and a mobile install that
// already has a paired peer skips it.
func mobileWelcomeVisible(host *Host, ws *Workspace) bool {
	if host == nil || ws == nil || !host.IsMobile() {
		return false
	}
	if ws.welcomeDismissed != nil && ws.welcomeDismissed.Get() {
		return false
	}
	if ws.peerRev != nil {
		_ = ws.peerRev.Get()
	}
	if ws.IsRemote() {
		return false
	}
	if store := host.PeerStore(); store != nil && len(store.List()) > 0 {
		return false
	}
	return true
}

// WelcomeView renders the mobile-only connect onboarding screen: scan a pairing
// QR code, discover a computer on the LAN, or type its address and pairing
// code. It reuses peerViewState for every network step and leaves the screen
// once a peer connects.
func WelcomeView(host *Host, ws *Workspace) func(cx *nsgocore.Scope) nsgocore.Node {
	return func(cx *nsgocore.Scope) nsgocore.Node {
		bindHostTheme(cx, host)

		state := newPeerViewState(cx, host, ws)
		modeSig := nsgocore.NewSignal(cx, welcomeModeHome)
		ipSig := nsgocore.NewSignal(cx, "")
		portSig := nsgocore.NewSignal(cx, "")
		discoveringSig := nsgocore.NewSignal(cx, false)
		browsing := false

		cx.Cleanup(func() {
			if !browsing || host == nil {
				return
			}
			if d := host.PeerEnv().Discovery; d != nil {
				d.Stop()
			}
		})

		startScan := func() {
			var scanner connect.Scanner
			if host != nil {
				scanner = host.PeerEnv().Scanner
			}
			if scanner == nil {
				state.statusMsgSig.Set("QR scanning is unavailable on this device")
				return
			}
			state.statusMsgSig.Set("Opening camera...")
			scanner.Scan(func(payload string, cancelled bool, err error) {
				state.postUI(func() {
					switch {
					case err != nil:
						state.statusMsgSig.Set("Scan error: " + err.Error())
					case cancelled:
						state.statusMsgSig.Set("Scan cancelled")
					case strings.TrimSpace(payload) == "":
						state.statusMsgSig.Set("No QR code found")
					default:
						state.pairAndSave(payload, "")
					}
				})
			})
		}

		startDiscover := func() {
			var discovery connect.Discovery
			if host != nil {
				discovery = host.PeerEnv().Discovery
			}
			if discovery == nil {
				state.statusMsgSig.Set("LAN discovery unavailable on this device")
				return
			}
			browsing = true
			discoveringSig.Set(true)
			state.discoveredSig.Set(nil)
			state.statusMsgSig.Set("Searching for computers on this network...")
			discovery.Browse(context.Background(), func(svcs []connect.Service, err error) {
				state.postUI(func() {
					discoveringSig.Set(false)
					if err != nil {
						state.statusMsgSig.Set("Discovery error: " + err.Error())
						return
					}
					state.discoveredSig.Set(svcs)
					state.statusMsgSig.Set(fmt.Sprintf("Found %d computer(s)", len(svcs)))
				})
			})
		}

		submitManual := func() {
			addr := buildAddressFromIPPort(ipSig.Get(), portSig.Get())
			if addr == "" {
				state.statusMsgSig.Set("Enter your computer's IP address")
				return
			}
			state.addressSig.Set(addr)
			state.pairAndSave(addr, state.codeSig.Get())
		}

		openDiscover := func() {
			modeSig.Set(welcomeModeDiscover)
			startDiscover()
		}

		return langDynamic(host, func(cx *nsgocore.Scope, _ *i18n.Bundle) nsgocore.Node {
			colors := ui.ColorsOf(cx)
			busy := func() bool { return state.busySig.Get() }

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
										When: func() bool { return modeSig.Get() == welcomeModeHome },
										Then: func(*nsgocore.Scope) nsgocore.Node {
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
														Disabled:  busy,
														OnPress:   startScan,
													}),
													appui.Button(appui.ButtonSpec{
														TestID:    "welcome-discover-btn",
														Text:      "Discover",
														Icon:      icons.Search,
														Variant:   ui.ButtonSecondary,
														FullWidth: true,
														Disabled:  busy,
														OnPress:   openDiscover,
													}),
													appui.Button(appui.ButtonSpec{
														TestID:    "welcome-manual-btn",
														Text:      "Enter Address",
														Icon:      icons.Keyboard,
														Variant:   ui.ButtonSecondary,
														FullWidth: true,
														Disabled:  busy,
														OnPress:   func() { modeSig.Set(welcomeModeManual) },
													}),
												},
											}
										},
									},

									nsgocore.Show{
										When: func() bool { return modeSig.Get() == welcomeModeManual },
										Then: func(*nsgocore.Scope) nsgocore.Node {
											return renderWelcomeManual(cx, colors, state, modeSig, ipSig, portSig, submitManual)
										},
									},

									nsgocore.Show{
										When: func() bool { return modeSig.Get() == welcomeModeDiscover },
										Then: func(*nsgocore.Scope) nsgocore.Node {
											return renderWelcomeDiscover(cx, colors, state, modeSig, ipSig, portSig, discoveringSig, startDiscover)
										},
									},

									nsgocore.Show{
										When: func() bool { return state.statusMsgSig.Get() != "" },
										Then: func(*nsgocore.Scope) nsgocore.Node {
											return ui.Textf(state.statusMsgSig.Get, 12, ui.Regular, colors.Muted)
										},
									},

									appui.Button(appui.ButtonSpec{
										TestID:    "welcome-skip-btn",
										Text:      "Use local library",
										Variant:   ui.ButtonGhost,
										FullWidth: true,
										Disabled:  busy,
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

// renderWelcomeManual renders the typed-address panel: IP with automatic dots,
// an optional port that defaults to 17878, and the pairing code.
func renderWelcomeManual(
	cx *nsgocore.Scope,
	colors ui.Colors,
	state *peerViewState,
	modeSig *nsgocore.Signal[string],
	ipSig *nsgocore.Signal[string],
	portSig *nsgocore.Signal[string],
	onSubmit func(),
) nsgocore.Node {
	busy := func() bool { return state.busySig.Get() }
	return nsgocore.View{
		TestID: "welcome-manual-panel",
		Style:  nsgocore.Style{Gap: 10, Margin: nsgocore.Edges{Top: 6}},
		Children: []nsgocore.Node{
			appui.OutlineButton("welcome-back-btn", "Back", icons.ChevronLeft, func() {
				modeSig.Set(welcomeModeHome)
			}),
			ui.Text("IP address", 12, ui.Medium, colors.Muted),
			ui.Input{
				TestID:      "welcome-ip-input",
				Placeholder: "192.168.1.8",
				Value:       ipSig.Get,
				OnChange: func(next string) {
					ipSig.Set(formatAutoIP(ipSig.Get(), next))
				},
				OnSubmit: func(string) { onSubmit() },
				Style:    nsgocore.Style{Width: nsgocore.Pct(100)},
			},
			ui.Text("Port", 12, ui.Medium, colors.Muted),
			ui.Input{
				TestID:      "welcome-port-input",
				Placeholder: defaultPeerPort,
				Value:       portSig.Get,
				OnChange:    portSig.Set,
				OnSubmit:    func(string) { onSubmit() },
				Style:       nsgocore.Style{Width: nsgocore.Pct(100)},
			},
			ui.Text("Pairing code", 12, ui.Medium, colors.Muted),
			ui.Input{
				TestID:      "welcome-code-input",
				Placeholder: "6-digit code shown on your computer",
				Value:       state.codeSig.Get,
				OnChange:    state.codeSig.Set,
				OnSubmit:    func(string) { onSubmit() },
				Style:       nsgocore.Style{Width: nsgocore.Pct(100)},
			},
			appui.Button(appui.ButtonSpec{
				TestID:    "welcome-connect-btn",
				Text:      "Pair & Connect",
				Icon:      icons.ArrowRight,
				Variant:   ui.ButtonPrimary,
				FullWidth: true,
				Disabled:  busy,
				OnPress:   onSubmit,
			}),
		},
	}
}

// renderWelcomeDiscover renders the LAN panel: the computers found on the
// network, each of which fills the address form for pairing.
func renderWelcomeDiscover(
	cx *nsgocore.Scope,
	colors ui.Colors,
	state *peerViewState,
	modeSig *nsgocore.Signal[string],
	ipSig *nsgocore.Signal[string],
	portSig *nsgocore.Signal[string],
	discoveringSig *nsgocore.Signal[bool],
	onRefresh func(),
) nsgocore.Node {
	rows := make([]nsgocore.Node, 0, len(state.discoveredSig.Get()))
	for i, item := range state.discoveredSig.Get() {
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
					ipSig.Set(svc.Hosts[0])
					portSig.Set(strconv.Itoa(svc.Port))
					state.statusMsgSig.Set("Enter the pairing code shown on " + svc.Name)
					modeSig.Set(welcomeModeManual)
				}),
			},
		})
	}

	children := []nsgocore.Node{
		nsgocore.View{
			Style: nsgocore.Style{Direction: nsgocore.Row, AlignItems: nsgocore.AlignCenter, Gap: 8},
			Children: []nsgocore.Node{
				appui.OutlineButton("welcome-back-btn", "Back", icons.ChevronLeft, func() {
					modeSig.Set(welcomeModeHome)
				}),
				appui.OutlineButton("welcome-refresh-btn", "Refresh", icons.RefreshCw, func() {
					onRefresh()
				}),
			},
		},
		nsgocore.Show{
			When: func() bool { return discoveringSig.Get() },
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
