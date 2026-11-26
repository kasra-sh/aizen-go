package main

import (
	"fmt"
	"strings"
	"unicode"
)

var toolArgPrefer = []string{
	"path", "command", "pattern", "action", "agentId", "query", "id", "url", "name",
}

// formatToolArgsDetail builds a short one-line host display from tool args.
func formatToolArgsDetail(args map[string]any) string {
	if len(args) == 0 {
		return ""
	}
	seen := map[string]bool{}
	var parts []string
	for _, k := range toolArgPrefer {
		v, ok := args[k]
		if !ok || v == nil {
			continue
		}
		s := formatArgValue(v)
		if s == "" {
			continue
		}
		parts = append(parts, k+"="+s)
		seen[k] = true
		if len(parts) >= 3 {
			return strings.Join(parts, " ")
		}
	}
	for k, v := range args {
		if seen[k] || v == nil {
			continue
		}
		s := formatArgValue(v)
		if s == "" {
			continue
		}
		parts = append(parts, k+"="+s)
		if len(parts) >= 3 {
			break
		}
	}
	return strings.Join(parts, " ")
}

func formatArgValue(v any) string {
	switch t := v.(type) {
	case string:
		return truncateRunes(collapseSpaces(t), 80)
	case float64:
		if t == float64(int64(t)) {
			return fmt.Sprintf("%d", int64(t))
		}
		return fmt.Sprintf("%g", t)
	case bool:
		return fmt.Sprintf("%v", t)
	case []any:
		if len(t) == 0 {
			return "[]"
		}
		return fmt.Sprintf("[%d]", len(t))
	case map[string]any:
		return "{…}"
	default:
		return truncateRunes(collapseSpaces(fmt.Sprint(t)), 80)
	}
}

func collapseSpaces(s string) string {
	var b strings.Builder
	space := false
	for _, r := range strings.TrimSpace(s) {
		if unicode.IsSpace(r) {
			if !space && b.Len() > 0 {
				b.WriteByte(' ')
				space = true
			}
			continue
		}
		space = false
		b.WriteRune(r)
	}
	return b.String()
}

func truncateRunes(s string, max int) string {
	if max < 1 {
		return ""
	}
	n := 0
	for i := range s {
		if n == max {
			return s[:i] + "…"
		}
		n++
	}
	return s
}

func formatToolStartedLine(name, detail string) string {
	if detail == "" {
		return "▸ " + name + "…"
	}
	return "▸ " + name + " " + detail + "…"
}

func formatToolCompletedLine(name, detail, summary string, isErr bool) string {
	var b strings.Builder
	b.WriteString("▸ ")
	b.WriteString(name)
	if detail != "" {
		b.WriteByte(' ')
		b.WriteString(detail)
	}
	if isErr {
		b.WriteString(" failed")
	} else if summary == "" {
		b.WriteString(" ok")
	}
	if summary != "" {
		b.WriteString(" — ")
		b.WriteString(summary)
	}
	return b.String()
}

func formatDrainStatus(reason string) string {
	if reason == "" || reason == "completed" {
		return "done"
	}
	return "done · " + reason
}

func formatStopLine(reason string) string {
	if reason == "" || reason == "completed" {
		return "[stop]"
	}
	return "[stop: " + reason + "]"
}

func formatIdleStatus(reason string) string {
	if reason == "" || reason == "completed" {
		return "idle"
	}
	return "idle · stop " + reason
}

// coerceArgsMap normalizes event args into map[string]any.
func coerceArgsMap(v any) map[string]any {
	switch t := v.(type) {
	case map[string]any:
		return t
	case map[string]string:
		out := make(map[string]any, len(t))
		for k, val := range t {
			out[k] = val
		}
		return out
	default:
		return nil
	}
}
