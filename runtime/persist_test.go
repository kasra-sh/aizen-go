package runtime

import (
	"context"
	"os"
	"path/filepath"
	"testing"

	"github.com/kasra-sh/aizen-go/config"
	"github.com/kasra-sh/aizen-go/paths"
	"github.com/kasra-sh/aizen-go/provider"
	"github.com/kasra-sh/aizen-go/session"
	"github.com/kasra-sh/aizen-go/store"
)

func TestPersistAndLoadSession(t *testing.T) {
	tmp := t.TempDir()
	t.Setenv(paths.EnvConfigDir, filepath.Join(tmp, "cfg"))
	wd := filepath.Join(tmp, "ws")
	if err := os.MkdirAll(wd, 0o755); err != nil {
		t.Fatal(err)
	}

	doc := singleDoc(&config.Agent{
		ID:           "coder",
		Instructions: "hi",
		Model:        config.ModelConfig{Provider: "mock", ID: "m1"},
	})
	rt := New(doc)
	rt.WorkDir = wd
	mock := provider.NewMock([]provider.ScriptEntry{{
		Message: &session.Item{
			Type: session.ItemMessage, Role: session.RoleAssistant,
			Content: []session.ContentPart{{Type: session.PartText, Text: "ok"}},
		},
		FinishReason: "stop",
	}})
	rt.RegisterProvider(mock)
	mem := store.NewMemory()
	rt.Store = mem

	s, err := rt.Create("coder")
	if err != nil {
		t.Fatal(err)
	}
	if s.WorkspaceID == "" || len(s.ID) < 5 || s.ID[:4] != "ses_" {
		t.Fatalf("ids: %q %q", s.WorkspaceID, s.ID)
	}

	_, err = rt.Submit(context.Background(), s.ID, session.UserInput{Text: "hello world"})
	if err != nil {
		t.Fatal(err)
	}
	s.Lock()
	title := s.Title
	sid := s.ID
	ws := s.WorkspaceID
	n := len(s.Transcript)
	s.Unlock()
	if title != "hello world" {
		t.Fatalf("title %q", title)
	}
	if n < 2 {
		t.Fatalf("transcript len %d", n)
	}

	list, err := mem.ListSessions(ws)
	if err != nil || len(list) != 1 {
		t.Fatalf("list: %v %+v", err, list)
	}

	rt2 := New(doc)
	rt2.WorkDir = wd
	rt2.RegisterProvider(provider.NewMock(nil))
	rt2.Store = mem
	loaded, err := rt2.LoadSession(sid)
	if err != nil {
		t.Fatal(err)
	}
	if loaded.Title != "hello world" || len(loaded.Transcript) < 2 {
		t.Fatalf("loaded: title=%q items=%d", loaded.Title, len(loaded.Transcript))
	}
}

func TestWorkspaceIDStableAcrossMove(t *testing.T) {
	tmp := t.TempDir()
	t.Setenv(paths.EnvConfigDir, filepath.Join(tmp, "cfg"))
	wd := filepath.Join(tmp, "ws")
	if err := os.MkdirAll(wd, 0o755); err != nil {
		t.Fatal(err)
	}
	doc := singleDoc(&config.Agent{
		ID:           "coder",
		Instructions: "hi",
		Model:        config.ModelConfig{Provider: "mock", ID: "m1"},
	})
	rt := New(doc)
	rt.WorkDir = wd
	rt.RegisterProvider(provider.NewMock(nil))
	s, err := rt.Create("coder")
	if err != nil {
		t.Fatal(err)
	}
	ws := s.WorkspaceID
	moved := filepath.Join(tmp, "moved")
	if err := os.Rename(wd, moved); err != nil {
		t.Fatal(err)
	}
	rt2 := New(doc)
	rt2.WorkDir = moved
	rt2.RegisterProvider(provider.NewMock(nil))
	s2, err := rt2.Create("coder")
	if err != nil {
		t.Fatal(err)
	}
	if s2.WorkspaceID != ws {
		t.Fatalf("workspace id changed after move: %q vs %q", s2.WorkspaceID, ws)
	}
}
