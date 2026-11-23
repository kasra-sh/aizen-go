package main

import (
	"testing"

	"github.com/kasra-sh/aizen-go/config"
)

func TestFilterModelIDs(t *testing.T) {
	entries := []config.ModelCatalogEntry{
		{Provider: "openai", ID: "gpt-4o"},
		{Provider: "openai", ID: "gpt-4o-mini"},
		{Provider: "openai", ID: "o1-preview"},
	}
	got := filterModelIDs(entries, "4o")
	if len(got) != 2 || got[0] != "gpt-4o" {
		t.Fatalf("%#v", got)
	}
	got = filterModelIDs(entries, "O1")
	if len(got) != 1 || got[0] != "o1-preview" {
		t.Fatalf("%#v", got)
	}
}

func TestClampAndWindow(t *testing.T) {
	if clampPickerCursor(5, 0) != -1 {
		t.Fatal("empty")
	}
	if clampPickerCursor(-1, 3) != 0 || clampPickerCursor(9, 3) != 2 {
		t.Fatal("clamp")
	}
	items := []string{"a", "b", "c", "d", "e"}
	w, rel, start := pickerWindow(items, 3, 3)
	if len(w) != 3 || rel < 0 || start < 0 || w[rel] != "d" {
		t.Fatalf("window %#v rel=%d start=%d", w, rel, start)
	}
}

func TestFilterProviderIDs(t *testing.T) {
	got := filterProviderIDs([]string{"openai", "openrouter", "anthropic"}, "open")
	if len(got) != 2 {
		t.Fatalf("%#v", got)
	}
}
