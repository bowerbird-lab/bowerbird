package core

import "bowerbird/pkg/peerserver"

const MobileServerVersion = peerserver.Version

const MobileShareSavedEvent = peerserver.ShareSavedEvent

type (
	MobileShareSavedPayload = peerserver.ShareSavedPayload
	MobileItemSummary       = peerserver.ItemSummary
	MobileItemsResponse     = peerserver.ItemsResponse
	MobileStatsResponse     = peerserver.StatsResponse
	MobileStatusResponse    = peerserver.StatusResponse
	MobileDeviceInfo        = peerserver.DeviceInfo
	CreatedMobileToken      = peerserver.CreatedToken
	MobileServerStatus      = peerserver.ServerStatus
)

type MobileServer struct {
	*peerserver.Server
	backend *peerBackend
}

func newMobileServer(manager *LibraryManager) *MobileServer {
	backend := newPeerBackend(manager)
	srv := peerserver.New(backend)
	srv.SetURLImporter(backend.defaultURLImporter)
	return &MobileServer{
		Server:  srv,
		backend: backend,
	}
}

func (s *MobileServer) SetURLImporter(fn func(rawURL, folderID string) ([]Item, error)) {
	if s == nil || s.Server == nil {
		return
	}
	if fn == nil {
		s.Server.SetURLImporter(s.backend.defaultURLImporter)
		return
	}
	s.Server.SetURLImporter(func(rawURL, folderID string) ([]peerserver.ItemDetail, error) {
		items, err := fn(rawURL, folderID)
		if err != nil {
			return nil, err
		}
		out := make([]peerserver.ItemDetail, 0, len(items))
		for _, it := range items {
			out = append(out, itemToPeerDetail(it))
		}
		return out, nil
	})
}

func (s *MobileServer) listDevices() []MobileDeviceInfo {
	if s == nil || s.Server == nil {
		return []MobileDeviceInfo{}
	}
	return s.Server.ListDevices()
}

func (s *MobileServer) closeClientsWithToken(token string) {
	if s != nil && s.Server != nil {
		s.Server.CloseClientsWithToken(token)
	}
}

func GetAvailableNetworkInterfaces(allowedNetworks []string) []NetworkInterfaceInfo {
	return peerserver.GetAvailableNetworkInterfaces(allowedNetworks)
}

func GetFilteredLocalIPs(allowedNetworks []string) []string {
	return peerserver.GetFilteredLocalIPs(allowedNetworks)
}

func GetLocalIPs() []string {
	return peerserver.GetLocalIPs()
}

func normalizeAllowedNetworks(networks []string) []string {
	return peerserver.NormalizeAllowedNetworks(networks)
}

func networkInterfaceSelected(allowedNetworks []string, ifaceName, netType string, ips []string) bool {
	return peerserver.NetworkInterfaceSelected(allowedNetworks, ifaceName, netType, ips)
}
