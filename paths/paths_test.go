package paths

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestEnsureSessionDirsAndPlan(t *testing.T) {
	tmp := t.TempDir()
	t.Setenv(EnvConfigDir, filepath.Join(tmp, "cfg"))
	wd := filepath.Join(tmp, "ws")
	if err := os.MkdirAll(wd, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := EnsureSessionDirs(wd); err != nil {
		t.Fatal(err)
	}
	for _, p := range []string{WorkspaceSkills(wd), WorkspaceSpecs(wd), WorkspaceUploads(wd), GlobalPlans(), GlobalSkills()} {
		st, err := os.Stat(p)
		if err != nil || !st.IsDir() {
			t.Fatalf("missing dir %s: %v", p, err)
		}
	}
	if err := WritePlan("ses_1", "# Plan\n"); err != nil {
		t.Fatal(err)
	}
	b, err := os.ReadFile(PlanFile("ses_1"))
	if err != nil || string(b) != "# Plan\n" {
		t.Fatalf("plan write: %v %q", err, b)
	}
	id1, err := EnsureWorkspaceID(wd)
	if err != nil || !strings.HasPrefix(id1, "ws_") {
		t.Fatalf("workspace id: %v %q", err, id1)
	}
	id2, err := EnsureWorkspaceID(wd)
	if err != nil || id2 != id1 {
		t.Fatalf("workspace id not stable: %v %q vs %q", err, id2, id1)
	}
}

func TestGlobalConfigDirPrecedence(t *testing.T) {
	tmp := t.TempDir()
	t.Setenv(EnvConfigDir, filepath.Join(tmp, "override"))
	t.Setenv("XDG_CONFIG_HOME", filepath.Join(tmp, "xdg"))
	if got := GlobalConfigDir(); got != filepath.Join(tmp, "override") {
		t.Fatalf("got %s", got)
	}
}
