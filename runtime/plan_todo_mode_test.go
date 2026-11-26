package runtime

import (
	"context"
	"os"
	"path/filepath"
	"testing"

	"github.com/kasra-sh/aizen-go/config"
	"github.com/kasra-sh/aizen-go/session"
)

func TestTodoCompleteAllowedInPlanMode(t *testing.T) {
	tmp := t.TempDir()
	t.Setenv("AIZEN_CONFIG_DIR", filepath.Join(tmp, "cfg"))
	doc := &config.Document{Single: &config.Agent{
		ID: "a", Instructions: "t",
		Model:       config.ModelConfig{Provider: "mock", ID: "m"},
		DefaultMode: session.ModePlan,
	}}
	rt := New(doc)
	rt.WorkDir = filepath.Join(tmp, "ws")
	_ = os.MkdirAll(rt.WorkDir, 0o755)
	s, err := rt.Create("a")
	if err != nil {
		t.Fatal(err)
	}
	s.Lock()
	s.PlanTodos = []session.PlanTodo{{ID: "t1", Content: "one", Done: false}}
	s.PlanMarkdown = "# Plan\n\n## Todos\n\n- [ ] id: t1 — one\n"
	s.Unlock()

	ctx := context.WithValue(context.Background(), ctxKeySessionID, s.ID)
	res, err := rt.execTodo(ctx, "todo", map[string]any{"action": "complete", "id": "t1"})
	if err != nil {
		t.Fatal(err)
	}
	if res.IsError {
		t.Fatalf("unexpected error: %#v", res)
	}
	s.Lock()
	done := s.PlanTodos[0].Done
	s.Unlock()
	if !done {
		t.Fatal("todo not completed")
	}
}
