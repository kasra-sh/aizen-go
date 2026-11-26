package runtime

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"testing"

	"github.com/kasra-sh/aizen-go/config"
	"github.com/kasra-sh/aizen-go/hook"
	"github.com/kasra-sh/aizen-go/provider"
	"github.com/kasra-sh/aizen-go/session"
	"github.com/kasra-sh/aizen-go/zerr"
)

func TestBeforeDrainHookErrorStopsDrain(t *testing.T) {
	tmp := t.TempDir()
	t.Setenv("AIZEN_CONFIG_DIR", filepath.Join(tmp, "cfg"))
	doc := &config.Document{Single: &config.Agent{
		ID: "a", Instructions: "t",
		Model: config.ModelConfig{Provider: "mock", ID: "m"},
		Hooks: map[string][]string{"before_drain": {"boom"}},
	}}
	rt := New(doc)
	rt.WorkDir = filepath.Join(tmp, "ws")
	_ = os.MkdirAll(rt.WorkDir, 0o755)
	rt.RegisterProvider(provider.NewMock([]provider.ScriptEntry{
		{Message: &session.Item{Content: []session.ContentPart{{Type: session.PartText, Text: "hi"}}}, FinishReason: "stop"},
	}))
	rt.Hooks.Register("boom", func(ctx context.Context, hc hook.Context) error {
		return fmt.Errorf("nope")
	})
	s, err := rt.Create("a")
	if err != nil {
		t.Fatal(err)
	}
	reason, err := rt.Submit(context.Background(), s.ID, session.UserInput{Text: "x"})
	if err != nil {
		t.Fatal(err)
	}
	if reason != session.StopError {
		t.Fatalf("reason %s", reason)
	}
}

func TestUnknownHookCode(t *testing.T) {
	tmp := t.TempDir()
	t.Setenv("AIZEN_CONFIG_DIR", filepath.Join(tmp, "cfg"))
	doc := &config.Document{Single: &config.Agent{
		ID: "a", Instructions: "t",
		Model: config.ModelConfig{Provider: "mock", ID: "m"},
		Hooks: map[string][]string{"before_session": {"missing"}},
	}}
	rt := New(doc)
	rt.WorkDir = filepath.Join(tmp, "ws")
	_ = os.MkdirAll(rt.WorkDir, 0o755)
	_, err := rt.Create("a")
	if err == nil {
		t.Fatal("expected error")
	}
	ze, ok := err.(*zerr.Error)
	if !ok || ze.Code != CodeUnknownHook {
		t.Fatalf("got %#v", err)
	}
}

func TestPhaseHookMutatesInstructions(t *testing.T) {
	tmp := t.TempDir()
	t.Setenv("AIZEN_CONFIG_DIR", filepath.Join(tmp, "cfg"))
	doc := &config.Document{Single: &config.Agent{
		ID: "a", Instructions: "BASE",
		Model: config.ModelConfig{Provider: "mock", ID: "m"},
		Hooks: map[string][]string{"before_execution": {"mut"}},
	}}
	rt := New(doc)
	rt.WorkDir = filepath.Join(tmp, "ws")
	_ = os.MkdirAll(rt.WorkDir, 0o755)
	mock := provider.NewMock([]provider.ScriptEntry{
		{Message: &session.Item{Content: []session.ContentPart{{Type: session.PartText, Text: "ok"}}}, FinishReason: "stop"},
	})
	rt.RegisterProvider(mock)
	rt.Hooks.Register("mut", func(ctx context.Context, hc hook.Context) error {
		hc.Data["instructions"] = "PHASE_OVERLAY"
		return nil
	})
	s, err := rt.Create("a")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := rt.Submit(context.Background(), s.ID, session.UserInput{Text: "x"}); err != nil {
		t.Fatal(err)
	}
	if len(mock.Calls) < 1 || !stringsHasPrefix(mock.Calls[0].Instructions, "PHASE_OVERLAY") {
		t.Fatalf("instructions %#v", mock.Calls[0].Instructions)
	}
}

func stringsHasPrefix(s, p string) bool {
	return len(s) >= len(p) && s[:len(p)] == p
}
