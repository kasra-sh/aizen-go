package main

import (
	"strings"

	"github.com/kasra-sh/aizen-go/config"
)

const modelPickerVisible = 10

// filterModelIDs returns catalog model ids whose id contains filter (case-insensitive).
func filterModelIDs(entries []config.ModelCatalogEntry, filter string) []string {
	filter = strings.ToLower(strings.TrimSpace(filter))
	var out []string
	for _, e := range entries {
		id := e.ID
		if filter == "" || strings.Contains(strings.ToLower(id), filter) {
			out = append(out, id)
		}
	}
	return out
}

// filterProviderIDs filters provider ids by substring.
func filterProviderIDs(ids []string, filter string) []string {
	filter = strings.ToLower(strings.TrimSpace(filter))
	if filter == "" {
		return append([]string(nil), ids...)
	}
	var out []string
	for _, id := range ids {
		if strings.Contains(strings.ToLower(id), filter) {
			out = append(out, id)
		}
	}
	return out
}

// clampPickerCursor keeps cursor in [0, len-1] or -1 if empty.
func clampPickerCursor(cursor, n int) int {
	if n <= 0 {
		return -1
	}
	if cursor < 0 {
		return 0
	}
	if cursor >= n {
		return n - 1
	}
	return cursor
}

// pickerWindow returns the slice window and relative highlight index for a scrollable list.
func pickerWindow(items []string, cursor, maxVisible int) (window []string, rel int, start int) {
	n := len(items)
	if n == 0 || maxVisible <= 0 {
		return nil, -1, 0
	}
	cursor = clampPickerCursor(cursor, n)
	if n <= maxVisible {
		return items, cursor, 0
	}
	start = cursor - maxVisible/2
	if start < 0 {
		start = 0
	}
	if start+maxVisible > n {
		start = n - maxVisible
	}
	end := start + maxVisible
	return items[start:end], cursor - start, start
}
