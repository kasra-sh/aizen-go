package runtime

import (
	"fmt"
	"os"
	"sort"
	"strings"

	"github.com/kasra-sh/aizen-go/config"
	"github.com/kasra-sh/aizen-go/provider"
	"github.com/kasra-sh/aizen-go/session"
)

// resolveSessionPolicy merges policy using the session's active provider/model id.
func (r *Runtime) resolveSessionPolicy(s *session.Session, agent *config.Agent) config.ResolvedPolicy {
	a := *agent
	s.Lock()
	if s.Provider != "" {
		a.Model.Provider = s.Provider
	}
	if s.ModelID != "" {
		a.Model.ID = s.ModelID
	}
	s.Unlock()
	return config.ResolvePolicy(r.Doc, &a)
}

// CycleModel advances the session to the next catalog model whose provider is registered.
// Wraps to the first entry. Returns the new provider and model id.
func (r *Runtime) CycleModel(sessionID string) (provName, modelID string, err error) {
	s, ok := r.GetSession(sessionID)
	if !ok {
		return "", "", NewError(CodeInternal, "session not found", false)
	}
	catalog := r.Doc.Models
	if len(catalog) == 0 {
		// Fall back to current only.
		s.Lock()
		defer s.Unlock()
		return s.Provider, s.ModelID, NewError(CodeUnknownModel, "no models catalog to cycle", false)
	}

	// Build list of reachable entries.
	type entry struct{ p, id string }
	var reachable []entry
	for _, m := range catalog {
		if _, ok := r.Providers[m.Provider]; ok {
			reachable = append(reachable, entry{m.Provider, m.ID})
		}
	}
	if len(reachable) == 0 {
		return "", "", NewError(CodeUnknownModel, "no catalog models with registered providers", false)
	}

	s.Lock()
	curP, curID := s.Provider, s.ModelID
	s.Unlock()

	idx := 0
	for i, e := range reachable {
		if e.p == curP && e.id == curID {
			idx = (i + 1) % len(reachable)
			break
		}
	}
	// If current not in list, start at 0 (idx already 0).
	next := reachable[idx]
	s.Lock()
	s.Provider = next.p
	s.ModelID = next.id
	key := next.p + "/" + next.id
	if s.ContextLimits != nil {
		if lim, ok := s.ContextLimits[key]; ok {
			s.LastContextLimit = lim
		}
	}
	s.Unlock()
	r.persistSession(s)

	// Do not emit here: CycleModel is often called from Bubble Tea Update;
	// a synchronous OnEvent→p.Send would deadlock. Hosts update UI from the return value.
	return next.p, next.id, nil
}

// applyUsage accumulates provider usage onto the session and emits EventUsage.
func (r *Runtime) applyUsage(s *session.Session, u provider.Usage) {
	s.Lock()
	s.UsageInput += u.InputTokens
	s.UsageOutput += u.OutputTokens
	if u.CostKnown {
		s.UsageCostUSD += u.CostUSD
		s.UsageCostKnown = true
	}
	if u.InputTokens > 0 {
		s.LastInputTokens = u.InputTokens
	}
	key := s.Provider + "/" + s.ModelID
	if u.ContextLimit > 0 {
		if s.ContextLimits == nil {
			s.ContextLimits = map[string]int{}
		}
		s.ContextLimits[key] = u.ContextLimit
		s.LastContextLimit = u.ContextLimit
	} else if s.ContextLimits != nil {
		if lim, ok := s.ContextLimits[key]; ok {
			s.LastContextLimit = lim
		}
	}
	snap := map[string]any{
		"inputTokens":      s.UsageInput,
		"outputTokens":     s.UsageOutput,
		"costUSD":          s.UsageCostUSD,
		"costKnown":        s.UsageCostKnown,
		"lastInputTokens":  s.LastInputTokens,
		"lastContextLimit": s.LastContextLimit,
		"provider":         s.Provider,
		"model":            s.ModelID,
		"stepInput":        u.InputTokens,
		"stepOutput":       u.OutputTokens,
	}
	s.Unlock()
	r.emit(NewEvent(EventUsage, s.ID, snap))
}

// ActiveModelLabel returns provider/id for display.
func ActiveModelLabel(providerName, modelID string) string {
	if providerName == "" {
		return modelID
	}
	return fmt.Sprintf("%s/%s", providerName, modelID)
}

// CatalogModelsForProvider returns catalog entries for a registered provider.
func (r *Runtime) CatalogModelsForProvider(providerID string) []config.ModelCatalogEntry {
	if r.Doc == nil || providerID == "" {
		return nil
	}
	if _, ok := r.Providers[providerID]; !ok {
		return nil
	}
	var out []config.ModelCatalogEntry
	for _, m := range r.Doc.Models {
		if m.Provider == providerID {
			out = append(out, m)
		}
	}
	return out
}

