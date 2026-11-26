package paths

import (
	"crypto/rand"
	"encoding/hex"
	"errors"
	"os"
	"path/filepath"
	"strings"
)

const (
	EnvConfigDir = "AIZEN_CONFIG_DIR"
	DMZName      = ".aizen"
	// ContextBudgetBytes caps AGENTS.md and the combined local-rules injection.
	ContextBudgetBytes = 64 * 1024
	WorkspaceIDFileName = "workspace_id"
)

// WorkspaceDMZ returns {workdir}/.aizen.
func WorkspaceDMZ(workdir string) string {
	return filepath.Join(workdir, DMZName)
}

// WorkspaceSkills returns {workdir}/.aizen/skills.
func WorkspaceSkills(workdir string) string {
	return filepath.Join(WorkspaceDMZ(workdir), "skills")
}

// WorkspaceSpecs returns {workdir}/.aizen/specs.
func WorkspaceSpecs(workdir string) string {
	return filepath.Join(WorkspaceDMZ(workdir), "specs")
}

// WorkspaceUploads returns {workdir}/.aizen/uploads.
func WorkspaceUploads(workdir string) string {
	return filepath.Join(WorkspaceDMZ(workdir), "uploads")
}

// UploadDir returns {workdir}/.aizen/uploads/{attachmentId}.
func UploadDir(workdir, attachmentID string) string {
	return filepath.Join(WorkspaceUploads(workdir), attachmentID)
}

// WorkspaceRules returns {workdir}/.aizen/rules.
func WorkspaceRules(workdir string) string {
	return filepath.Join(WorkspaceDMZ(workdir), "rules")
}

// WorkspaceIDFile returns {workdir}/.aizen/workspace_id.
func WorkspaceIDFile(workdir string) string {
	return filepath.Join(WorkspaceDMZ(workdir), WorkspaceIDFileName)
}

// GlobalDB returns {global}/aizen.db.
func GlobalDB() string {
	return filepath.Join(GlobalConfigDir(), "aizen.db")
}

// NewWorkspaceID returns ws_ + 16 random hex bytes.
func NewWorkspaceID() (string, error) {
	var b [8]byte
	if _, err := rand.Read(b[:]); err != nil {
		return "", err
	}
	return "ws_" + hex.EncodeToString(b[:]), nil
}

// EnsureWorkspaceID creates .aizen/workspace_id if missing/empty and returns the id.
// Existing non-empty ids are left unchanged. Create uses O_EXCL so concurrent
// processes do not mint two ids; the loser reads the winner's file.
func EnsureWorkspaceID(workdir string) (string, error) {
	dmz := WorkspaceDMZ(workdir)
	if err := os.MkdirAll(dmz, 0o755); err != nil {
		return "", err
	}
	path := WorkspaceIDFile(workdir)
	if id, ok := readWorkspaceID(path); ok {
		return id, nil
	}
	id, err := NewWorkspaceID()
	if err != nil {
		return "", err
	}
	f, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o644)
	if err != nil {
		if errors.Is(err, os.ErrExist) {
			if id2, ok := readWorkspaceID(path); ok {
				return id2, nil
			}
			return "", errors.New("workspace_id exists but is empty")
		}
		return "", err
	}
	_, werr := f.WriteString(id + "\n")
	cerr := f.Close()
	if werr != nil {
		return "", werr
	}
	if cerr != nil {
		return "", cerr
	}
	return id, nil
}

func readWorkspaceID(path string) (string, bool) {
	b, err := os.ReadFile(path)
	if err != nil {
		return "", false
	}
	id := strings.TrimSpace(string(b))
	if id == "" {
		return "", false
	}
	return id, true
}

// AgentsSkills returns {workdir}/.agents/skills.
func AgentsSkills(workdir string) string {
	return filepath.Join(workdir, ".agents", "skills")
}

// CursorSkills returns {workdir}/.cursor/skills.
func CursorSkills(workdir string) string {
	return filepath.Join(workdir, ".cursor", "skills")
}

// CursorRules returns {workdir}/.cursor/rules.
func CursorRules(workdir string) string {
	return filepath.Join(workdir, ".cursor", "rules")
}

// AgentsMDCandidates returns AGENTS.md paths in load order.
func AgentsMDCandidates(workdir string) []string {
	return []string{
		filepath.Join(workdir, "AGENTS.md"),
		filepath.Join(WorkspaceDMZ(workdir), "AGENTS.md"),
	}
}

// AutoSkillRoots returns workdir skill roots scanned for auto-discovery (before skillsDirs/global).
func AutoSkillRoots(workdir string) []string {
	return []string{
		WorkspaceSkills(workdir),
		AgentsSkills(workdir),
		CursorSkills(workdir),
	}
}

// RuleRoots returns directories that may contain local rules.
func RuleRoots(workdir string) []string {
	return []string{
		WorkspaceRules(workdir),
		CursorRules(workdir),
	}
}

// GlobalConfigDir resolves the user-level aizen config root.
// Any non-empty AIZEN_CONFIG_DIR is accepted; relative paths resolve against the process cwd.
// The returned path is absolute when Abs succeeds.
func GlobalConfigDir() string {
	var root string
	if v := os.Getenv(EnvConfigDir); v != "" {
		root = filepath.Clean(v)
	} else if xdg := os.Getenv("XDG_CONFIG_HOME"); xdg != "" {
		root = filepath.Join(xdg, "aizen")
	} else {
		home, err := os.UserHomeDir()
		if err != nil || home == "" {
			root = filepath.Join(".", ".config", "aizen")
		} else {
			root = filepath.Join(home, ".config", "aizen")
		}
	}
	if abs, err := filepath.Abs(root); err == nil {
		return abs
	}
	return root
}

// GlobalPlans returns {global}/plans.
func GlobalPlans() string {
	return filepath.Join(GlobalConfigDir(), "plans")
}

// GlobalSkills returns {global}/skills.
func GlobalSkills() string {
	return filepath.Join(GlobalConfigDir(), "skills")
}

// GlobalCredentialsFile returns {global}/credentials (CLI-saved global keys; host-only).
func GlobalCredentialsFile() string {
	return filepath.Join(GlobalConfigDir(), "credentials")
}

// WorkspaceCredentialsFile returns {global}/workspaces/{workspaceID}/credentials.
func WorkspaceCredentialsFile(workspaceID string) string {
	return filepath.Join(GlobalConfigDir(), "workspaces", workspaceID, "credentials")
}

// PlanFile returns {global}/plans/{sessionID}.plan.md.
func PlanFile(sessionID string) string {
	return filepath.Join(GlobalPlans(), sessionID+".plan.md")
}

// EnsureSessionDirs creates DMZ + global plans/skills trees and workspace_id.
func EnsureSessionDirs(workdir string) error {
	for _, d := range []string{
		WorkspaceSkills(workdir),
		WorkspaceSpecs(workdir),
		WorkspaceUploads(workdir),
		GlobalPlans(),
		GlobalSkills(),
	} {
		if err := os.MkdirAll(d, 0o755); err != nil {
			return err
		}
	}
	_, err := EnsureWorkspaceID(workdir)
	return err
}

// WritePlan writes plan markdown to the global plans dir (overwrite).
func WritePlan(sessionID, body string) error {
	if body == "" {
		return nil
	}
	if err := os.MkdirAll(GlobalPlans(), 0o755); err != nil {
		return err
	}
	return os.WriteFile(PlanFile(sessionID), []byte(body), 0o644)
}
