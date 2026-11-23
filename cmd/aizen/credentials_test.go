package main

import (
	"os"
	"strings"
	"testing"

	"github.com/kasra-sh/aizen-go/config"
	"github.com/kasra-sh/aizen-go/paths"
	"github.com/kasra-sh/aizen-go/runtime"
	"github.com/kasra-sh/aizen-go/secret"
)

func TestCredentialsRoundTrip(t *testing.T) {
	tmp := t.TempDir()
	t.Setenv(paths.EnvConfigDir, tmp)
	_ = os.Unsetenv("TEST_CRED_KEY")

	if err := saveCredential("TEST_CRED_KEY", "secret-value"); err != nil {
		t.Fatal(err)
	}
	path := paths.GlobalCredentialsFile()
	if st, err := os.Stat(path); err != nil {
		t.Fatal(err)
	} else if st.Mode().Perm()&0o077 != 0 {
		t.Fatalf("mode %v should be owner-only", st.Mode())
	}

	_ = os.Unsetenv("TEST_CRED_KEY")
	if err := loadCredentialsIntoEnv(); err != nil {
		t.Fatal(err)
	}
	if got := os.Getenv("TEST_CRED_KEY"); got != "secret-value" {
		t.Fatalf("got %q", got)
	}

	t.Setenv("TEST_CRED_KEY", "from-env")
	if err := loadCredentialsIntoEnv(); err != nil {
		t.Fatal(err)
	}
	if got := os.Getenv("TEST_CRED_KEY"); got != "from-env" {
		t.Fatalf("env should win: %q", got)
	}

	if err := saveCredential("OTHER_KEY", "two"); err != nil {
		t.Fatal(err)
	}
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	s := string(raw)
	if !strings.Contains(s, "TEST_CRED_KEY=secret-value") || !strings.Contains(s, "OTHER_KEY=two") {
		t.Fatalf("file: %s", s)
	}
}

func TestWorkspaceCredentialsAndSeed(t *testing.T) {
	tmp := t.TempDir()
	t.Setenv(paths.EnvConfigDir, tmp)
	ws := "ws_test123"

	doc := &config.Document{
		Secrets: []config.SecretDecl{{
			Name: "TAVILY_API_KEY", Source: "ask", Persist: "workspace",
		}},
	}
	rt := runtime.New(doc)
	rt.InitSecrets()

	persistSecretAsk(rt, ws, "TAVILY_API_KEY", "tvly-workspace")
	path := paths.WorkspaceCredentialsFile(ws)
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(raw), "TAVILY_API_KEY=tvly-workspace") {
		t.Fatalf("file: %s", raw)
	}
	if _, err := os.Stat(paths.GlobalCredentialsFile()); !os.IsNotExist(err) {
		t.Fatalf("workspace secret should not hit global credentials: %v", err)
	}

	rt2 := runtime.New(doc)
	if err := seedWorkspaceSecrets(rt2, ws); err != nil {
		t.Fatal(err)
	}
	if rt2.Secrets.DeclPersist("TAVILY_API_KEY") != secret.PersistWorkspace {
		t.Fatal("persist")
	}
	got, err := rt2.Secrets.Get("TAVILY_API_KEY", "r")
	if err != nil || got != "tvly-workspace" {
		t.Fatalf("seeded: %q %v", got, err)
	}
	rt2.Secrets.ClearSession()
	got, err = rt2.Secrets.Get("TAVILY_API_KEY", "r")
	if err != nil || got != "tvly-workspace" {
		t.Fatalf("after clear: %q %v", got, err)
	}
}

func TestPersistSecretAskNoDiskForSession(t *testing.T) {
	tmp := t.TempDir()
	t.Setenv(paths.EnvConfigDir, tmp)
	doc := &config.Document{
		Secrets: []config.SecretDecl{{
			Name: "TMP_KEY", Source: "ask", Persist: "session",
		}},
	}
	rt := runtime.New(doc)
	rt.InitSecrets()
	persistSecretAsk(rt, "ws_x", "TMP_KEY", "nope")
	if _, err := os.Stat(paths.GlobalCredentialsFile()); !os.IsNotExist(err) {
		t.Fatal("session persist must not write global credentials")
	}
	if _, err := os.Stat(paths.WorkspaceCredentialsFile("ws_x")); !os.IsNotExist(err) {
		t.Fatal("session persist must not write workspace credentials")
	}
}

func TestPersistSecretAskEmptyWorkspaceNoGlobal(t *testing.T) {
	tmp := t.TempDir()
	t.Setenv(paths.EnvConfigDir, tmp)
	doc := &config.Document{
		Secrets: []config.SecretDecl{{
			Name: "TAVILY_API_KEY", Source: "ask", Persist: "workspace",
		}},
	}
	rt := runtime.New(doc)
	rt.InitSecrets()
	persistSecretAsk(rt, "", "TAVILY_API_KEY", "tvly")
	if _, err := os.Stat(paths.GlobalCredentialsFile()); !os.IsNotExist(err) {
		t.Fatal("empty workspaceID must not fall back to global")
	}
}

func TestLoadCredentialsSkipsWorkspacePersistNames(t *testing.T) {
	tmp := t.TempDir()
	t.Setenv(paths.EnvConfigDir, tmp)
	_ = os.Unsetenv("TAVILY_API_KEY")
	_ = os.Unsetenv("OPENROUTER_API_KEY")
	if err := saveCredential("TAVILY_API_KEY", "from-global-bug"); err != nil {
		t.Fatal(err)
	}
	if err := saveCredential("OPENROUTER_API_KEY", "or-key"); err != nil {
		t.Fatal(err)
	}
	skip := workspacePersistSecretNames(&config.Document{
		Secrets: []config.SecretDecl{{Name: "TAVILY_API_KEY", Persist: "workspace"}},
	})
	if err := loadCredentialsIntoEnvExcept(skip); err != nil {
		t.Fatal(err)
	}
	if os.Getenv("TAVILY_API_KEY") != "" {
		t.Fatal("workspace-declared secret must not load from global env file")
	}
	if os.Getenv("OPENROUTER_API_KEY") != "or-key" {
		t.Fatalf("provider key: %q", os.Getenv("OPENROUTER_API_KEY"))
	}
}
