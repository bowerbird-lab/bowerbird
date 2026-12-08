package nsapp

import (
	"context"
	"fmt"
	"strconv"
	"strings"

	"bowerbird/pkg/connect"

	nsgocore "github.com/nsgo-dev/nsgo/core"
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

// welcomeController holds reactive signals and pairing/discovery actions for the
// mobile onboarding screen, decoupled from its view tree.
type welcomeController struct {
	host           *Host
	ws             *Workspace
	state          *peerViewState
	modeSig        *nsgocore.Signal[string]
	ipSig          *nsgocore.Signal[string]
	portSig        *nsgocore.Signal[string]
	discoveringSig *nsgocore.Signal[bool]
	browsing       bool
}

func newWelcomeController(cx *nsgocore.Scope, host *Host, ws *Workspace) *welcomeController {
	ctrl := &welcomeController{
		host:           host,
		ws:             ws,
		state:          newPeerViewState(cx, host, ws),
		modeSig:        nsgocore.NewSignal(cx, welcomeModeHome),
		ipSig:          nsgocore.NewSignal(cx, ""),
		portSig:        nsgocore.NewSignal(cx, ""),
		discoveringSig: nsgocore.NewSignal(cx, false),
	}
	cx.Cleanup(ctrl.cleanup)
	return ctrl
}

func (c *welcomeController) cleanup() {
	if !c.browsing || c.host == nil {
		return
	}
	if d := c.host.PeerEnv().Discovery; d != nil {
		d.Stop()
	}
}

func (c *welcomeController) busy() bool {
	return c.state.busySig.Get()
}

func (c *welcomeController) startScan() {
	var scanner connect.Scanner
	if c.host != nil {
		scanner = c.host.PeerEnv().Scanner
	}
	if scanner == nil {
		c.state.statusMsgSig.Set("QR scanning is unavailable on this device")
		return
	}
	c.state.statusMsgSig.Set("Opening camera...")
	scanner.Scan(func(payload string, cancelled bool, err error) {
		c.state.postUI(func() {
			switch {
			case err != nil:
				c.state.statusMsgSig.Set("Scan error: " + err.Error())
			case cancelled:
				c.state.statusMsgSig.Set("Scan cancelled")
			case strings.TrimSpace(payload) == "":
				c.state.statusMsgSig.Set("No QR code found")
			default:
				c.state.pairAndSave(payload, "")
			}
		})
	})
}

func (c *welcomeController) startDiscover() {
	var discovery connect.Discovery
	if c.host != nil {
		discovery = c.host.PeerEnv().Discovery
	}
	if discovery == nil {
		c.state.statusMsgSig.Set("LAN discovery unavailable on this device")
		return
	}
	c.browsing = true
	c.discoveringSig.Set(true)
	c.state.discoveredSig.Set(nil)
	c.state.statusMsgSig.Set("Searching for computers on this network...")
	discovery.Browse(context.Background(), func(svcs []connect.Service, err error) {
		c.state.postUI(func() {
			c.discoveringSig.Set(false)
			if err != nil {
				c.state.statusMsgSig.Set("Discovery error: " + err.Error())
				return
			}
			c.state.discoveredSig.Set(svcs)
			c.state.statusMsgSig.Set(fmt.Sprintf("Found %d computer(s)", len(svcs)))
		})
	})
}

func (c *welcomeController) openDiscover() {
	c.modeSig.Set(welcomeModeDiscover)
	c.startDiscover()
}

func (c *welcomeController) submitManual() {
	addr := buildAddressFromIPPort(c.ipSig.Get(), c.portSig.Get())
	if addr == "" {
		c.state.statusMsgSig.Set("Enter your computer's IP address")
		return
	}
	c.state.addressSig.Set(addr)
	c.state.pairAndSave(addr, c.state.codeSig.Get())
}
