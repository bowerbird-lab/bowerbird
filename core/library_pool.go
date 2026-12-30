package core

import (
	"path/filepath"
	"sync"
)

type LibraryPool struct {
	mu      sync.Mutex
	root    *LibraryManager
	entries map[string]*libraryPoolEntry
	opening map[string]*poolOpenCall
}

type libraryPoolEntry struct {
	mgr  *LibraryManager
	refs int
}

type poolOpenCall struct {
	done chan struct{}
	err  error
}

func newLibraryPool(root *LibraryManager) *LibraryPool {
	return &LibraryPool{
		root:    root,
		entries: make(map[string]*libraryPoolEntry),
		opening: make(map[string]*poolOpenCall),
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
	for {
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
		if wait, ok := p.opening[clean]; ok {
			p.mu.Unlock()
			<-wait.done
			if wait.err != nil {
				return nil, wait.err
			}
			continue
		}
		call := &poolOpenCall{done: make(chan struct{})}
		if p.opening == nil {
			p.opening = make(map[string]*poolOpenCall)
		}
		p.opening[clean] = call
		p.mu.Unlock()

		sub := p.root.newChildManager()
		_, err := sub.openLibraryInternal(clean, false)

		p.mu.Lock()
		delete(p.opening, clean)
		if err != nil {
			call.err = err
			close(call.done)
			p.mu.Unlock()
			return nil, err
		}
		if entry, ok := p.entries[clean]; ok && entry.mgr != nil {
			if active := entry.mgr.GetActiveLibrary(); active != nil && filepath.Clean(active.Path) == clean {
				entry.refs++
				winner := entry.mgr
				close(call.done)
				p.mu.Unlock()
				sub.closeDBOnly()
				return winner, nil
			}
			delete(p.entries, clean)
		}
		p.entries[clean] = &libraryPoolEntry{mgr: sub, refs: 1}
		close(call.done)
		p.mu.Unlock()
		return sub, nil
	}
}

func (p *LibraryPool) Release(mgr *LibraryManager) {
	p.release(mgr)
}

func (p *LibraryPool) release(mgr *LibraryManager) (bool, bool) {
	if p == nil || mgr == nil {
		return false, false
	}
	p.mu.Lock()
	var toClose *LibraryManager
	found := false
	for key, entry := range p.entries {
		if entry.mgr != mgr {
			continue
		}
		found = true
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
		return true, true
	}
	return found, false
}

func (p *LibraryPool) RefCount(libraryPath string) int {
	if p == nil || libraryPath == "" {
		return 0
	}
	clean := filepath.Clean(libraryPath)
	p.mu.Lock()
	defer p.mu.Unlock()
	if entry, ok := p.entries[clean]; ok && entry != nil {
		return entry.refs
	}
	return 0
}

func (p *LibraryPool) RefCountOf(mgr *LibraryManager) int {
	if p == nil || mgr == nil {
		return 0
	}
	p.mu.Lock()
	defer p.mu.Unlock()
	for _, entry := range p.entries {
		if entry != nil && entry.mgr == mgr {
			return entry.refs
		}
	}
	return 0
}

func (p *LibraryPool) ActiveCount() int {
	if p == nil {
		return 0
	}
	p.mu.Lock()
	defer p.mu.Unlock()
	return len(p.entries)
}

func (p *LibraryPool) ShrinkMemory() {
	if p == nil {
		return
	}
	p.mu.Lock()
	mgrs := make([]*LibraryManager, 0, len(p.entries))
	for _, entry := range p.entries {
		if entry != nil && entry.mgr != nil {
			mgrs = append(mgrs, entry.mgr)
		}
	}
	p.mu.Unlock()
	for _, mgr := range mgrs {
		mgr.ShrinkDBMemory()
	}
}

func (p *LibraryPool) CloseAll() {
	if p == nil {
		return
	}
	p.mu.Lock()
	mgrs := make([]*LibraryManager, 0, len(p.entries))
	for key, entry := range p.entries {
		if entry != nil && entry.mgr != nil {
			mgrs = append(mgrs, entry.mgr)
		}
		delete(p.entries, key)
	}
	p.mu.Unlock()
	for _, mgr := range mgrs {
		mgr.closeDBOnly()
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

func (p *LibraryPool) ActiveLibraries() []*LibraryInfo {
	if p == nil {
		return nil
	}
	p.mu.Lock()
	defer p.mu.Unlock()
	out := make([]*LibraryInfo, 0, len(p.entries))
	for _, entry := range p.entries {
		if entry == nil || entry.mgr == nil {
			continue
		}
		if info := entry.mgr.GetActiveLibrary(); info != nil {
			cp := *info
			out = append(out, &cp)
		}
	}
	return out
}

func (p *LibraryPool) ActiveManagers() []*LibraryManager {
	if p == nil {
		return nil
	}
	p.mu.Lock()
	defer p.mu.Unlock()
	out := make([]*LibraryManager, 0, len(p.entries))
	for _, entry := range p.entries {
		if entry != nil && entry.mgr != nil && entry.mgr.GetActiveLibrary() != nil {
			out = append(out, entry.mgr)
		}
	}
	return out
}

func (p *LibraryPool) FindByID(libraryID string) *LibraryManager {
	if p == nil || libraryID == "" {
		return nil
	}
	p.mu.Lock()
	defer p.mu.Unlock()
	for _, entry := range p.entries {
		if entry == nil || entry.mgr == nil {
			continue
		}
		if info := entry.mgr.GetActiveLibrary(); info != nil && info.ID == libraryID {
			return entry.mgr
		}
	}
	return nil
}
