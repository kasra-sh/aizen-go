package local

import (
	"context"
	"os"
	"os/exec"
)

type sandboxCtxKey struct{}

// lookPath is exec.LookPath; tests may stub it.
var lookPath = exec.LookPath

// lstat is os.Lstat; tests may stub it.
var lstat = os.Lstat

// readlink is os.Readlink; tests may stub it.
var readlink = os.Readlink

// WithSandboxEnabled marks whether the shell tool should run under bwrap.
func WithSandboxEnabled(ctx context.Context, enabled bool) context.Context {
	return context.WithValue(ctx, sandboxCtxKey{}, enabled)
}

// SandboxEnabled reports whether the shell tool should run under bwrap.
func SandboxEnabled(ctx context.Context) bool {
	v, _ := ctx.Value(sandboxCtxKey{}).(bool)
	return v
}

// buildBwrapArgs returns argv after the bwrap binary for a sandboxed shell command.
// Network stays shared (no --unshare-net). Only workdir is writable; runtime paths are read-only.
func buildBwrapArgs(workdir, command string) []string {
	args := []string{
		"--die-with-parent",
		"--proc", "/proc",
		"--dev", "/dev",
		"--tmpfs", "/tmp",
	}
	for _, p := range []string{"/usr", "/lib", "/lib64", "/etc"} {
		if pathExists(p) {
			args = append(args, "--ro-bind", p, p)
		}
	}
	for _, p := range []string{"/bin", "/sbin"} {
		if target, ok := symlinkTarget(p); ok {
			args = append(args, "--symlink", target, p)
			continue
		}
		if pathExists(p) {
			args = append(args, "--ro-bind", p, p)
		}
	}
	args = append(args,
		"--bind", workdir, workdir,
		"--chdir", workdir,
		"--",
		"bash", "-lc", command,
	)
	return args
}

func pathExists(p string) bool {
	_, err := lstat(p)
	return err == nil
}

func symlinkTarget(p string) (string, bool) {
	info, err := lstat(p)
	if err != nil || info.Mode()&os.ModeSymlink == 0 {
		return "", false
	}
	target, err := readlink(p)
	if err != nil {
		return "", false
	}
	return target, true
}
