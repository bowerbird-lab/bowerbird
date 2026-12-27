package nsapp

import (
	"context"
	"fmt"
	"strconv"
	"strings"
	"time"

	"bowerbird/internal/i18n"
	"bowerbird/pkg/connect"

	nsgocore "github.com/nsgo-dev/nsgo/core"
)

const (
	welcomeModeLaunch  = "launch"
	welcomeModeConnect = ""
	welcomeModeSource  = "source"
	welcomeModeDetail  = "detail"
	welcomeModeManual  = "manual"
)

const defaultPeerPort = "17878"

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

func isValidIPv4(raw string) bool {
	parts := strings.Split(strings.TrimSpace(raw), ".")
	if len(parts) != 4 {
		return false
	}
	for _, p := range parts {
		if p == "" || len(p) > 3 {
			return false
		}
		n, err := strconv.Atoi(p)
		if err != nil || n < 0 || n > 255 {
			return false
		}
	}
	return true
}

func isValidPeerInput(raw string) bool {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return false
	}
	if strings.HasPrefix(trimmed, "http://") || strings.HasPrefix(trimmed, "https://") {
		return true
	}
	return isValidIPv4(trimmed)
}

func digitsOnly(s string, maxLen int) string {
	var b strings.Builder
	for i := 0; i < len(s); i++ {
		if s[i] >= '0' && s[i] <= '9' {
			b.WriteByte(s[i])
			if maxLen > 0 && b.Len() >= maxLen {
				break
			}
		}
	}
	return b.String()
}

func splitIPv4Octets(raw string) ([4]string, string, bool) {
	var out [4]string
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return out, "", false
	}
	if strings.HasPrefix(trimmed, "http://") || strings.HasPrefix(trimmed, "https://") {
		return out, "", false
	}
	host := trimmed
	port := ""
	if idx := strings.LastIndexByte(host, ':'); idx > 0 {
		port = digitsOnly(host[idx+1:], 5)
		host = host[:idx]
	}
	parts := strings.Split(host, ".")
	if len(parts) < 2 || len(parts) > 4 {
		return out, port, false
	}
	for i, p := range parts {
		out[i] = digitsOnly(p, 3)
	}
	return out, port, true
}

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

type welcomeSourceItem struct {
	isLocal bool
	service connect.Service
}

type welcomeController struct {
	host               *Host
	ws                 *Workspace
	state              *peerViewState
	modeSig            *nsgocore.Signal[string]
	modeStackSig       *nsgocore.Signal[[]string]
	ipSig              *nsgocore.Signal[string]
	portSig            *nsgocore.Signal[string]
	octetSigs          [4]*nsgocore.Signal[string]
	octetRefs          [4]*nsgocore.Ref
	activeOctetSig     *nsgocore.Signal[int]
	codeFocusedSig     *nsgocore.Signal[bool]
	portRef            *nsgocore.Ref
	codeRef            *nsgocore.Ref
	discoveringSig     *nsgocore.Signal[bool]
	sourceIdxSig       *nsgocore.Signal[int]
	selectedServiceSig *nsgocore.Signal[*connect.Service]
	autoScanned        bool
	browsing           bool
}

func newWelcomeController(cx *nsgocore.Scope, host *Host, ws *Workspace) *welcomeController {
	ctrl := &welcomeController{
		host:               host,
		ws:                 ws,
		state:              newPeerViewState(cx, host, ws),
		modeSig:            nsgocore.NewSignal(cx, welcomeModeLaunch),
		modeStackSig:       nsgocore.NewSignalFunc(cx, []string{welcomeModeLaunch}, nil),
		ipSig:              nsgocore.NewSignal(cx, ""),
		portSig:            nsgocore.NewSignal(cx, defaultPeerPort),
		activeOctetSig:     nsgocore.NewSignal(cx, -1),
		codeFocusedSig:     nsgocore.NewSignal(cx, false),
		portRef:            &nsgocore.Ref{},
		codeRef:            &nsgocore.Ref{},
		discoveringSig:     nsgocore.NewSignal(cx, false),
		sourceIdxSig:       nsgocore.NewSignal(cx, 0),
		selectedServiceSig: nsgocore.NewSignal[*connect.Service](cx, nil),
	}
	for i := range ctrl.octetSigs {
		ctrl.octetSigs[i] = nsgocore.NewSignal(cx, "")
		ctrl.octetRefs[i] = &nsgocore.Ref{}
	}
	cx.Cleanup(ctrl.cleanup)
	return ctrl
}

