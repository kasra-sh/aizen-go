package config

import (
	"fmt"
	"regexp"

	"github.com/kasra-sh/aizen-go/zerr"
)

var agentIDPattern = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9_-]*$`)

// Document-level keys allowed on multi-agent docs.
var multiDocKeys = map[string]bool{
	"version": true, "agents": true, "models": true, "modelProfiles": true,
	"runtime": true, "skillsDirs": true, "secrets": true, "mcp": true, "providers": true,
}

// Single-agent keys (agentBody + deferred document fields + secrets/mcp).
var singleDocKeys = map[string]bool{
	"id": true, "name": true, "instructions": true, "model": true,
	"tools": true, "subagents": true, "handoffs": true, "permissions": true,
	"maxSteps": true, "toolParallelism": true, "toolTimeoutMs": true,
	"askTimeoutMs": true, "askTimeoutDecision": true, "retries": true,
	"maxSubagentDepth": true, "hooks": true, "sandbox": true, "stream": true,
	"compactionMode": true, "defaultMode": true, "skills": true, "skillsDirs": true,
	// Deferred / host extensions kept for this cut:
	"providers": true, "models": true, "modelProfiles": true, "runtime": true,
	"secrets": true, "mcp": true,
}

var agentBodyKeys = map[string]bool{
	"id": true, "name": true, "instructions": true, "model": true,
	"tools": true, "subagents": true, "handoffs": true, "permissions": true,
	"maxSteps": true, "toolParallelism": true, "toolTimeoutMs": true,
	"askTimeoutMs": true, "askTimeoutDecision": true, "retries": true,
	"maxSubagentDepth": true, "hooks": true, "sandbox": true, "stream": true,
	"compactionMode": true, "defaultMode": true, "skills": true, "skillsDirs": true,
}

func validateShape(probe map[string]any, multi bool) error {
	if multi {
		if err := rejectUnknownKeys(probe, multiDocKeys, ""); err != nil {
			return err
		}
		if agents, ok := probe["agents"].(map[string]any); ok {
			for id, raw := range agents {
				am, ok := raw.(map[string]any)
				if !ok {
					return zerr.New(zerr.CodeInvalidConfig, "agents."+id+" must be an object", false)
				}
				if err := rejectUnknownKeys(am, agentBodyKeys, "agents."+id); err != nil {
					return err
				}
				if id != "" && !agentIDPattern.MatchString(id) {
					return zerr.New(zerr.CodeInvalidConfig, "invalid agent id: "+id, false)
				}
			}
		}
	} else {
		if err := rejectUnknownKeys(probe, singleDocKeys, ""); err != nil {
			return err
		}
	}
	return nil
}

func rejectUnknownKeys(m map[string]any, allowed map[string]bool, prefix string) error {
	for k := range m {
		if !allowed[k] {
			path := k
			if prefix != "" {
				path = prefix + "." + k
			}
			return zerr.New(zerr.CodeInvalidConfig, "unknown field: "+path, false)
		}
	}
	return nil
}

func uniqueStrings(label string, vals []string) error {
	seen := map[string]bool{}
	for _, v := range vals {
		if seen[v] {
			return zerr.New(zerr.CodeInvalidConfig, "duplicate "+label+": "+v, false)
		}
		seen[v] = true
	}
	return nil
}

func validateRetriesConfig(r *RetriesConfig, path string) error {
	if r == nil {
		return nil
	}
	switch r.Classifier {
	case "", RetryClassifierCodes, RetryClassifierProvider:
	default:
		return zerr.New(zerr.CodeInvalidConfig, path+".classifier must be codes|provider", false)
	}
	return nil
}

func validateAgentEnums(a *Agent) error {
	if a.ID != "" && !agentIDPattern.MatchString(a.ID) {
		return zerr.New(zerr.CodeInvalidConfig, "invalid agent id: "+a.ID, false)
	}
	switch a.ToolParallelism {
	case "", "sequential", "parallel":
	default:
		return zerr.New(zerr.CodeInvalidConfig, "invalid toolParallelism: "+a.ToolParallelism, false)
	}
	switch a.DefaultMode {
	case "", "ask", "plan", "agent":
	default:
		return zerr.New(zerr.CodeInvalidConfig, "invalid defaultMode: "+a.DefaultMode, false)
	}
	switch a.AskTimeoutDecision {
	case "", "reject":
	default:
		return zerr.New(zerr.CodeInvalidConfig, "invalid askTimeoutDecision: "+a.AskTimeoutDecision, false)
	}
	if err := validateRetriesConfig(a.Retries, "retries"); err != nil {
		return err
	}
	if err := uniqueStrings("tool", a.ToolNames()); err != nil {
		return err
	}
	if err := uniqueStrings("skill", a.SkillNames()); err != nil {
		return err
	}
	if err := uniqueStrings("subagent", a.Subagents); err != nil {
		return err
	}
	if err := uniqueStrings("handoff", a.Handoffs); err != nil {
		return err
	}
	if err := uniqueStrings("skillsDirs", a.SkillsDirs); err != nil {
		return err
	}
	return nil
}

func validateCatalogAndProfiles(d *Document) error {
	for _, m := range d.Models {
		switch m.Class {
		case "", "fast", "balanced", "reasoning":
		default:
			return zerr.New(zerr.CodeInvalidConfig, "invalid model class: "+m.Class, false)
		}
		switch m.SizeClass {
		case "", "small", "medium", "large":
		default:
			return zerr.New(zerr.CodeInvalidConfig, "invalid model sizeClass: "+m.SizeClass, false)
		}
	}
	for i, prof := range d.ModelProfiles {
		if prof.Policy.MaxSteps != nil && *prof.Policy.MaxSteps < 1 {
			return zerr.New(zerr.CodeInvalidConfig,
				fmt.Sprintf("modelProfiles[%d].policy.maxSteps must be >= 1", i), false)
		}
		switch prof.Policy.ToolParallelism {
		case "", "sequential", "parallel":
		default:
			return zerr.New(zerr.CodeInvalidConfig,
				fmt.Sprintf("modelProfiles[%d].policy.toolParallelism invalid", i), false)
		}
		switch prof.Policy.AskTimeoutDecision {
		case "", "reject":
		default:
			return zerr.New(zerr.CodeInvalidConfig,
				fmt.Sprintf("modelProfiles[%d].policy.askTimeoutDecision invalid", i), false)
		}
		if err := validateCompactionMode(prof.Policy.CompactionMode); err != nil {
			return err
		}
		if err := validateRetriesConfig(prof.Policy.Retries, fmt.Sprintf("modelProfiles[%d].policy.retries", i)); err != nil {
			return err
		}
	}
	if d.Runtime != nil {
		switch d.Runtime.AskTimeoutDecision {
		case "", "reject":
		default:
			return zerr.New(zerr.CodeInvalidConfig, "invalid runtime.askTimeoutDecision", false)
		}
		if err := validateRetriesConfig(d.Runtime.Retries, "runtime.retries"); err != nil {
			return err
		}
	}
	if err := uniqueStrings("skillsDirs", d.SkillsDirs); err != nil {
		return err
	}
	return nil
}
