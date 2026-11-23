// Package store provides pluggable session and key-value persistence.
package store

import (
	"crypto/rand"
	"encoding/hex"
	"errors"
	"strings"
	"time"

	"github.com/kasra-sh/aizen-go/permission"
	"github.com/kasra-sh/aizen-go/session"
)

// ErrNotFound is returned when a session or key is missing.
var ErrNotFound = errors.New("store: not found")

// Store persists durable sessions and host keys.
type Store interface {
	SaveSession(Snapshot) error
	LoadSession(id string) (Snapshot, error)
	ListSessions(workspaceID string) ([]Meta, error) // top-level, newest first
	SetGlobal(key, value string) error
	SetWorkspaceKey(workspaceID, key, value string) error
	ResolveKey(workspaceID, key string) (string, bool, error) // workspace, else global
}

// Meta is a list entry for a top-level session.
type Meta struct {
	ID          string    `json:"id"`
	WorkspaceID string    `json:"workspaceId"`
	WorkDir     string    `json:"workdir,omitempty"`
	Title       string    `json:"title,omitempty"`
	ParentID    string    `json:"parentId,omitempty"`
	UpdatedAt   time.Time `json:"updatedAt"`
}

// Snapshot is durable session state (no secrets, no live channels).
type Snapshot struct {
	ID          string `json:"id"`
	WorkspaceID string `json:"workspaceId"`
	WorkDir     string `json:"workdir,omitempty"`
	Title       string `json:"title,omitempty"`
	ActiveAgent string `json:"activeAgent,omitempty"`
	ModelID     string `json:"modelId,omitempty"`
	Provider    string `json:"provider,omitempty"`
	Mode        string `json:"mode,omitempty"`
	ParentID    string `json:"parentId,omitempty"`
	Depth       int    `json:"depth,omitempty"`

	Transcript []session.Item     `json:"transcript,omitempty"`
	Overlays   []permission.Rule  `json:"overlays,omitempty"`
	ModeRules  []permission.Rule  `json:"modeRules,omitempty"`
	BoundSkills []string          `json:"boundSkills,omitempty"`
	ActiveSkills map[string]bool  `json:"activeSkills,omitempty"`

	PlanMarkdown  string               `json:"planMarkdown,omitempty"`
	PlanTodos     []session.PlanTodo   `json:"planTodos,omitempty"`
	Plans         []session.StoredPlan `json:"plans,omitempty"`
	CurrentPlanID string               `json:"currentPlanId,omitempty"`

	CompactionSummary string `json:"compactionSummary,omitempty"`
	CompactionThrough int    `json:"compactionThrough,omitempty"`

	UsageInput       int                `json:"usageInput,omitempty"`
	UsageOutput      int                `json:"usageOutput,omitempty"`
	UsageCostUSD     float64            `json:"usageCostUsd,omitempty"`
	UsageCostKnown   bool               `json:"usageCostKnown,omitempty"`
	LastInputTokens  int                `json:"lastInputTokens,omitempty"`
	LastContextLimit int                `json:"lastContextLimit,omitempty"`
	ContextLimits    map[string]int     `json:"contextLimits,omitempty"`
	LastStopReason   string             `json:"lastStopReason,omitempty"`
	CreatedAt        time.Time          `json:"createdAt,omitempty"`
	UpdatedAt        time.Time          `json:"updatedAt,omitempty"`
}

// NewSessionID returns ses_ + 16 random hex chars.
func NewSessionID() (string, error) {
	var b [8]byte
	if _, err := rand.Read(b[:]); err != nil {
		return "", err
	}
	return "ses_" + hex.EncodeToString(b[:]), nil
}

// TitleFromUserText derives a title from the first line of user text.
func TitleFromUserText(text string) string {
	text = strings.TrimSpace(text)
	if text == "" {
		return ""
	}
	if i := strings.IndexByte(text, '\n'); i >= 0 {
		text = strings.TrimSpace(text[:i])
	}
	const max = 80
	runes := []rune(text)
	if len(runes) > max {
		return string(runes[:max]) + "…"
	}
	return text
}

