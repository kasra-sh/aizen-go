package store

import (
	"sort"
	"sync"
)

// Memory is an in-process Store (default for tests / conformance).
type Memory struct {
	mu          sync.Mutex
	sessions    map[string]Snapshot
	global      map[string]string
	workspaceK  map[string]map[string]string // workspaceID → key → value
}

// NewMemory returns an empty memory store.
func NewMemory() *Memory {
	return &Memory{
		sessions:   map[string]Snapshot{},
		global:     map[string]string{},
		workspaceK: map[string]map[string]string{},
	}
}

// SaveSession implements Store.
func (m *Memory) SaveSession(snap Snapshot) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.sessions[snap.ID] = snap
	return nil
}

// LoadSession implements Store.
func (m *Memory) LoadSession(id string) (Snapshot, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	s, ok := m.sessions[id]
	if !ok {
		return Snapshot{}, ErrNotFound
	}
	return s, nil
}

// ListSessions implements Store.
func (m *Memory) ListSessions(workspaceID string) ([]Meta, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	var out []Meta
	for _, s := range m.sessions {
		if s.WorkspaceID != workspaceID || !isTopLevel(s.ParentID) {
			continue
		}
		out = append(out, metaFromSnapshot(s))
	}
	sort.Slice(out, func(i, j int) bool {
		return out[i].UpdatedAt.After(out[j].UpdatedAt)
	})
	return out, nil
}

// SetGlobal implements Store.
func (m *Memory) SetGlobal(key, value string) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.global[key] = value
	return nil
}

// SetWorkspaceKey implements Store.
func (m *Memory) SetWorkspaceKey(workspaceID, key, value string) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.workspaceK[workspaceID] == nil {
		m.workspaceK[workspaceID] = map[string]string{}
	}
	m.workspaceK[workspaceID][key] = value
	return nil
}

// ResolveKey implements Store.
func (m *Memory) ResolveKey(workspaceID, key string) (string, bool, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if workspaceID != "" {
		if wk, ok := m.workspaceK[workspaceID]; ok {
			if v, ok := wk[key]; ok {
				return v, true, nil
			}
		}
	}
	if v, ok := m.global[key]; ok {
		return v, true, nil
	}
	return "", false, nil
}
