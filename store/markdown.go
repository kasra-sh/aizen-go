package store

import (
	"bytes"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"time"

	"gopkg.in/yaml.v3"
)

// Markdown persists sessions as {globalDir}/sessions/{id}.md and keys as files.
type Markdown struct {
	mu        sync.Mutex
	globalDir string
}

// OpenMarkdown creates a markdown-backed store under globalDir.
// workspaceDir is accepted for host API symmetry (global + workspace paths) but
// unused here: session files and KV live under globalDir; rules/skills remain the
// workdir markdown trees (see specs/13-paths.md).
func OpenMarkdown(globalDir, _ string) (*Markdown, error) {
	for _, d := range []string{
		filepath.Join(globalDir, "sessions"),
		filepath.Join(globalDir, "keys", "global"),
		filepath.Join(globalDir, "keys", "workspace"),
	} {
		if err := os.MkdirAll(d, 0o755); err != nil {
			return nil, err
		}
	}
	return &Markdown{globalDir: globalDir}, nil
}

func (m *Markdown) sessionPath(id string) string {
	return filepath.Join(m.globalDir, "sessions", id+".md")
}

func (m *Markdown) globalKeyPath(key string) string {
	return filepath.Join(m.globalDir, "keys", "global", sanitizeKey(key))
}

func (m *Markdown) workspaceKeyPath(workspaceID, key string) string {
	return filepath.Join(m.globalDir, "keys", "workspace", workspaceID, sanitizeKey(key))
}

func sanitizeKey(key string) string {
	key = strings.TrimSpace(key)
	key = strings.ReplaceAll(key, "/", "_")
	key = strings.ReplaceAll(key, string(filepath.Separator), "_")
	if key == "" {
		return "_empty"
	}
	return key
}

// SaveSession implements Store.
func (m *Markdown) SaveSession(snap Snapshot) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if snap.UpdatedAt.IsZero() {
		snap.UpdatedAt = time.Now().UTC()
	}
	meta, err := json.Marshal(snap)
	if err != nil {
		return err
	}
	var asMap map[string]any
	if err := json.Unmarshal(meta, &asMap); err != nil {
		return err
	}
	delete(asMap, "transcript")
	fm, err := yaml.Marshal(asMap)
	if err != nil {
		return err
	}
	tr, err := json.MarshalIndent(snap.Transcript, "", "  ")
	if err != nil {
		return err
	}
	var b strings.Builder
	b.WriteString("---\n")
	b.Write(fm)
	if !bytes.HasSuffix(fm, []byte("\n")) {
		b.WriteByte('\n')
	}
	b.WriteString("---\n\n")
	b.WriteString("```json\n")
	b.Write(tr)
	b.WriteString("\n```\n")
	return os.WriteFile(m.sessionPath(snap.ID), []byte(b.String()), 0o644)
}

// LoadSession implements Store.
func (m *Markdown) LoadSession(id string) (Snapshot, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	raw, err := os.ReadFile(m.sessionPath(id))
	if err != nil {
		if os.IsNotExist(err) {
			return Snapshot{}, ErrNotFound
		}
		return Snapshot{}, err
	}
	return parseMarkdownSession(raw)
}

func parseMarkdownSession(raw []byte) (Snapshot, error) {
	s := string(raw)
	if !strings.HasPrefix(s, "---\n") {
		return Snapshot{}, fmt.Errorf("store/markdown: missing frontmatter")
	}
	rest := s[4:]
	end := strings.Index(rest, "\n---\n")
	if end < 0 {
		return Snapshot{}, fmt.Errorf("store/markdown: unclosed frontmatter")
	}
	fm := rest[:end]
	body := rest[end+5:]
	var asMap map[string]any
	if err := yaml.Unmarshal([]byte(fm), &asMap); err != nil {
		return Snapshot{}, err
	}
	metaJSON, err := json.Marshal(asMap)
	if err != nil {
		return Snapshot{}, err
	}
	var snap Snapshot
	if err := json.Unmarshal(metaJSON, &snap); err != nil {
		return Snapshot{}, err
	}
	trJSON, ok := extractJSONFence(body)
	if !ok {
		return Snapshot{}, fmt.Errorf("store/markdown: missing transcript json fence")
	}
	if err := json.Unmarshal([]byte(trJSON), &snap.Transcript); err != nil {
		return Snapshot{}, err
	}
	return snap, nil
}

func extractJSONFence(body string) (string, bool) {
	const open = "```json"
	i := strings.Index(body, open)
	if i < 0 {
		return "", false
	}
	rest := body[i+len(open):]
	rest = strings.TrimPrefix(rest, "\n")
	j := strings.Index(rest, "```")
	if j < 0 {
		return "", false
	}
	return strings.TrimSpace(rest[:j]), true
}

// ListSessions implements Store.
func (m *Markdown) ListSessions(workspaceID string) ([]Meta, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	dir := filepath.Join(m.globalDir, "sessions")
	entries, err := os.ReadDir(dir)
	if err != nil {
		if os.IsNotExist(err) {
			return nil, nil
		}
		return nil, err
	}
	var out []Meta
	for _, e := range entries {
		if e.IsDir() || !strings.HasSuffix(e.Name(), ".md") {
			continue
		}
		raw, err := os.ReadFile(filepath.Join(dir, e.Name()))
		if err != nil {
			continue
		}
		snap, err := parseMarkdownSession(raw)
		if err != nil {
			continue
		}
		if snap.WorkspaceID != workspaceID || !isTopLevel(snap.ParentID) {
			continue
		}
		out = append(out, metaFromSnapshot(snap))
	}
	sort.Slice(out, func(i, j int) bool {
		return out[i].UpdatedAt.After(out[j].UpdatedAt)
	})
	return out, nil
}

// SetGlobal implements Store.
func (m *Markdown) SetGlobal(key, value string) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	return os.WriteFile(m.globalKeyPath(key), []byte(value), 0o644)
}

// SetWorkspaceKey implements Store.
func (m *Markdown) SetWorkspaceKey(workspaceID, key, value string) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	dir := filepath.Join(m.globalDir, "keys", "workspace", workspaceID)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	return os.WriteFile(m.workspaceKeyPath(workspaceID, key), []byte(value), 0o644)
}

// ResolveKey implements Store.
func (m *Markdown) ResolveKey(workspaceID, key string) (string, bool, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if workspaceID != "" {
		b, err := os.ReadFile(m.workspaceKeyPath(workspaceID, key))
		if err == nil {
			return string(b), true, nil
		}
		if !os.IsNotExist(err) {
			return "", false, err
		}
	}
	b, err := os.ReadFile(m.globalKeyPath(key))
	if err == nil {
		return string(b), true, nil
	}
	if os.IsNotExist(err) {
		return "", false, nil
	}
	return "", false, err
}
