package main

import "testing"

func TestFormatToolArgsDetail(t *testing.T) {
	got := formatToolArgsDetail(map[string]any{"path": "x"})
	if got != "path=x" {
		t.Fatalf("%q", got)
	}
	got = formatToolArgsDetail(map[string]any{
		"path":    "src/a.go",
		"command": "ls -la",
	})
	if got != "path=src/a.go command=ls -la" {
		t.Fatalf("%q", got)
	}
	got = formatToolArgsDetail(map[string]any{})
	if got != "" {
		t.Fatalf("%q", got)
	}
}

func TestFormatToolLines(t *testing.T) {
	if formatToolStartedLine("read", "path=a.go") != "▸ read path=a.go…" {
		t.Fatal(formatToolStartedLine("read", "path=a.go"))
	}
	if formatToolCompletedLine("read", "path=a.go", "ok body", false) != "▸ read path=a.go — ok body" {
		t.Fatal(formatToolCompletedLine("read", "path=a.go", "ok body", false))
	}
	if formatToolCompletedLine("shell", "command=ls", "denied", true) != "▸ shell command=ls failed — denied" {
		t.Fatal(formatToolCompletedLine("shell", "command=ls", "denied", true))
	}
	if formatToolCompletedLine("ping", "", "", false) != "▸ ping ok" {
		t.Fatal(formatToolCompletedLine("ping", "", "", false))
	}
}

func TestFormatDrainChrome(t *testing.T) {
	if formatDrainStatus("completed") != "done" {
		t.Fatal(formatDrainStatus("completed"))
	}
	if formatStopLine("completed") != "[stop]" {
		t.Fatal(formatStopLine("completed"))
	}
	if formatIdleStatus("completed") != "idle" {
		t.Fatal(formatIdleStatus("completed"))
	}
	if formatDrainStatus("error") != "done · error" {
		t.Fatal(formatDrainStatus("error"))
	}
}
