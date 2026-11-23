package runtime

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/kasra-sh/aizen-go/config"
	"github.com/kasra-sh/aizen-go/provider"
	"github.com/kasra-sh/aizen-go/session"
)

func TestCycleModelWraps(t *testing.T) {
	tmp := t.TempDir()
	wd := filepath.Join(tmp, "ws")
	_ = os.MkdirAll(wd, 0o755)

	doc := &config.Document{
		Single: &config.Agent{
			ID: "a", Instructions: "x",
			Model: config.ModelConfig{Provider: "openai", ID: "m1"},
		},
		Providers: map[string]config.ProviderConfig{
			"openai":     {BaseURL: "http://x"},
			"openrouter": {BaseURL: "http://y"},
		},
		Models: []config.ModelCatalogEntry{
			{Provider: "openai", ID: "m1"},
			{Provider: "openrouter", ID: "m2"},
			{Provider: "openai", ID: "m3"},
		},
	}
	rt := New(doc)
	rt.WorkDir = wd
	rt.RegisterProvider(provider.NewOpenAI("openai", "http://x", "K"))
	rt.RegisterProvider(provider.NewOpenAI("openrouter", "http://y", "K"))

	s, err := rt.Create("a")
	if err != nil {
		t.Fatal(err)
	}
	p, id, err := rt.CycleModel(s.ID)
	if err != nil || p != "openrouter" || id != "m2" {
		t.Fatalf("1st cycle: %s/%s %v", p, id, err)
	}
	p, id, err = rt.CycleModel(s.ID)
	if err != nil || p != "openai" || id != "m3" {
		t.Fatalf("2nd cycle: %s/%s %v", p, id, err)
	}
	p, id, err = rt.CycleModel(s.ID)
	if err != nil || p != "openai" || id != "m1" {
		t.Fatalf("wrap: %s/%s %v", p, id, err)
	}
}

func TestSetSessionModelAndProviderKey(t *testing.T) {
	tmp := t.TempDir()
	wd := filepath.Join(tmp, "ws")
	_ = os.MkdirAll(wd, 0o755)

	doc := &config.Document{
		Single: &config.Agent{
			ID: "a", Instructions: "x",
			Model: config.ModelConfig{Provider: "openai", ID: "m1"},
		},
		Providers: map[string]config.ProviderConfig{
			"openai":     {BaseURL: "http://x", APIKeyEnv: "TEST_OPENAI_KEY"},
			"openrouter": {BaseURL: "http://y", APIKeyEnv: "TEST_OR_KEY"},
		},
		Models: []config.ModelCatalogEntry{
			{Provider: "openai", ID: "m1"},
			{Provider: "openai", ID: "m3"},
			{Provider: "openrouter", ID: "m2"},
		},
	}
	rt := New(doc)
	rt.WorkDir = wd
	rt.RegisterProvider(provider.NewOpenAI("openai", "http://x", "TEST_OPENAI_KEY"))
	rt.RegisterProvider(provider.NewOpenAI("openrouter", "http://y", "TEST_OR_KEY"))

	s, err := rt.Create("a")
	if err != nil {
		t.Fatal(err)
	}
	p, id, err := rt.SetSessionModel(s.ID, "openai", "m3")
	if err != nil || p != "openai" || id != "m3" {
		t.Fatalf("set: %s/%s %v", p, id, err)
	}
	if _, _, err := rt.SetSessionModel(s.ID, "openai", "missing"); err == nil {
		t.Fatal("expected unknown model")
	}
	if _, _, err := rt.SetSessionModel(s.ID, "nope", "m1"); err == nil {
		t.Fatal("expected unknown provider")
	}
	cats := rt.CatalogModelsForProvider("openai")
	if len(cats) != 2 {
		t.Fatalf("catalog: %#v", cats)
	}
	mid, ok := rt.FirstCatalogModelForProvider("openrouter")
	if !ok || mid != "m2" {
		t.Fatalf("first: %q %v", mid, ok)
	}
	if rt.ProviderHasAPIKey("openai") {
		t.Fatal("expected no key yet")
	}
	if err := rt.SetProviderAPIKey("openai", "sk-test"); err != nil {
		t.Fatal(err)
	}
	if !rt.ProviderHasAPIKey("openai") {
		t.Fatal("expected key after set")
	}
	if os.Getenv("TEST_OPENAI_KEY") != "sk-test" {
		t.Fatalf("env: %q", os.Getenv("TEST_OPENAI_KEY"))
	}
	if rt.ProviderBaseURL("openrouter") != "http://y" {
		t.Fatalf("base: %q", rt.ProviderBaseURL("openrouter"))
	}
}

func TestApplyUsageAccumulates(t *testing.T) {
	rt := New(&config.Document{Single: &config.Agent{
		ID: "a", Instructions: "x", Model: config.ModelConfig{Provider: "mock", ID: "m"},
	}})
	s := session.New("ses1", "a")
	s.Provider = "mock"
	s.ModelID = "m"
	rt.mu.Lock()
	rt.sessions[s.ID] = s
	rt.mu.Unlock()

	rt.applyUsage(s, provider.Usage{InputTokens: 100, OutputTokens: 20, CostUSD: 0.01, CostKnown: true, ContextLimit: 200000})
	rt.applyUsage(s, provider.Usage{InputTokens: 50, OutputTokens: 5, CostUSD: 0.002, CostKnown: true})

	s.Lock()
	defer s.Unlock()
	if s.UsageInput != 150 || s.UsageOutput != 25 {
		t.Fatalf("totals in/out: %d %d", s.UsageInput, s.UsageOutput)
	}
	if !s.UsageCostKnown || s.UsageCostUSD < 0.011 || s.UsageCostUSD > 0.013 {
		t.Fatalf("cost: %v %v", s.UsageCostKnown, s.UsageCostUSD)
	}
	if s.LastInputTokens != 50 || s.LastContextLimit != 200000 {
		t.Fatalf("last: %d %d", s.LastInputTokens, s.LastContextLimit)
	}
}
