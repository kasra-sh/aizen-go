package runtime

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/kasra-sh/aizen-go/config"
	"github.com/kasra-sh/aizen-go/provider"
	"github.com/kasra-sh/aizen-go/session"
	"github.com/kasra-sh/aizen-go/tool"
)

func TestToolEventsIncludeArgsNameSummary(t *testing.T) {
	tmp := t.TempDir()
	t.Setenv("AIZEN_CONFIG_DIR", filepath.Join(tmp, "cfg"))
	doc := &config.Document{Single: &config.Agent{
		ID: "a", Instructions: "t",
		Model: config.ModelConfig{Provider: "mock", ID: "m"},
		Tools: []string{"ping"},
		Permissions: []config.PermissionRule{
			{Action: "*", Resource: "*", Effect: "allow"},
		},
		MaxSteps: intPtr(5),
	}}
	rt := New(doc)
	rt.WorkDir = filepath.Join(tmp, "ws")
	_ = os.MkdirAll(rt.WorkDir, 0o755)
	rt.Tools.Register(tool.Definition{
		Name:        "ping",
		Description: "ping",
		InputSchema: map[string]any{
			"type": "object",
			"properties": map[string]any{
				"path": map[string]any{"type": "string"},
			},
		},
		Permission: tool.PermSpec{Action: "ping", ResourceFrom: "path"},
	}, func(ctx context.Context, name string, args map[string]any) (tool.Result, error) {
		return tool.TextResult("pong from tool", false, ""), nil
	})
	rt.RegisterProvider(provider.NewMock([]provider.ScriptEntry{
		{Message: &session.Item{Content: []session.ContentPart{
			{Type: session.PartToolCall, ToolCallID: "c1", Name: "ping", Arguments: map[string]any{"path": "x.go"}},
		}}, FinishReason: "tool_calls"},
		{Message: &session.Item{Content: []session.ContentPart{{Type: session.PartText, Text: "done"}}}, FinishReason: "stop"},
	}))
	s, err := rt.Create("a")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := rt.Submit(context.Background(), s.ID, session.UserInput{Text: "go"}); err != nil {
		t.Fatal(err)
	}

	var started, completed bool
	for _, ev := range rt.Events() {
		switch ev.Type {
		case EventToolStarted:
			started = true
			if ev.Data["name"] != "ping" {
				t.Fatalf("started name %#v", ev.Data["name"])
			}
			args, ok := ev.Data["args"].(map[string]any)
			if !ok || args["path"] != "x.go" {
				t.Fatalf("started args %#v", ev.Data["args"])
			}
		case EventToolCompleted:
			completed = true
			if ev.Data["name"] != "ping" {
				t.Fatalf("completed name %#v", ev.Data["name"])
			}
			if ev.Data["isError"] != false {
				t.Fatalf("isError %#v", ev.Data["isError"])
			}
			if ev.Data["summary"] != "pong from tool" {
				t.Fatalf("summary %#v", ev.Data["summary"])
			}
		}
	}
	if !started || !completed {
		t.Fatalf("started=%v completed=%v", started, completed)
	}
}

func TestDenyEmitsToolLifecycle(t *testing.T) {
	tmp := t.TempDir()
	t.Setenv("AIZEN_CONFIG_DIR", filepath.Join(tmp, "cfg"))
	doc := &config.Document{Single: &config.Agent{
		ID: "a", Instructions: "t",
		Model: config.ModelConfig{Provider: "mock", ID: "m"},
		Tools: []string{"ping"},
		Permissions: []config.PermissionRule{
			{Action: "*", Resource: "*", Effect: "deny"},
		},
		MaxSteps: intPtr(5),
	}}
	rt := New(doc)
	rt.WorkDir = filepath.Join(tmp, "ws")
	_ = os.MkdirAll(rt.WorkDir, 0o755)
	rt.Tools.Register(tool.Definition{
		Name:        "ping",
		Description: "ping",
		InputSchema: map[string]any{"type": "object", "properties": map[string]any{}},
		Permission:  tool.PermSpec{Action: "ping"},
	}, func(ctx context.Context, name string, args map[string]any) (tool.Result, error) {
		t.Fatal("should not run")
		return tool.Result{}, nil
	})
	rt.RegisterProvider(provider.NewMock([]provider.ScriptEntry{
		{Message: &session.Item{Content: []session.ContentPart{
			{Type: session.PartToolCall, ToolCallID: "c1", Name: "ping", Arguments: map[string]any{}},
		}}, FinishReason: "tool_calls"},
		{Message: &session.Item{Content: []session.ContentPart{{Type: session.PartText, Text: "done"}}}, FinishReason: "stop"},
	}))
	s, err := rt.Create("a")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := rt.Submit(context.Background(), s.ID, session.UserInput{Text: "go"}); err != nil {
		t.Fatal(err)
	}
	var sawStarted, sawCompleted bool
	for _, ev := range rt.Events() {
		if ev.Type == EventToolStarted {
			sawStarted = true
		}
		if ev.Type == EventToolCompleted {
			sawCompleted = true
			if ev.Data["isError"] != true {
				t.Fatalf("want isError true, got %#v", ev.Data["isError"])
			}
			if ev.Data["name"] != "ping" {
				t.Fatalf("name %#v", ev.Data["name"])
			}
		}
	}
	if !sawStarted || !sawCompleted {
		t.Fatalf("started=%v completed=%v", sawStarted, sawCompleted)
	}
}

func TestCollapseToolText(t *testing.T) {
	if got := collapseToolText("a\n\nb   c", 10); got != "a b c" {
		t.Fatalf("%q", got)
	}
	if got := collapseToolText("hello world this is long", 5); got != "hello…" {
		t.Fatalf("%q", got)
	}
	if got := collapseToolText("  ", 10); got != "" {
		t.Fatalf("%q", got)
	}
	long := strings.Repeat("x", 300)
	got := collapseToolText(long, toolSummaryMax)
	if !strings.HasSuffix(got, "…") || len([]rune(got)) != toolSummaryMax+1 {
		t.Fatalf("len=%d got=%q", len([]rune(got)), got[:20]+"...")
	}
}
