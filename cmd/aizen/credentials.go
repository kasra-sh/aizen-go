package main

import (
	"bufio"
	"os"
	"path/filepath"
	"strings"
	"sync"

	"github.com/kasra-sh/aizen-go/config"
	"github.com/kasra-sh/aizen-go/paths"
	"github.com/kasra-sh/aizen-go/runtime"
	"github.com/kasra-sh/aizen-go/secret"
)

var credMu sync.Mutex

// loadCredentialsIntoEnv reads {global}/credentials and Setenv for keys not already set.
func loadCredentialsIntoEnv() error {
	return loadCredFileIntoEnv(paths.GlobalCredentialsFile(), nil)
}

// loadCredentialsIntoEnvExcept skips names (e.g. persist:workspace secrets) so they
// cannot pollute every workdir via process env.
func loadCredentialsIntoEnvExcept(skip map[string]struct{}) error {
	return loadCredFileIntoEnv(paths.GlobalCredentialsFile(), skip)
}

func workspacePersistSecretNames(doc *config.Document) map[string]struct{} {
	out := map[string]struct{}{}
	if doc == nil {
		return out
	}
	for _, s := range doc.Secrets {
		if s.Persist == secret.PersistWorkspace && s.Name != "" {
			out[s.Name] = struct{}{}
		}
	}
	return out
}

func loadCredFileIntoEnv(path string, skip map[string]struct{}) error {
	f, err := os.Open(path)
	if err != nil {
		if os.IsNotExist(err) {
			return nil
		}
		return err
	}
	defer f.Close()
	sc := bufio.NewScanner(f)
	for sc.Scan() {
		line := strings.TrimSpace(sc.Text())
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		k, v, ok := strings.Cut(line, "=")
		if !ok {
			continue
		}
		k = strings.TrimSpace(k)
		v = strings.TrimSpace(v)
		if k == "" || v == "" {
			continue
		}
		if skip != nil {
			if _, ok := skip[k]; ok {
				continue
			}
		}
		if os.Getenv(k) != "" {
			continue
		}
		if err := os.Setenv(k, v); err != nil {
			return err
		}
	}
	return sc.Err()
}

func readCredFile(path string) (map[string]string, []string, error) {
	existing := map[string]string{}
	order := []string{}
	b, err := os.ReadFile(path)
	if err != nil {
		if os.IsNotExist(err) {
			return existing, order, nil
		}
		return nil, nil, err
	}
	for _, line := range strings.Split(string(b), "\n") {
		trim := strings.TrimSpace(line)
		if trim == "" || strings.HasPrefix(trim, "#") {
			continue
		}
		k, v, ok := strings.Cut(trim, "=")
		if !ok {
			continue
		}
		k = strings.TrimSpace(k)
		v = strings.TrimSpace(v)
		if k == "" {
			continue
		}
		if _, seen := existing[k]; !seen {
			order = append(order, k)
		}
		existing[k] = v
	}
	return existing, order, nil
}

func writeCredFile(path string, existing map[string]string, order []string) error {
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return err
	}
	var b strings.Builder
	b.WriteString("# aizen CLI credentials — do not commit\n")
	for _, k := range order {
		b.WriteString(k)
		b.WriteByte('=')
		b.WriteString(existing[k])
		b.WriteByte('\n')
	}
	return os.WriteFile(path, []byte(b.String()), 0o600)
}

// saveCredential upserts KEY=value in {global}/credentials (mode 0600).
// Used for provider API keys only.
func saveCredential(key, value string) error {
	return saveCredentialAt(paths.GlobalCredentialsFile(), key, value)
}

// saveWorkspaceCredential upserts KEY=value under the workspace credentials file.
// Requires a non-empty workspaceID (no global fallback).
func saveWorkspaceCredential(workspaceID, key, value string) error {
	if strings.TrimSpace(workspaceID) == "" {
		return nil
	}
	return saveCredentialAt(paths.WorkspaceCredentialsFile(workspaceID), key, value)
}

func saveCredentialAt(path, key, value string) error {
	key = strings.TrimSpace(key)
	value = strings.TrimSpace(value)
	if key == "" || value == "" {
		return nil
	}
	credMu.Lock()
	defer credMu.Unlock()

	existing, order, err := readCredFile(path)
	if err != nil {
		return err
	}
	if _, seen := existing[key]; !seen {
		order = append(order, key)
	}
	existing[key] = value
	return writeCredFile(path, existing, order)
}

// seedWorkspaceSecrets loads {global}/workspaces/{id}/credentials into the vault.
func seedWorkspaceSecrets(rt *runtime.Runtime, workspaceID string) error {
	if rt == nil || workspaceID == "" {
		return nil
	}
	rt.InitSecrets()
	if rt.Secrets == nil {
		return nil
	}
	path := paths.WorkspaceCredentialsFile(workspaceID)
	existing, _, err := readCredFile(path)
	if err != nil {
		return err
	}
	for k, v := range existing {
		if v == "" {
			continue
		}
		if rt.Secrets.DeclPersist(k) != secret.PersistWorkspace {
			continue
		}
		rt.Secrets.Provide(k, v)
	}
	return nil
}

// persistSecretAsk saves a prompted secret only when persist=workspace and workspaceID is set.
// session/process prompts stay in the in-memory vault only (no disk).
func persistSecretAsk(rt *runtime.Runtime, workspaceID, name, value string) {
	if rt == nil || rt.Secrets == nil {
		return
	}
	if rt.Secrets.DeclPersist(name) != secret.PersistWorkspace {
		return
	}
	if strings.TrimSpace(workspaceID) == "" {
		return
	}
	_ = saveWorkspaceCredential(workspaceID, name, value)
}
