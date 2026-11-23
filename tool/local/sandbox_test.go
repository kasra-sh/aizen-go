package local

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/kasra-sh/aizen-go/tool"
)

func TestBuildBwrapArgsWorkdirAndUsr(t *testing.T) {
	origLstat, origReadlink := lstat, readlink
	t.Cleanup(func() {
		lstat, readlink = origLstat, origReadlink
	})

	lstat = func(name string) (os.FileInfo, error) {
		switch name {
		case "/usr", "/lib", "/lib64", "/etc":
			return fakeInfo{name: name, mode: os.ModeDir}, nil
		case "/bin":
			return fakeInfo{name: name, mode: os.ModeSymlink}, nil
		case "/sbin":
			return nil, os.ErrNotExist
		default:
			return nil, os.ErrNotExist
		}
	}
	readlink = func(name string) (string, error) {
		if name == "/bin" {
			return "usr/bin", nil
		}
		return "", os.ErrNotExist
	}

	wd := "/tmp/aizen-ws"
	args := buildBwrapArgs(wd, "echo hi")

	if containsArgPair(args, "--unshare-net") {
		t.Fatal("must not unshare network")
	}
	if !containsArgSeq(args, "--bind", wd, wd) {
		t.Fatalf("expected --bind workdir: %v", args)
	}
	if !containsArgSeq(args, "--ro-bind", "/usr", "/usr") {
		t.Fatalf("expected --ro-bind /usr: %v", args)
	}
	if !containsArgSeq(args, "--symlink", "usr/bin", "/bin") {
		t.Fatalf("expected --symlink for /bin: %v", args)
	}
	if !containsArgSeq(args, "--chdir", wd) {
		t.Fatalf("expected --chdir workdir: %v", args)
	}
	if !containsArgSeq(args, "--", "bash", "-lc", "echo hi") {
		t.Fatalf("expected bash -lc command: %v", args)
	}
	if !containsArgSeq(args, "--die-with-parent") {
		t.Fatalf("expected --die-with-parent: %v", args)
	}
}

func TestShellSandboxUnavailableFailClosed(t *testing.T) {
	orig := lookPath
	t.Cleanup(func() { lookPath = orig })
	lookPath = func(file string) (string, error) {
		if file == "bwrap" {
			return "", errors.New("not found")
		}
		return orig(file)
	}

	wd := t.TempDir()
	reg := tool.NewRegistry()
	if err := Register(reg, Options{WorkDir: wd}); err != nil {
		t.Fatal(err)
	}
	entry, ok := reg.Get("shell")
	if !ok {
		t.Fatal("shell not registered")
	}

	ctx := WithSandboxEnabled(context.Background(), true)
	res, err := entry.Run(ctx, "shell", map[string]any{"command": "echo should-not-run"})
	if err != nil {
		t.Fatal(err)
	}
	if !res.IsError {
		t.Fatal("expected error when bwrap missing")
	}
	if res.Code != "sandbox_unavailable" {
		t.Fatalf("code=%q", res.Code)
	}
	text := toolResultText(res)
	if !strings.Contains(text, "bwrap") {
		t.Fatalf("message=%q", text)
	}
}

func TestShellSandboxLiveIsolation(t *testing.T) {
	if _, err := lookPath("bwrap"); err != nil {
		t.Skip("bwrap not installed")
	}

	wd := t.TempDir()
	inside := filepath.Join(wd, "inside.txt")
	if err := os.WriteFile(inside, []byte("inside-ok"), 0o644); err != nil {
		t.Fatal(err)
	}
	outsideDir := t.TempDir()
	outside := filepath.Join(outsideDir, "hidden.txt")
	const outsidePayload = "outside-payload-xyz"
	if err := os.WriteFile(outside, []byte(outsidePayload), 0o644); err != nil {
		t.Fatal(err)
	}

	reg := tool.NewRegistry()
	if err := Register(reg, Options{WorkDir: wd}); err != nil {
		t.Fatal(err)
	}
	entry, ok := reg.Get("shell")
	if !ok {
		t.Fatal("shell not registered")
	}
	ctx := WithSandboxEnabled(context.Background(), true)

	res, err := entry.Run(ctx, "shell", map[string]any{"command": "cat inside.txt"})
	if err != nil {
		t.Fatal(err)
	}
	if res.IsError {
		t.Fatalf("inside read failed: %s", toolResultText(res))
	}
	if !strings.Contains(toolResultText(res), "inside-ok") {
		t.Fatalf("inside output=%q", toolResultText(res))
	}

	res, err = entry.Run(ctx, "shell", map[string]any{"command": "cat " + outside})
	if err != nil {
		t.Fatal(err)
	}
	out := toolResultText(res)
	if strings.Contains(out, outsidePayload) {
		t.Fatalf("outside file was readable: %q", out)
	}
	if !res.IsError {
		t.Fatalf("expected outside read to fail, got success: %q", out)
	}
}

type fakeInfo struct {
	name string
	mode os.FileMode
}

func (f fakeInfo) Name() string       { return f.name }
func (f fakeInfo) Size() int64        { return 0 }
func (f fakeInfo) Mode() os.FileMode  { return f.mode }
func (f fakeInfo) ModTime() time.Time { return time.Time{} }
func (f fakeInfo) IsDir() bool        { return f.mode.IsDir() }
func (f fakeInfo) Sys() any           { return nil }

func containsArgPair(args []string, flag string) bool {
	for _, a := range args {
		if a == flag {
			return true
		}
	}
	return false
}

func containsArgSeq(args []string, seq ...string) bool {
	if len(seq) == 0 {
		return true
	}
	for i := 0; i+len(seq) <= len(args); i++ {
		match := true
		for j := range seq {
			if args[i+j] != seq[j] {
				match = false
				break
			}
		}
		if match {
			return true
		}
	}
	return false
}

func toolResultText(res tool.Result) string {
	var b strings.Builder
	for _, p := range res.Content {
		if p.Type == "text" {
			b.WriteString(p.Text)
		}
	}
	return b.String()
}
