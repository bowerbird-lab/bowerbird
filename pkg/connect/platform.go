package connect

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"sort"

	nsgocore "github.com/nsgo-dev/nsgo/core"
)

type Service struct {
	Name            string   `json:"name"`
	Hosts           []string `json:"hosts"`
	Port            int      `json:"port"`
	Version         string   `json:"version,omitempty"`
	DeviceID        string   `json:"deviceId,omitempty"`
	Platform        string   `json:"platform,omitempty"`
	PairingRequired bool     `json:"pairingRequired"`
}

type Discovery interface {
	Browse(ctx context.Context, done func([]Service, error))
	Stop()
}

type SecureStore interface {
	Get(key string, done func(value string, err error))
	Set(key, value string, done func(err error))
	Delete(key string, done func(err error))
}

type SharedItem struct {
	Kind     string `json:"kind"`
	Name     string `json:"name"`
	Text     string `json:"text,omitempty"`
	Path     string `json:"path,omitempty"`
	MimeType string `json:"mimeType,omitempty"`
	Size     int64  `json:"size,omitempty"`
}

type ShareEvent struct {
	ID         string       `json:"id"`
	Items      []SharedItem `json:"items"`
	ReceivedAt int64        `json:"receivedAt"`
}

type ShareIntake interface {
	TakePending(done func([]ShareEvent, error))
	Ack(ids []string, done func(error))
}

type Scanner interface {
	Scan(done func(payload string, cancelled bool, err error))
}

type ClipboardCopier interface {
	CopyFile(path, mimeType, displayName string, done func(error))
}

type MediaSaver interface {
	SaveToGallery(path, name, mimeType string, done func(uri string, err error))
}

type Device struct {
	Name string
}

type Env struct {
	Discovery Discovery
	Secure    SecureStore
	Share     ShareIntake
	Scanner   Scanner
	Clipboard ClipboardCopier
	Media     MediaSaver
	Device    Device
	Accent    string
	HasHost   bool
	DataDir   string
	CacheDir  string
}

var ErrUnavailable = errors.New("platform capability unavailable")

type NoopDiscovery struct{}

func (NoopDiscovery) Browse(context.Context, func([]Service, error)) {}
func (NoopDiscovery) Stop()                                          {}

type MemorySecureStore struct {
	values map[string]string
}

func NewMemorySecureStore() *MemorySecureStore {
	return &MemorySecureStore{values: map[string]string{}}
}

func (m *MemorySecureStore) Get(key string, done func(string, error)) {
	done(m.values[key], nil)
}
func (m *MemorySecureStore) Set(key, value string, done func(error)) {
	m.values[key] = value
	done(nil)
}
func (m *MemorySecureStore) Delete(key string, done func(error)) {
	delete(m.values, key)
	done(nil)
}

func HostEnv(cx *nsgocore.Scope) Env {
	env := Env{DataDir: cx.DataDir(), CacheDir: cx.CacheDir(), HasHost: cx.HasHost()}
	if name := stringParam(cx.HostParams(), "deviceName"); name != "" {
		env.Device.Name = name
	}
	env.Accent = stringParam(cx.HostParams(), "systemAccent")
	if env.HasHost {
		env.Discovery = &hostDiscovery{cx: cx}
		env.Secure = &hostSecure{cx: cx}
		env.Share = &hostShare{cx: cx}
		env.Scanner = &hostScanner{cx: cx}
		env.Clipboard = &hostClipboard{cx: cx}
		env.Media = &hostMedia{cx: cx}
	}
	return env
}

type hostDiscovery struct{ cx *nsgocore.Scope }

func (h *hostDiscovery) Browse(ctx context.Context, done func([]Service, error)) {
	h.cx.CallHost("discovery.browse", nil, func(result any, err error) {
		if err != nil {
			done(nil, err)
			return
		}
		done(DecodeServices(result), nil)
	})
}

func (h *hostDiscovery) Stop() { h.cx.PostHost("discovery.stop", nil) }

func DecodeServices(result any) []Service {
	list, _ := result.([]any)
	out := make([]Service, 0, len(list))
	for _, raw := range list {
		m, ok := raw.(map[string]any)
		if !ok {
			continue
		}
		s := Service{
			Name:            stringParam(m, "name"),
			Port:            intParam(m, "port"),
			Version:         stringParam(m, "version"),
			DeviceID:        stringParam(m, "deviceId"),
			Platform:        stringParam(m, "platform"),
			PairingRequired: boolParam(m, "pairingRequired"),
		}
		if hosts, ok := m["hosts"].([]any); ok {
			for _, host := range hosts {
				if text, ok := host.(string); ok && text != "" {
					s.Hosts = append(s.Hosts, text)
				}
			}
		}
		if s.Name != "" && s.Port > 0 {
			out = append(out, s)
		}
	}
	sort.SliceStable(out, func(i, j int) bool { return out[i].Name < out[j].Name })
	return out
}