func (c *welcomeController) tr() *i18n.Bundle {
	if c.host == nil {
		return nil
	}
	return c.host.Translator()
}

func (c *welcomeController) t(key, fallback string) string {
	if tr := c.tr(); tr != nil {
		if v := tr.T(key); v != "" && v != key {
			return v
		}
	}
	return fallback
}

func (c *welcomeController) tf(key, fallback string, args map[string]any) string {
	if tr := c.tr(); tr != nil {
		if v := tr.Tf(key, args); v != "" && v != key {
			return v
		}
	}
	return fallback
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

func (c *welcomeController) validServices() []connect.Service {
	all := c.state.discoveredSig.Get()
	out := make([]connect.Service, 0, len(all))
	for _, svc := range all {
		if len(svc.Hosts) > 0 {
			out = append(out, svc)
		}
	}
	return out
}

func (c *welcomeController) sourceItems() []welcomeSourceItem {
	svcs := c.validServices()
	items := make([]welcomeSourceItem, 0, len(svcs)+1)
	for _, svc := range svcs {
		items = append(items, welcomeSourceItem{service: svc})
	}
	items = append(items, welcomeSourceItem{isLocal: true})
	return items
}

func (c *welcomeController) selectSourceAt(idx int) {
	items := c.sourceItems()
	if len(items) == 0 {
		c.sourceIdxSig.Set(0)
		return
	}
	if idx < 0 {
		idx = 0
	}
	if idx >= len(items) {
		idx = len(items) - 1
	}
	c.sourceIdxSig.Set(idx)
}

func (c *welcomeController) stepSource(delta int) {
	c.selectSourceAt(c.sourceIdxSig.Get() + delta)
}

func (c *welcomeController) pushMode(mode string) {
	cur := c.modeStackSig.GetUntracked()
	if len(cur) > 0 && cur[len(cur)-1] == mode {
		c.modeSig.Set(mode)
		return
	}
	next := make([]string, len(cur)+1)
	copy(next, cur)
	next[len(cur)] = mode
	c.modeStackSig.Set(next)
	c.modeSig.Set(mode)
}

func (c *welcomeController) canPopMode() bool {
	return len(c.modeStackSig.Get()) > 1
}

func (c *welcomeController) popMode() bool {
	cur := c.modeStackSig.GetUntracked()
	if len(cur) <= 1 {
		return false
	}
	next := append([]string(nil), cur[:len(cur)-1]...)
	c.modeStackSig.Set(next)
	c.state.statusMsgSig.Set("")
	c.modeSig.Set(next[len(next)-1])
	return true
}

func (c *welcomeController) enterConnect() {
	c.pushMode(welcomeModeConnect)
	if !c.autoScanned {
		c.autoScanned = true
		if c.host != nil && c.host.PeerEnv().Discovery != nil {
			c.startDiscover()
		}
	}
}

func (c *welcomeController) openSourceChooser() {
	c.state.statusMsgSig.Set("")
	c.selectSourceAt(c.sourceIdxSig.Get())
	c.pushMode(welcomeModeSource)
}

func (c *welcomeController) openDetail(svc connect.Service) {
	cp := svc
	c.selectedServiceSig.Set(&cp)
	c.state.statusMsgSig.Set("")
	c.pushMode(welcomeModeDetail)
}

func (c *welcomeController) goBackFromDetail() {
	if !c.popMode() {
		c.state.statusMsgSig.Set("")
		c.modeSig.Set(welcomeModeConnect)
	}
}

func (c *welcomeController) openManualForService(svc *connect.Service) {
	if svc != nil && len(svc.Hosts) > 0 {
		c.setIPAndSyncOctets(svc.Hosts[0])
		if svc.Port > 0 {
			c.portSig.Set(strconv.Itoa(svc.Port))
		} else {
			c.portSig.Set(defaultPeerPort)
		}
		c.state.codeSig.Set("")
		c.state.statusMsgSig.Set(c.tf("welcome.statusEnterCode", "Enter the pairing code shown on "+svc.Name, map[string]any{"name": svc.Name}))
	} else {
		c.state.statusMsgSig.Set("")
	}
	c.pushMode(welcomeModeManual)
}

func (c *welcomeController) openManualEmpty() {
	c.openManualForService(nil)
}

func (c *welcomeController) goBackFromManual() {
	if !c.popMode() {
		c.state.statusMsgSig.Set("")
		c.modeSig.Set(welcomeModeConnect)
	}
}

func (c *welcomeController) setIPAndSyncOctets(raw string) {
	trimmed := strings.TrimSpace(raw)
	c.ipSig.Set(trimmed)
	if octets, port, ok := splitIPv4Octets(trimmed); ok {
		for i := range octets {
			c.octetSigs[i].Set(octets[i])
		}
		if port != "" {
			c.portSig.Set(port)
		}
		return
	}
	if trimmed == "" {
		for i := range c.octetSigs {
			c.octetSigs[i].Set("")
		}
	}
}

func (c *welcomeController) syncIPFromOctets() {
	var parts [4]string
	anySet := false
	for i := range c.octetSigs {
		v := strings.TrimSpace(c.octetSigs[i].Get())
		parts[i] = v
		if v != "" {
			anySet = true
		}
	}
	if !anySet {
		c.ipSig.Set("")
		return
	}
	lastNonEmpty := 0
	for i := 3; i >= 0; i-- {
		if parts[i] != "" {
			lastNonEmpty = i
			break
		}
	}
	c.ipSig.Set(strings.Join(parts[:lastNonEmpty+1], "."))
}

func (c *welcomeController) onOctetChange(idx int, next string) {
	trimmed := strings.TrimSpace(next)
	if strings.HasPrefix(trimmed, "http://") || strings.HasPrefix(trimmed, "https://") {
		c.setIPAndSyncOctets(trimmed)
		return
	}
	if strings.ContainsAny(trimmed, ".:") {
		if octets, port, ok := splitIPv4Octets(trimmed); ok && strings.Contains(trimmed, ".") && idx == 0 && len(trimmed) > 4 {
			for i := range octets {
				c.octetSigs[i].Set(octets[i])
			}
			if port != "" {
				c.portSig.Set(port)
			}
			c.syncIPFromOctets()
			return
		}
		before := digitsOnly(trimmed, 3)
		if idx < 3 {
			c.octetSigs[idx].Set(before)
			c.syncIPFromOctets()
			if c.octetRefs[idx+1] != nil {
				c.octetRefs[idx+1].Focus()
			}
			return
		}
		c.octetSigs[idx].Set(before)
		c.syncIPFromOctets()
		if c.portRef != nil {
			c.portRef.Focus()
		}
		return
	}
	prev := c.octetSigs[idx].Get()
	clean := digitsOnly(next, 3)
	if n, err := strconv.Atoi(clean); err == nil && n > 255 {
		clean = clean[:len(clean)-1]
	}
	c.octetSigs[idx].Set(clean)
	c.syncIPFromOctets()
	if len(clean) == 3 && len(clean) > len(prev) {
		if idx < 3 && c.octetRefs[idx+1] != nil {
			c.octetRefs[idx+1].Focus()
		} else if idx == 3 && c.portRef != nil {
			c.portRef.Focus()
		}
	}
}

func (c *welcomeController) dismissToLocal() {
	if c.ws != nil {
		c.ws.DismissWelcome()
	}
}

func (c *welcomeController) startScan() {
	var scanner connect.Scanner
	if c.host != nil {
		scanner = c.host.PeerEnv().Scanner
	}
	if scanner == nil {
		c.state.statusMsgSig.Set(c.t("welcome.statusQrUnavailable", "QR scanning is unavailable on this device"))
		return
	}
	c.state.statusMsgSig.Set(c.t("welcome.statusOpeningCamera", "Opening camera..."))
	scanner.Scan(func(payload string, cancelled bool, err error) {
		c.state.postUI(func() {
			switch {
			case err != nil:
				c.state.statusMsgSig.Set(c.tf("welcome.statusScanError", "Scan error: "+err.Error(), map[string]any{"err": err.Error()}))
			case cancelled:
				c.state.statusMsgSig.Set(c.t("welcome.statusScanCancelled", "Scan cancelled"))
			case strings.TrimSpace(payload) == "":
				c.state.statusMsgSig.Set(c.t("welcome.statusScanEmpty", "No QR code found"))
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
		c.state.statusMsgSig.Set(c.t("welcome.statusDiscoveryUnavailable", "LAN discovery unavailable on this device"))
		return
	}
	c.browsing = true
	c.discoveringSig.Set(true)
	c.state.statusMsgSig.Set(c.t("welcome.statusDiscoverySearching", "Searching for computers on this network..."))
	discovery.Browse(context.Background(), func(svcs []connect.Service, err error) {
		c.state.postUI(func() {
			c.discoveringSig.Set(false)
			if err != nil {
				c.state.statusMsgSig.Set(c.tf("welcome.statusDiscoveryError", "Discovery error: "+err.Error(), map[string]any{"err": err.Error()}))
				return
			}
			c.state.discoveredSig.Set(svcs)
			c.selectSourceAt(c.sourceIdxSig.Get())
			c.state.statusMsgSig.Set(c.tf("welcome.statusDiscoveryFound", fmt.Sprintf("Found %d computer(s)", len(svcs)), map[string]any{"count": len(svcs)}))
		})
	})
}

func (c *welcomeController) probeAndConnect(svc connect.Service) {
	if c.busy() || len(svc.Hosts) == 0 {
		return
	}
	if svc.PairingRequired {
		c.openManualForService(&svc)
		return
	}
	c.state.busySig.Set(true)
	c.state.statusMsgSig.Set(c.t("welcome.statusConnecting", "Connecting..."))
	target := buildAddressFromIPPort(svc.Hosts[0], strconv.Itoa(svc.Port))
	go func() {
		defer c.state.postUI(func() { c.state.busySig.Set(false) })
		ctx, cancel := context.WithTimeout(context.Background(), 8*time.Second)
		defer cancel()

		payload, err := connect.ParsePairingPayload(target)
		if err != nil {
			c.state.postUI(func() { c.state.statusMsgSig.Set(err.Error()) })
			return
		}
		devName := ""
		if c.host != nil {
			devName = c.host.PeerEnv().Device.Name
		}
		client := connect.New(connect.Config{DeviceName: devName})
		probe, err := connect.ProbePairingCandidates(ctx, client, payload.CandidateURLs())
		if err != nil {
			c.state.postUI(func() {
				c.state.statusMsgSig.Set(c.tf("welcome.statusUnreachable", "Computer unreachable: "+err.Error(), map[string]any{"err": err.Error()}))
			})
			return
		}
		if probe.Status.PairingRequired {
			c.state.postUI(func() {
				c.openManualForService(&svc)
			})
			return
		}
		name := strings.TrimSpace(probe.Status.HostName)
		if name == "" {
			name = strings.TrimSpace(probe.Status.Name)
		}
		if name == "" {
			name = strings.TrimSpace(svc.Name)
		}
		rec := connect.PeerRecord{
			ID:          probe.Status.DeviceID,
			BaseURL:     probe.BaseURL,
			Name:        name,
			Platform:    probe.Status.Platform,
			LibraryName: probe.Status.Name,
		}
		if rec.ID == "" {
			rec.ID = rec.BaseURL
		}
		rec.LastUsedAt = time.Now().UnixMilli()
		if c.host != nil && c.host.PeerStore() != nil {
			_ = c.host.PeerStore().Upsert(rec)
			_ = c.host.PeerStore().SetActive(rec.ID)
		}
		if c.ws != nil {
			postApp := c.state.postApp
			if postApp == nil {
				postApp = c.ws.postMain
			}
			postApp(func() {
				c.ws.ConnectRemotePeer(rec)
			})
		}
	}()
}

func (c *welcomeController) submitManual() {
	c.syncIPFromOctetsIfEmpty()
	addr := buildAddressFromIPPort(c.ipSig.Get(), c.portSig.Get())
	if addr == "" {
		c.state.statusMsgSig.Set(c.t("welcome.statusEnterIP", "Enter your computer's IP address"))
		return
	}
	c.state.addressSig.Set(addr)
	c.state.pairAndSave(addr, c.state.codeSig.Get())
}

func (c *welcomeController) syncIPFromOctetsIfEmpty() {
	if strings.TrimSpace(c.ipSig.Get()) == "" {
		c.syncIPFromOctets()
	}
}
