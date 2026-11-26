package runtime

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"testing"

	"github.com/kasra-sh/aizen-go/config"
	"github.com/kasra-sh/aizen-go/provider"
	"github.com/kasra-sh/aizen-go/session"
	"github.com/kasra-sh/aizen-go/tool"
)

func TestToolReturnedErrorUsesToolErrorCode(t *testing.T) {
	tmp := t.TempDir()
	t.Setenv("AIZEN_CONFIG_DIR", filepath.Join(tmp, "cfg"))
	doc := &config.Document{Single: &config.Agent{
		ID: "a", Instructions: "t",
		Model: config.ModelConfig{Provider: "mock", ID: "m"},
		Tools: []string{"boom"},
		Permissions: []config.PermissionRule{
			{Action: "*", Resource: "*", Effect: "allow"},
		},
		MaxSteps: intPtr(5),
	}}
	rt := New(doc)
	rt.WorkDir = filepath.Join(tmp, "ws")
	_ = os.MkdirAll(rt.WorkDir, 0o755)
	rt.Tools.Register(tool.Definition{
		Name:        "boom",
		Description: "fails",
		InputSchema: map[string]any{"type": "object", "properties": map[string]any{}},
		Permission:  tool.PermSpec{Action: "boom"},
	}, func(ctx context.Context, name string, args map[string]any) (tool.Result, error) {
		return tool.Result{}, fmt.Errorf("executor failed")
	})
	rt.RegisterProvider(provider.NewMock([]provider.ScriptEntry{
		{Message: &session.Item{Content: []session.ContentPart{
			{Type: session.PartToolCall, ToolCallID: "c1", Name: "boom", Arguments: map[string]any{}},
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
	var found bool
	for _, it := range s.History() {
		if it.Type != session.ItemToolResult {
			continue
		}
		found = true
		if !it.IsError {
			t.Fatal("expected error tool result")
		}
		if it.Code != CodeToolError {
			t.Fatalf("code %q want %s", it.Code, CodeToolError)
		}
	}
	if !found {
		t.Fatal("no tool_result")
	}
}

func TestRetryClassifierCodes(t *testing.T) {
	codes := config.RetriesResolved{
		Classifier:     config.RetryClassifierCodes,
		RetryableCodes: []string{"rate_limit"},
	}
	if !config.ShouldRetry(codes, "rate_limit", false) {
		t.Fatal("codes mode should retry listed code even if Retryable=false")
	}
	if config.ShouldRetry(codes, "timeout", true) {
		t.Fatal("codes mode should not retry unlisted code")
	}
	prov := config.RetriesResolved{Classifier: config.RetryClassifierProvider}
	if !config.ShouldRetry(prov, "anything", true) {
		t.Fatal("provider mode should use Retryable flag")
	}
	if config.ShouldRetry(prov, "rate_limit", false) {
		t.Fatal("provider mode should not retry when Retryable=false")
	}
}

func intPtr(n int) *int { return &n }
