package config

import (
	"strings"
	"testing"
)

func TestRejectUnknownField(t *testing.T) {
	_, err := ParseJSON([]byte(`{
		"id": "a",
		"instructions": "x",
		"model": {"provider": "mock", "id": "m"},
		"notARealField": true
	}`))
	if err == nil || !strings.Contains(err.Error(), "unknown field") {
		t.Fatalf("got %v", err)
	}
}

func TestRejectInvalidDefaultMode(t *testing.T) {
	_, err := ParseJSON([]byte(`{
		"id": "a",
		"instructions": "x",
		"model": {"provider": "mock", "id": "m"},
		"defaultMode": "nope"
	}`))
	if err == nil || !strings.Contains(err.Error(), "defaultMode") {
		t.Fatalf("got %v", err)
	}
}

func TestRejectDuplicateTools(t *testing.T) {
	_, err := ParseJSON([]byte(`{
		"id": "a",
		"instructions": "x",
		"model": {"provider": "mock", "id": "m"},
		"tools": ["read", "read"]
	}`))
	if err == nil || !strings.Contains(err.Error(), "duplicate") {
		t.Fatalf("got %v", err)
	}
}

func TestAcceptWorkspacePersist(t *testing.T) {
	doc, err := ParseJSON([]byte(`{
		"id": "a",
		"instructions": "x",
		"model": {"provider": "mock", "id": "m"},
		"secrets": [{"name": "TAVILY_API_KEY", "persist": "workspace"}]
	}`))
	if err != nil {
		t.Fatal(err)
	}
	if len(doc.Secrets) != 1 || doc.Secrets[0].Persist != "workspace" {
		t.Fatalf("%#v", doc.Secrets)
	}
}
