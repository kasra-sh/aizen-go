package main

import (
	"encoding/json"
	"strings"

	"github.com/kasra-sh/aizen-go/session"
	"github.com/kasra-sh/aizen-go/store"
)

const promptHistoryKey = "cli.prompt_history"

const promptHistoryMax = 200

// pushPromptHistory appends a successful prompt; skips empty and immediate duplicates.
func pushPromptHistory(hist []string, text string) []string {
	text = strings.TrimSpace(text)
	if text == "" {
		return hist
	}
	if n := len(hist); n > 0 && hist[n-1] == text {
		return hist
	}
	hist = append(hist, text)
	if len(hist) > promptHistoryMax {
		hist = append([]string(nil), hist[len(hist)-promptHistoryMax:]...)
	}
	return hist
}

func encodePromptHistory(hist []string) string {
	if len(hist) == 0 {
		return "[]"
	}
	b, err := json.Marshal(hist)
	if err != nil {
		return "[]"
	}
	return string(b)
}

func decodePromptHistory(raw string) []string {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return nil
	}
	var hist []string
	if err := json.Unmarshal([]byte(raw), &hist); err != nil {
		return nil
	}
	return hist
}

// loadPromptHistory reads cli.prompt_history (workspace, else global) and promotes to workspace.
func loadPromptHistory(st store.Store, workspaceID string) []string {
	if st == nil || workspaceID == "" {
		return nil
	}
	v, ok, err := st.ResolveKey(workspaceID, promptHistoryKey)
	if err != nil || !ok {
		return nil
	}
	hist := decodePromptHistory(v)
	_ = st.SetWorkspaceKey(workspaceID, promptHistoryKey, encodePromptHistory(hist))
	return hist
}

func savePromptHistory(st store.Store, workspaceID string, hist []string) {
	if st == nil || workspaceID == "" {
		return
	}
	_ = st.SetWorkspaceKey(workspaceID, promptHistoryKey, encodePromptHistory(hist))
}

func failedStop(reason string) bool {
	switch {
	case reason == session.StopError, reason == session.StopAborted:
		return true
	case strings.HasPrefix(reason, "error:"):
		return true
	default:
		return false
	}
}

const (
	arrowPass        = "pass"
	arrowScrollUp    = "scrollUp"
	arrowScrollDown  = "scrollDown"
	arrowHistoryUp   = "historyUp"
	arrowHistoryDown = "historyDown"
)

// edgeArrowAction decides bare/alt arrow handling for the composer + conversation.
// Bare up/down at edges scroll the conversation (wheel often arrives as arrows);
// interior lines pass through to the textarea. Alt+up/down always browse history.
func edgeArrowAction(key string, line, lineCount int) string {
	switch key {
	case "alt+up":
		return arrowHistoryUp
	case "alt+down":
		return arrowHistoryDown
	case "up":
		if line <= 0 {
			return arrowScrollUp
		}
		return arrowPass
	case "down":
		if lineCount <= 1 || line >= lineCount-1 {
			return arrowScrollDown
		}
		return arrowPass
	default:
		return arrowPass
	}
}

// historyStep applies up (-1) or down (+1) over hist.
// idx -1 means "not browsing" (draft). Returns new idx, text to show, and draft
// (unchanged unless entering browse from draft).
func historyStep(hist []string, idx int, draft, current string, delta int) (newIdx int, text string, newDraft string) {
	newDraft = draft
	if len(hist) == 0 {
		return -1, current, draft
	}
	if idx < 0 {
		if delta >= 0 {
			return -1, current, draft
		}
		newDraft = current
		newIdx = len(hist) - 1
		return newIdx, hist[newIdx], newDraft
	}
	newIdx = idx + delta
	if newIdx < 0 {
		newIdx = 0
		return newIdx, hist[0], newDraft
	}
	if newIdx >= len(hist) {
		return -1, newDraft, newDraft
	}
	return newIdx, hist[newIdx], newDraft
}