// FromSession builds a snapshot from a live session (caller should hold lock or be sole owner).
func FromSession(s *session.Session) Snapshot {
	active := map[string]bool{}
	for k, v := range s.ActiveSkills {
		active[k] = v
	}
	limits := map[string]int{}
	for k, v := range s.ContextLimits {
		limits[k] = v
	}
	tr := make([]session.Item, len(s.Transcript))
	copy(tr, s.Transcript)
	overlays := append([]permission.Rule(nil), s.Overlays...)
	modeRules := append([]permission.Rule(nil), s.ModeRules...)
	bound := append([]string(nil), s.BoundSkills...)
	todos := append([]session.PlanTodo(nil), s.PlanTodos...)
	plans := append([]session.StoredPlan(nil), s.Plans...)
	now := time.Now().UTC()
	return Snapshot{
		ID:                s.ID,
		WorkspaceID:       s.WorkspaceID,
		WorkDir:           s.WorkDir,
		Title:             s.Title,
		ActiveAgent:       s.ActiveAgent,
		ModelID:           s.ModelID,
		Provider:          s.Provider,
		Mode:              s.Mode,
		ParentID:          s.ParentID,
		Depth:             s.Depth,
		Transcript:        tr,
		Overlays:          overlays,
		ModeRules:         modeRules,
		BoundSkills:       bound,
		ActiveSkills:      active,
		PlanMarkdown:      s.PlanMarkdown,
		PlanTodos:         todos,
		Plans:             plans,
		CurrentPlanID:     s.CurrentPlanID,
		CompactionSummary: s.CompactionSummary,
		CompactionThrough: s.CompactionThrough,
		UsageInput:        s.UsageInput,
		UsageOutput:       s.UsageOutput,
		UsageCostUSD:      s.UsageCostUSD,
		UsageCostKnown:    s.UsageCostKnown,
		LastInputTokens:   s.LastInputTokens,
		LastContextLimit:  s.LastContextLimit,
		ContextLimits:     limits,
		LastStopReason:    s.LastStopReason,
		CreatedAt:         s.CreatedAt,
		UpdatedAt:         now,
	}
}

// ApplyToSession copies durable fields onto a live session (new ask channels already set).
func ApplyToSession(snap Snapshot, s *session.Session) {
	s.ID = snap.ID
	s.WorkspaceID = snap.WorkspaceID
	s.WorkDir = snap.WorkDir
	s.Title = snap.Title
	s.ActiveAgent = snap.ActiveAgent
	s.ModelID = snap.ModelID
	s.Provider = snap.Provider
	s.Mode = snap.Mode
	s.ParentID = snap.ParentID
	s.Depth = snap.Depth
	s.Transcript = append([]session.Item(nil), snap.Transcript...)
	s.Overlays = append([]permission.Rule(nil), snap.Overlays...)
	s.ModeRules = append([]permission.Rule(nil), snap.ModeRules...)
	s.BoundSkills = append([]string(nil), snap.BoundSkills...)
	s.ActiveSkills = map[string]bool{}
	for k, v := range snap.ActiveSkills {
		s.ActiveSkills[k] = v
	}
	s.PlanMarkdown = snap.PlanMarkdown
	s.PlanTodos = append([]session.PlanTodo(nil), snap.PlanTodos...)
	s.Plans = append([]session.StoredPlan(nil), snap.Plans...)
	s.CurrentPlanID = snap.CurrentPlanID
	s.CompactionSummary = snap.CompactionSummary
	s.CompactionThrough = snap.CompactionThrough
	s.UsageInput = snap.UsageInput
	s.UsageOutput = snap.UsageOutput
	s.UsageCostUSD = snap.UsageCostUSD
	s.UsageCostKnown = snap.UsageCostKnown
	s.LastInputTokens = snap.LastInputTokens
	s.LastContextLimit = snap.LastContextLimit
	s.ContextLimits = map[string]int{}
	for k, v := range snap.ContextLimits {
		s.ContextLimits[k] = v
	}
	s.LastStopReason = snap.LastStopReason
	if !snap.CreatedAt.IsZero() {
		s.CreatedAt = snap.CreatedAt
	}
}

func metaFromSnapshot(snap Snapshot) Meta {
	return Meta{
		ID:          snap.ID,
		WorkspaceID: snap.WorkspaceID,
		WorkDir:     snap.WorkDir,
		Title:       snap.Title,
		ParentID:    snap.ParentID,
		UpdatedAt:   snap.UpdatedAt,
	}
}

// isTopLevel reports whether a session has no parent (empty / missing parent id).
func isTopLevel(parentID string) bool {
	return parentID == ""
}
