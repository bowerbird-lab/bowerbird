package core

import (
	"path/filepath"
	"sync"
)

type LibraryPool struct {
	mu      sync.Mutex
	root    *LibraryManager
	entries map[string]*libraryPoolEntry
}

type libraryPoolEntry struct {
	mgr  *LibraryManager
	refs int
}

func newLibraryPool(root *LibraryManager) *LibraryPool {
	return &LibraryPool{
		root:    root,
		entries: make(map[string]*libraryPoolEntry),
	}
}

func (p *LibraryPool) RegisterInitial(mgr *LibraryManager) {
	if p == nil || mgr == nil {
		return
	}
	path := mgr.GetActiveLibraryPath()
	if path == "" {
		return
	}
	clean := filepath.Clean(path)
	p.mu.Lock()
	defer p.mu.Unlock()
	for key, entry := range p.entries {
		if key != clean && entry.mgr == mgr {
			delete(p.entries, key)
		}
	}
	if existing, ok := p.entries[clean]; ok {
		if existing.mgr == mgr {
			return
		}
	}
	p.entries[clean] = &libraryPoolEntry{mgr: mgr, refs: 1}
}

func (p *LibraryPool) Acquire(libraryPath string) (*LibraryManager, error) {
	clean := filepath.Clean(libraryPath)
	p.mu.Lock()
	if entry, ok := p.entries[clean]; ok && entry.mgr != nil {
		if active := entry.mgr.GetActiveLibrary(); active != nil && filepath.Clean(active.Path) == clean {
			entry.refs++
			mgr := entry.mgr
			p.mu.Unlock()
			return mgr, nil
		}
		delete(p.entries, clean)
	}
	p.mu.Unlock()

	sub := p.root.newChildManager()
	if _, err := sub.openLibraryInternal(clean, false); err != nil {
		return nil, err
	}

	p.mu.Lock()
	if entry, ok := p.entries[clean]; ok && entry.mgr != nil {
		if active := entry.mgr.GetActiveLibrary(); active != nil && filepath.Clean(active.Path) == clean {
			entry.refs++
			winner := entry.mgr
			p.mu.Unlock()
			sub.closeDBOnly()
			return winner, nil
		}
		delete(p.entries, clean)
	}
	p.entries[clean] = &libraryPoolEntry{mgr: sub, refs: 1}
	p.mu.Unlock()
	return sub, nil
}

func (p *LibraryPool) Release(mgr *LibraryManager) {
	if p == nil || mgr == nil {
		return
	}
	p.mu.Lock()
	var toClose *LibraryManager
	for key, entry := range p.entries {
		if entry.mgr != mgr {
			continue
		}
		entry.refs--
		if entry.refs <= 0 {
			delete(p.entries, key)
			toClose = entry.mgr
		}
		break
	}
	p.mu.Unlock()
	if toClose != nil {
		toClose.closeDBOnly()
	}
}

func (p *LibraryPool) AnyActive() *LibraryManager {
	if p == nil {
		return nil
	}
	p.mu.Lock()
	defer p.mu.Unlock()
	for _, entry := range p.entries {
		if entry.mgr != nil && entry.mgr.GetActiveLibrary() != nil {
			return entry.mgr
		}
	}
	return nil
}
