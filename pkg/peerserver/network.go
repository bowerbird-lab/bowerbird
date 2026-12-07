package peerserver

import (
	"net"
	"sort"
	"strings"
)

// GetAvailableNetworkInterfaces lists active IPv4 network interfaces with their
// addresses and classification ("lan", "tailscale", "vpn", "other").
func GetAvailableNetworkInterfaces(allowedNetworks []string) []NetworkInterfaceInfo {
	ifaces, err := net.Interfaces()
	if err != nil {
		return nil
	}

	var result []NetworkInterfaceInfo
	for _, iface := range ifaces {
		if iface.Flags&net.FlagUp == 0 || iface.Flags&net.FlagLoopback != 0 {
			continue
		}
		addrs, err := iface.Addrs()
		if err != nil {
			continue
		}

		var ips []string
		hasTailscale := false
		hasLAN := false
		for _, addr := range addrs {
			ipNet, ok := addr.(*net.IPNet)
			if !ok {
				continue
			}
			ip := ipNet.IP.To4()
			if ip == nil {
				continue
			}
			ips = append(ips, ip.String())
			if isTailscaleIP(ip) {
				hasTailscale = true
			} else if isLANIP(ip) {
				hasLAN = true
			}
		}

		if len(ips) == 0 {
			continue
		}

		netType := "other"
		lowerName := strings.ToLower(iface.Name)
		switch {
		case hasTailscale || strings.Contains(lowerName, "tailscale"):
			netType = "tailscale"
		case strings.HasPrefix(lowerName, "utun") || strings.HasPrefix(lowerName, "tun") || strings.HasPrefix(lowerName, "tap") || strings.HasPrefix(lowerName, "wg"):
			netType = "vpn"
		case hasLAN:
			netType = "lan"
		}

		result = append(result, NetworkInterfaceInfo{
			ID:       iface.Name,
			Name:     iface.Name,
			Type:     netType,
			IPs:      ips,
			Selected: NetworkInterfaceSelected(allowedNetworks, iface.Name, netType, ips),
		})
	}

	sort.Slice(result, func(i, j int) bool {
		order := func(t string) int {
			switch t {
			case "lan":
				return 0
			case "tailscale":
				return 1
			case "vpn":
				return 2
			default:
				return 3
			}
		}
		oi, oj := order(result[i].Type), order(result[j].Type)
		if oi != oj {
			return oi < oj
		}
		return result[i].Name < result[j].Name
	})

	return result
}

// NetworkInterfaceSelected reports whether an interface matches allowedNetworks.
// A nil slice defaults to LAN-only; a non-nil empty slice disables all interfaces.
func NetworkInterfaceSelected(allowedNetworks []string, ifaceName, netType string, ips []string) bool {
	if allowedNetworks == nil {
		return netType == "lan"
	}
	for _, allowed := range allowedNetworks {
		allowed = strings.TrimSpace(allowed)
		if allowed == "" {
			continue
		}
		switch allowed {
		case "all":
			return true
		case netType, ifaceName:
			return true
		default:
			for _, ip := range ips {
				if ip == allowed {
					return true
				}
			}
		}
	}
	return false
}

// NormalizeAllowedNetworks cleans and deduplicates allowed network selectors,
// preserving nil vs non-nil empty slices.
func NormalizeAllowedNetworks(networks []string) []string {
	if networks == nil {
		return nil
	}
	clean := make([]string, 0, len(networks))
	seen := make(map[string]bool)
	for _, n := range networks {
		trimmed := strings.TrimSpace(n)
		if trimmed == "" || seen[trimmed] {
			continue
		}
		seen[trimmed] = true
		clean = append(clean, trimmed)
	}
	return clean
}

// GetFilteredLocalIPs returns local IPv4 addresses matching allowedNetworks.
func GetFilteredLocalIPs(allowedNetworks []string) []string {
	ifaces := GetAvailableNetworkInterfaces(allowedNetworks)
	var result []string
	seen := make(map[string]bool)
	for _, iface := range ifaces {
		if !NetworkInterfaceSelected(allowedNetworks, iface.Name, iface.Type, iface.IPs) {
			continue
		}
		for _, ip := range iface.IPs {
			if !seen[ip] {
				seen[ip] = true
				result = append(result, ip)
			}
		}
	}
	return result
}

// GetLocalIPs returns LAN/private IPv4 addresses.
func GetLocalIPs() []string {
	return GetFilteredLocalIPs([]string{"lan"})
}

func isLANIP(ip net.IP) bool {
	if ip4 := ip.To4(); ip4 != nil {
		if ip4[0] == 10 {
			return true
		}
		if ip4[0] == 172 && ip4[1] >= 16 && ip4[1] <= 31 {
			return true
		}
		if ip4[0] == 192 && ip4[1] == 168 {
			return true
		}
	}
	return false
}

func isTailscaleIP(ip net.IP) bool {
	if ip4 := ip.To4(); ip4 != nil {
		return ip4[0] == 100 && ip4[1] >= 64 && ip4[1] <= 127
	}
	return false
}
