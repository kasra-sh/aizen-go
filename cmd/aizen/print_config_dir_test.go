package main

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func TestPrintConfigDirAbsolute(t *testing.T) {
	modRoot, err := filepath.Abs("../..")
	if err != nil {
		t.Fatal(err)
	}
	// package dir is cmd/aizen → module root is ../..
	if filepath.Base(modRoot) != "aizen-go" {
		modRoot, err = filepath.Abs("..")
		if err != nil {
			t.Fatal(err)
		}
	}
	rel := "rel-aizen-cfg"
	cmd := exec.Command("go", "run", "./cmd/aizen", "-print-config-dir")
	cmd.Dir = modRoot
	cmd.Env = append(os.Environ(), "AIZEN_CONFIG_DIR="+rel)
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("%v\n%s", err, out)
	}
	got := strings.TrimSpace(string(out))
	want, err := filepath.Abs(filepath.Join(modRoot, rel))
	if err != nil {
		t.Fatal(err)
	}
	if got != want {
		t.Fatalf("got %q want %q", got, want)
	}
}