// ProviderIDs returns registered provider ids (sorted by document map iteration then extras).
func (r *Runtime) ProviderIDs() []string {
	seen := map[string]bool{}
	var out []string
	if r.Doc != nil {
		for id := range r.Doc.Providers {
			if _, ok := r.Providers[id]; ok {
				out = append(out, id)
				seen[id] = true
			}
		}
	}
	for id := range r.Providers {
		if !seen[id] {
			out = append(out, id)
		}
	}
	sort.Strings(out)
	return out
}

// SetSessionModel sets the session to a catalog model (provider must be registered).
// Does not emit events (call from Bubble Tea Update; update UI from the return value).
func (r *Runtime) SetSessionModel(sessionID, providerID, modelID string) (provName, id string, err error) {
	s, ok := r.GetSession(sessionID)
	if !ok {
		return "", "", NewError(CodeInternal, "session not found", false)
	}
	providerID = strings.TrimSpace(providerID)
	modelID = strings.TrimSpace(modelID)
	if providerID == "" || modelID == "" {
		return "", "", NewError(CodeUnknownModel, "provider and model id required", false)
	}
	if _, ok := r.Providers[providerID]; !ok {
		return "", "", NewError(CodeUnknownModel, "provider not registered: "+providerID, false)
	}
	found := false
	if r.Doc != nil {
		for _, m := range r.Doc.Models {
			if m.Provider == providerID && m.ID == modelID {
				found = true
				break
			}
		}
	}
	if !found {
		return "", "", NewError(CodeUnknownModel, "model not in catalog: "+providerID+"/"+modelID, false)
	}
	s.Lock()
	s.Provider = providerID
	s.ModelID = modelID
	key := providerID + "/" + modelID
	if s.ContextLimits != nil {
		if lim, ok := s.ContextLimits[key]; ok {
			s.LastContextLimit = lim
		}
	}
	s.Unlock()
	r.persistSession(s)
	return providerID, modelID, nil
}

// FirstCatalogModelForProvider returns the first catalog model for provider, or empty.
func (r *Runtime) FirstCatalogModelForProvider(providerID string) (modelID string, ok bool) {
	for _, m := range r.CatalogModelsForProvider(providerID) {
		return m.ID, true
	}
	return "", false
}

// ProviderHasAPIKey reports whether the registered OpenAI-compatible provider has a key.
func (r *Runtime) ProviderHasAPIKey(providerID string) bool {
	p, ok := r.Providers[providerID]
	if !ok {
		return false
	}
	o, ok := p.(*provider.OpenAI)
	if !ok {
		return false
	}
	if o.APIKey != "" {
		return true
	}
	return os.Getenv(o.APIKeyEnv) != ""
}

// ProviderBaseURL returns the base URL for an OpenAI-compatible provider, or "".
func (r *Runtime) ProviderBaseURL(providerID string) string {
	p, ok := r.Providers[providerID]
	if !ok {
		return ""
	}
	o, ok := p.(*provider.OpenAI)
	if !ok {
		return ""
	}
	return o.BaseURL
}

// ProviderAPIKeyEnv returns the env var name for the provider key.
func (r *Runtime) ProviderAPIKeyEnv(providerID string) string {
	if r.Doc != nil {
		if pc, ok := r.Doc.Providers[providerID]; ok && pc.APIKeyEnv != "" {
			return pc.APIKeyEnv
		}
	}
	p, ok := r.Providers[providerID]
	if !ok {
		return ""
	}
	o, ok := p.(*provider.OpenAI)
	if !ok {
		return ""
	}
	return o.APIKeyEnv
}

// SetProviderAPIKey updates the registered OpenAI provider's literal key and env.
func (r *Runtime) SetProviderAPIKey(providerID, apiKey string) error {
	providerID = strings.TrimSpace(providerID)
	apiKey = strings.TrimSpace(apiKey)
	if providerID == "" {
		return NewError(CodeInternal, "provider id required", false)
	}
	if apiKey == "" {
		return NewError(CodeInternal, "empty API key", false)
	}
	p, ok := r.Providers[providerID]
	if !ok {
		return NewError(CodeUnknownModel, "provider not registered: "+providerID, false)
	}
	o, ok := p.(*provider.OpenAI)
	if !ok {
		return NewError(CodeInternal, "provider does not support API key update: "+providerID, false)
	}
	o.WithAPIKey(apiKey)
	env := o.APIKeyEnv
	if r.Doc != nil {
		if pc, ok := r.Doc.Providers[providerID]; ok && pc.APIKeyEnv != "" {
			env = pc.APIKeyEnv
		}
	}
	if env != "" {
		_ = os.Setenv(env, apiKey)
	}
	return nil
}
