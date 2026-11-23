package store

import (
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/kasra-sh/aizen-go/session"
)

func sampleSnap(id, ws, title string) Snapshot {
	return Snapshot{
		ID:          id,
		WorkspaceID: ws,
		WorkDir:     "/tmp/ws",
		Title:       title,
		ActiveAgent: "coder",
		ModelID:     "gpt",
		Provider:    "openai",
		Mode:        session.ModeAgent,
		Transcript: []session.Item{{
			ID: "msg_1", Type: session.ItemMessage, Role: session.RoleUser,
			Content: []session.ContentPart{{Type: session.PartText, Text: "hello"}},
			CreatedAt: time.Now().UTC(),
		}},
		UpdatedAt: time.Now().UTC(),
		CreatedAt: time.Now().UTC(),
	}
}

func exerciseStore(t *testing.T, st Store) {
	t.Helper()
	a := sampleSnap("ses_a", "ws_1", "first")
	b := sampleSnap("ses_b", "ws_1", "second")
	b.UpdatedAt = a.UpdatedAt.Add(time.Second)
	child := sampleSnap("ses_c", "ws_1", "child")
	child.ParentID = "ses_a"
	other := sampleSnap("ses_d", "ws_2", "other")

	for _, s := range []Snapshot{a, b, child, other} {
		if err := st.SaveSession(s); err != nil {
			t.Fatal(err)
		}
	}
	got, err := st.LoadSession("ses_a")
	if err != nil {
		t.Fatal(err)
	}
	if got.Title != "first" || len(got.Transcript) != 1 {
		t.Fatalf("load: %+v", got)
	}
	if got.Transcript[0].Content[0].Text != "hello" {
		t.Fatalf("transcript: %+v", got.Transcript)
	}
	list, err := st.ListSessions("ws_1")
	if err != nil {
		t.Fatal(err)
	}
	if len(list) != 2 {
		t.Fatalf("list len %d want 2: %+v", len(list), list)
	}
	if list[0].ID != "ses_b" || list[1].ID != "ses_a" {
		t.Fatalf("order: %+v", list)
	}
	if err := st.SetGlobal("prompt.history", "one"); err != nil {
		t.Fatal(err)
	}
	if err := st.SetWorkspaceKey("ws_1", "prompt.history", "override"); err != nil {
		t.Fatal(err)
	}
	v, ok, err := st.ResolveKey("ws_1", "prompt.history")
	if err != nil || !ok || v != "override" {
		t.Fatalf("workspace key: %v %v %q", err, ok, v)
	}
	v, ok, err = st.ResolveKey("ws_2", "prompt.history")
	if err != nil || !ok || v != "one" {
		t.Fatalf("global key: %v %v %q", err, ok, v)
	}
	_, ok, err = st.ResolveKey("ws_1", "missing")
	if err != nil || ok {
		t.Fatalf("missing: %v %v", err, ok)
	}
}

func TestMemoryStore(t *testing.T) {
	exerciseStore(t, NewMemory())
}

func TestMarkdownStore(t *testing.T) {
	tmp := t.TempDir()
	st, err := OpenMarkdown(filepath.Join(tmp, "global"), filepath.Join(tmp, "ws"))
	if err != nil {
		t.Fatal(err)
	}
	exerciseStore(t, st)
}

func TestSQLiteStore(t *testing.T) {
	tmp := t.TempDir()
	st, err := OpenSQLite(filepath.Join(tmp, "aizen.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = st.Close() })
	exerciseStore(t, st)
}

func TestTitleFromUserText(t *testing.T) {
	if got := TitleFromUserText("  hello\nworld "); got != "hello" {
		t.Fatalf("got %q", got)
	}
	long := strings.Repeat("x", 100)
	got := TitleFromUserText(long)
	if len([]rune(got)) != 81 || !strings.HasSuffix(got, "…") {
		t.Fatalf("got %q len %d", got, len([]rune(got)))
	}
}

func TestNewSessionID(t *testing.T) {
	a, err := NewSessionID()
	if err != nil || len(a) < 8 || a[:4] != "ses_" {
		t.Fatalf("%v %q", err, a)
	}
	b, _ := NewSessionID()
	if a == b {
		t.Fatal("ids should differ")
	}
}
