package skill

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/kasra-sh/aizen-go/paths"
)

func TestBuiltinCatalogListed(t *testing.T) {
	tmp := t.TempDir()
	t.Setenv(paths.EnvConfigDir, filepath.Join(tmp, "cfg"))
	_ = paths.EnsureSessionDirs(tmp)

	packs, ids, err := LoadBound(tmp, nil, []string{BuiltinShell}, false)
	if err != nil {
		t.Fatal(err)
	}
	if packs[BuiltinShell] == nil || packs[BuiltinWrite] != nil {
		t.Fatalf("listed shell only: ids=%v packs=%v", ids, packs)
	}
	if !packs[BuiltinShell].Always || packs[BuiltinShell].AutoInvoke {
		t.Fatalf("shell flags: %+v", packs[BuiltinShell])
	}
	if len(packs[BuiltinShell].Tools) != 1 || packs[BuiltinShell].Tools[0] != "shell" {
		t.Fatalf("shell tools: %v", packs[BuiltinShell].Tools)
	}
}

func TestBuiltinCatalogUnlisted(t *testing.T) {
	tmp := t.TempDir()
	t.Setenv(paths.EnvConfigDir, filepath.Join(tmp, "cfg"))
	_ = paths.EnsureSessionDirs(tmp)

	packs, ids, err := LoadBound(tmp, nil, nil, false)
	if err != nil {
		t.Fatal(err)
	}
	if packs[BuiltinShell] != nil || packs[BuiltinWrite] != nil {
		t.Fatalf("unlisted builtins must stay out: ids=%v", ids)
	}
}

func TestBuiltinCatalogSelectAll(t *testing.T) {
	tmp := t.TempDir()
	t.Setenv(paths.EnvConfigDir, filepath.Join(tmp, "cfg"))
	_ = paths.EnsureSessionDirs(tmp)

	packs, ids, err := LoadBound(tmp, nil, nil, true)
	if err != nil {
		t.Fatal(err)
	}
	for _, id := range BuiltinIDs() {
		if packs[id] == nil {
			t.Fatalf("* missing %s in %v", id, ids)
		}
	}
}

func TestBuiltinWinsOverDisk(t *testing.T) {
	tmp := t.TempDir()
	t.Setenv(paths.EnvConfigDir, filepath.Join(tmp, "cfg"))
	_ = paths.EnsureSessionDirs(tmp)
	diskDir := filepath.Join(paths.WorkspaceSkills(tmp), BuiltinShell)
	_ = os.MkdirAll(diskDir, 0o755)
	_ = os.WriteFile(filepath.Join(diskDir, "SKILL.md"),
		[]byte("---\ndescription: Disk shell override\nalways: false\n---\n\nDISK BODY\n"), 0o644)

	packs, _, err := LoadBound(tmp, nil, nil, false)
	if err != nil {
		t.Fatal(err)
	}
	if packs[BuiltinShell] == nil || packs[BuiltinShell].Description != "Disk shell override" {
		t.Fatalf("unlisted disk pack should discover: %+v", packs[BuiltinShell])
	}

	packs, _, err = LoadBound(tmp, nil, []string{BuiltinShell}, false)
	if err != nil {
		t.Fatal(err)
	}
	want := Builtin(BuiltinShell)
	if packs[BuiltinShell].Description != want.Description || packs[BuiltinShell].Body != want.Body {
		t.Fatalf("listed builtin must win: got %+v", packs[BuiltinShell])
	}

	packs, _, err = LoadBound(tmp, nil, nil, true)
	if err != nil {
		t.Fatal(err)
	}
	if packs[BuiltinShell].Description != want.Description {
		t.Fatalf("* must replace disk: got %+v", packs[BuiltinShell])
	}
}

func TestCatalogAndBodiesNameTools(t *testing.T) {
	p := Builtin(BuiltinShell)
	packs := map[string]*Pack{BuiltinShell: p}
	cat := CatalogBlock(packs, []string{BuiltinShell})
	if !strings.Contains(cat, "Applies to tools: shell") {
		t.Fatalf("catalog missing tools: %q", cat)
	}
	if !strings.Contains(cat, "[manual]") {
		t.Fatalf("catalog missing manual: %q", cat)
	}
	body := BodiesBlock(packs, []string{BuiltinShell}, nil)
	if !strings.Contains(body, "Applies to tools: shell\n") {
		t.Fatalf("body missing tools line: %q", body)
	}
	if !strings.Contains(body, p.Body) {
		t.Fatalf("body missing skill text: %q", body)
	}
}

func TestLoadFileToolsFrontmatter(t *testing.T) {
	tmp := t.TempDir()
	dir := filepath.Join(tmp, "demo")
	_ = os.MkdirAll(dir, 0o755)
	path := filepath.Join(dir, "SKILL.md")
	_ = os.WriteFile(path, []byte("---\ndescription: Disk with tools\ntools:\n  - grep\n  - read\n---\n\nBody\n"), 0o644)
	p, err := LoadFile("demo", path)
	if err != nil {
		t.Fatal(err)
	}
	if len(p.Tools) != 2 || p.Tools[0] != "grep" || p.Tools[1] != "read" {
		t.Fatalf("tools: %v", p.Tools)
	}
}

func TestUnknownListedSkill(t *testing.T) {
	tmp := t.TempDir()
	t.Setenv(paths.EnvConfigDir, filepath.Join(tmp, "cfg"))
	_ = paths.EnsureSessionDirs(tmp)
	_, _, err := LoadBound(tmp, nil, []string{"no-such-skill"}, false)
	if err == nil || !strings.Contains(err.Error(), "unknown_skill") {
		t.Fatalf("want unknown_skill, got %v", err)
	}
}
