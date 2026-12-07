package connect

import (
	"encoding/json"
	"os"
	"path/filepath"
	"sort"
	"sync"
	"time"
)

// PeerRecord stores a paired remote Bowerbird peer.
type PeerRecord struct {
	ID          string `json:"id"`
	BaseURL     string `json:"baseUrl"`
	Token       string `json:"token,omitempty"`
	Name        string `json:"name"`
	Platform    string `json:"platform,omitempty"`
	LibraryName string `json:"libraryName,omitempty"`
	LastUsedAt  int64  `json:"lastUsedAt"`
}

type peerStoreFile struct {
	Version    int          `json:"version"`
	ActivePeer string       `json:"activePeer,omitempty"`
	Peers      []PeerRecord `json:"peers"`
}

// PeerStore persists paired peer connections atomically in a JSON file.
type PeerStore struct {
	mu   sync.RWMutex
	path string
	data peerStoreFile
}

// NewPeerStore loads or initializes a PeerStore at path.
func NewPeerStore(path string) (*PeerStore, error) {
	s := &PeerStore{
		path: path,
		data: peerStoreFile{Version: 1},
	}
	if path != "" {
		if raw, err := os.ReadFile(path); err == nil && len(raw) > 0 {
			var parsed peerStoreFile
			if uErr := json.Unmarshal(raw, &parsed); uErr == nil {
				if parsed.Version == 0 {
					parsed.Version = 1
				}
				s.data = parsed
			}
		}
	}
	return s, nil
}

// List returns all saved peers sorted by LastUsedAt descending.
func (s *PeerStore) List() []PeerRecord {
	s.mu.RLock()
	defer s.mu.RUnlock()
	out := make([]PeerRecord, len(s.data.Peers))
	copy(out, s.data.Peers)
	sort.SliceStable(out, func(i, j int) bool {
		return out[i].LastUsedAt > out[j].LastUsedAt
	})
	return out
}

// ActiveID returns the currently selected peer ID, or "" if local mode.
func (s *PeerStore) ActiveID() string {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.data.ActivePeer
}

// SetActive sets the active peer ID ("" switches back to local library).
func (s *PeerStore) SetActive(id string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.data.ActivePeer = id
	return s.saveLocked()
}

// Upsert adds or updates a peer record and persists it.
func (s *PeerStore) Upsert(rec PeerRecord) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if rec.LastUsedAt == 0 {
		rec.LastUsedAt = time.Now().UnixMilli()
	}
	if rec.ID == "" {
		rec.ID = rec.BaseURL
	}
	for i := range s.data.Peers {
		if s.data.Peers[i].ID == rec.ID || (rec.BaseURL != "" && s.data.Peers[i].BaseURL == rec.BaseURL) {
			s.data.Peers[i] = rec
			return s.saveLocked()
		}
	}
	s.data.Peers = append(s.data.Peers, rec)
	return s.saveLocked()
}

// Remove deletes a peer record by ID or BaseURL.
func (s *PeerStore) Remove(idOrURL string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	filtered := s.data.Peers[:0]
	for _, p := range s.data.Peers {
		if p.ID == idOrURL || p.BaseURL == idOrURL {
			if s.data.ActivePeer == p.ID {
				s.data.ActivePeer = ""
			}
			continue
		}
		filtered = append(filtered, p)
	}
	s.data.Peers = filtered
	return s.saveLocked()
}

func (s *PeerStore) saveLocked() error {
	if s.path == "" {
		return nil
	}
	if err := os.MkdirAll(filepath.Dir(s.path), 0o755); err != nil {
		return err
	}
	data, err := json.MarshalIndent(s.data, "", "  ")
	if err != nil {
		return err
	}
	tmp := s.path + ".tmp"
	if err := os.WriteFile(tmp, data, 0o600); err != nil {
		return err
	}
	return os.Rename(tmp, s.path)
}
