package connect

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"net/url"
	"strings"
	"sync"
)

// PairingPayload is the decoded contents of a bowerbird://pair?data=... QR code
// or a direct peer URL. Supports both desktop ("v","ips","port","code","name")
// and extended ("hosts","deviceId") field names.
type PairingPayload struct {
	V        int      `json:"v,omitempty"`
	Type     string   `json:"type,omitempty"`
	IPs      []string `json:"ips,omitempty"`
	Hosts    []string `json:"hosts,omitempty"`
	Port     int      `json:"port,omitempty"`
	Code     string   `json:"code,omitempty"`
	Name     string   `json:"name,omitempty"`
	DeviceID string   `json:"deviceId,omitempty"`
	Token    string   `json:"token,omitempty"`
}

// ParsePairingPayload parses a scanned QR string or pasted pairing URL.
// Supported formats:
//   - bowerbird://pair?data=<url-escaped-json or base64-json>
//   - raw JSON matching PairingPayload
//   - http(s)://host:port or host:port
func ParsePairingPayload(raw string) (PairingPayload, error) {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return PairingPayload{}, fmt.Errorf("pairing payload is empty")
	}
	if strings.HasPrefix(raw, "bowerbird://") {
		u, err := url.Parse(raw)
		if err != nil {
			return PairingPayload{}, fmt.Errorf("invalid pairing URL: %w", err)
		}
		if u.Host != "pair" && strings.TrimPrefix(u.Path, "/") != "pair" {
			return PairingPayload{}, fmt.Errorf("unsupported pairing link %q", u.Host)
		}
		dataParam := strings.TrimSpace(u.Query().Get("data"))
		if dataParam == "" {
			return PairingPayload{}, fmt.Errorf("pairing URL missing data parameter")
		}
		var jsonBytes []byte
		if strings.HasPrefix(dataParam, "{") {
			jsonBytes = []byte(dataParam)
		} else {
			decoded, err := decodeBase64Flexible(dataParam)
			if err != nil {
				return PairingPayload{}, fmt.Errorf("decode pairing data: %w", err)
			}
			jsonBytes = decoded
		}
		var payload PairingPayload
		if err := json.Unmarshal(jsonBytes, &payload); err != nil {
			return PairingPayload{}, fmt.Errorf("parse pairing JSON: %w", err)
		}
		if len(payload.Hosts) == 0 && len(payload.IPs) == 0 {
			return PairingPayload{}, fmt.Errorf("pairing payload contains no hosts")
		}
		return payload, nil
	}
	if strings.HasPrefix(raw, "{") {
		var payload PairingPayload
		if err := json.Unmarshal([]byte(raw), &payload); err != nil {
			return PairingPayload{}, fmt.Errorf("parse pairing JSON: %w", err)
		}
		if len(payload.Hosts) == 0 && len(payload.IPs) == 0 {
			return PairingPayload{}, fmt.Errorf("pairing payload contains no hosts")
		}
		return payload, nil
	}
	normalized, err := NormalizeBaseURL(raw)
	if err != nil {
		return PairingPayload{}, err
	}
	return PairingPayload{Hosts: []string{normalized}}, nil
}

// CandidateURLs builds ordered HTTP base URLs from a PairingPayload.
func (p PairingPayload) CandidateURLs() []string {
	allHosts := make([]string, 0, len(p.Hosts)+len(p.IPs))
	allHosts = append(allHosts, p.Hosts...)
	allHosts = append(allHosts, p.IPs...)
	seen := make(map[string]struct{}, len(allHosts))
	out := make([]string, 0, len(allHosts))
	for _, host := range allHosts {
		h := strings.TrimSpace(host)
		if h == "" {
			continue
		}
		candidate := h
		if !strings.Contains(h, "://") && p.Port > 0 && !strings.Contains(h, ":") {
			candidate = fmt.Sprintf("http://%s:%d", h, p.Port)
		}
		norm, err := NormalizeBaseURL(candidate)
		if err != nil {
			continue
		}
		if _, exists := seen[norm]; exists {
			continue
		}
		seen[norm] = struct{}{}
		out = append(out, norm)
	}
	return out
}

// ProbeResult is the first reachable peer URL and its Status reply.
type ProbeResult struct {
	BaseURL string
	Status  Status
}

// ProbePairingCandidates probes all candidate URLs in parallel and returns the
// first reachable peer.
func ProbePairingCandidates(ctx context.Context, client *Client, candidates []string) (ProbeResult, error) {
	if len(candidates) == 0 {
		return ProbeResult{}, &APIError{Kind: KindInvalid, Message: "no candidate addresses to probe"}
	}
	probeCtx, cancel := context.WithCancel(ctx)
	defer cancel()

	type res struct {
		url    string
		status Status
		err    error
	}
	ch := make(chan res, len(candidates))
	var wg sync.WaitGroup
	for _, u := range candidates {
		wg.Add(1)
		go func(target string) {
			defer wg.Done()
			st, err := client.StatusAt(probeCtx, target)
			ch <- res{url: target, status: st, err: err}
		}(u)
	}
	go func() {
		wg.Wait()
		close(ch)
	}()

	var lastErr error
	for r := range ch {
		if r.err == nil {
			cancel()
			return ProbeResult{BaseURL: r.url, Status: r.status}, nil
		}
		lastErr = r.err
	}
	if lastErr == nil {
		lastErr = &APIError{Kind: KindNetwork, Message: "no reachable peer found"}
	}
	return ProbeResult{}, lastErr
}

func decodeBase64Flexible(s string) ([]byte, error) {
	for _, enc := range []*base64.Encoding{
		base64.StdEncoding,
		base64.RawStdEncoding,
		base64.URLEncoding,
		base64.RawURLEncoding,
	} {
		if b, err := enc.DecodeString(s); err == nil {
			return b, nil
		}
	}
	return nil, fmt.Errorf("invalid base64")
}