type hostSecure struct{ cx *nsgocore.Scope }

func (h *hostSecure) Get(key string, done func(string, error)) {
	h.cx.CallHost("secure.get", map[string]any{"key": key}, func(result any, err error) {
		if err != nil {
			done("", err)
			return
		}
		m, _ := result.(map[string]any)
		done(stringParam(m, "value"), nil)
	})
}

func (h *hostSecure) Set(key, value string, done func(error)) {
	h.cx.CallHost("secure.set", map[string]any{"key": key, "value": value}, func(_ any, err error) { done(err) })
}

func (h *hostSecure) Delete(key string, done func(error)) {
	h.cx.CallHost("secure.delete", map[string]any{"key": key}, func(_ any, err error) { done(err) })
}

type hostShare struct{ cx *nsgocore.Scope }

func (h *hostShare) TakePending(done func([]ShareEvent, error)) {
	h.cx.CallHost("share.takePending", nil, func(result any, err error) {
		if err != nil {
			done(nil, err)
			return
		}
		done(decodeShareEvents(result), nil)
	})
}

func (h *hostShare) Ack(ids []string, done func(error)) {
	h.cx.CallHost("share.ack", map[string]any{"ids": ids}, func(_ any, err error) { done(err) })
}

type hostScanner struct{ cx *nsgocore.Scope }

func (h *hostScanner) Scan(done func(string, bool, error)) {
	h.cx.CallHost("scanner.scan", nil, func(result any, err error) {
		if err != nil {
			done("", false, err)
			return
		}
		m, _ := result.(map[string]any)
		done(stringParam(m, "payload"), boolParam(m, "cancelled"), nil)
	})
}

type hostClipboard struct{ cx *nsgocore.Scope }

func (h *hostClipboard) CopyFile(path, mimeType, displayName string, done func(error)) {
	h.cx.CallHost("clipboard.copyFile", map[string]any{
		"path":        path,
		"mimeType":    mimeType,
		"displayName": displayName,
	}, func(_ any, err error) { done(err) })
}

type hostMedia struct{ cx *nsgocore.Scope }

func (h *hostMedia) SaveToGallery(path, name, mimeType string, done func(string, error)) {
	h.cx.CallHost("media.saveToGallery", map[string]any{
		"path":     path,
		"name":     name,
		"mimeType": mimeType,
	}, func(result any, err error) {
		if err != nil {
			done("", err)
			return
		}
		m, _ := result.(map[string]any)
		done(stringParam(m, "uri"), nil)
	})
}

func decodeShareEvents(result any) []ShareEvent {
	list, _ := result.([]any)
	out := make([]ShareEvent, 0, len(list))
	for _, raw := range list {
		m, ok := raw.(map[string]any)
		if !ok {
			continue
		}
		id := stringParam(m, "id")
		if id == "" {
			id = stringParam(m, "eventId")
		}
		ev := ShareEvent{ID: id, ReceivedAt: int64(intParam(m, "receivedAt"))}
		items, _ := m["items"].([]any)
		for _, rawItem := range items {
			im, ok := rawItem.(map[string]any)
			if !ok {
				continue
			}
			ev.Items = append(ev.Items, SharedItem{
				Kind:     stringParam(im, "kind"),
				Name:     stringParam(im, "name"),
				Text:     stringParam(im, "text"),
				Path:     stringParam(im, "path"),
				MimeType: stringParam(im, "mimeType"),
				Size:     int64(intParam(im, "size")),
			})
		}
		if ev.ID != "" && len(ev.Items) > 0 {
			out = append(out, ev)
		}
	}
	return out
}

func stringParam(m map[string]any, key string) string {
	if m == nil {
		return ""
	}
	if v, ok := m[key].(string); ok {
		return v
	}
	return ""
}

func intParam(m map[string]any, key string) int {
	if m == nil {
		return 0
	}
	switch v := m[key].(type) {
	case float64:
		return int(v)
	case int:
		return v
	case json.Number:
		i, _ := v.Int64()
		return int(i)
	case string:
		var i int
		_, _ = fmt.Sscanf(v, "%d", &i)
		return i
	}
	return 0
}

func boolParam(m map[string]any, key string) bool {
	if m == nil {
		return false
	}
	v, _ := m[key].(bool)
	return v
}
