package runtime

import (
	"strings"
	"unicode"

	"github.com/kasra-sh/aizen-go/session"
	"github.com/kasra-sh/aizen-go/tool"
)

const toolSummaryMax = 240

// toolResultSummary builds optional short host-facing text from a tool result.
func toolResultSummary(res tool.Result) string {
	text := ""
	for _, p := range res.Content {
		if p.Type == "text" && p.Text != "" {
			text = p.Text
			break
		}
	}
	if text == "" && res.Code != "" {
		text = res.Code
	}
	return collapseToolText(text, toolSummaryMax)
}

func toolItemSummary(it session.Item) string {
	text := session.TextParts(it.Content)
	if text == "" && it.Code != "" {
		text = it.Code
	}
	return collapseToolText(text, toolSummaryMax)
}

func collapseToolText(s string, max int) string {
	s = strings.TrimSpace(s)
	if s == "" {
		return ""
	}
	var b strings.Builder
	space := false
	for _, r := range s {
		if unicode.IsSpace(r) {
			if !space && b.Len() > 0 {
				b.WriteByte(' ')
				space = true
			}
			continue
		}
		space = false
		b.WriteRune(r)
		if b.Len() >= max {
			return b.String() + "…"
		}
	}
	return strings.TrimSpace(b.String())
}

func argsOrEmpty(args map[string]any) map[string]any {
	if args == nil {
		return map[string]any{}
	}
	return args
}

func (r *Runtime) emitToolStarted(emitFn func(Event), sessionID string, c session.ContentPart, args map[string]any) {
	emitFn(NewEvent(EventToolStarted, sessionID, map[string]any{
		"toolCallId": c.ToolCallID,
		"name":       c.Name,
		"args":       argsOrEmpty(args),
	}))
}

func (r *Runtime) emitToolCompleted(emitFn func(Event), sessionID string, c session.ContentPart, isError bool, summary string) {
	data := map[string]any{
		"toolCallId": c.ToolCallID,
		"name":       c.Name,
		"isError":    isError,
	}
	if summary != "" {
		data["summary"] = summary
	}
	emitFn(NewEvent(EventToolCompleted, sessionID, data))
}

func (r *Runtime) emitToolLifecycle(emitFn func(Event), sessionID string, c session.ContentPart, args map[string]any, item session.Item) {
	r.emitToolStarted(emitFn, sessionID, c, args)
	r.emitToolCompleted(emitFn, sessionID, c, item.IsError, toolItemSummary(item))
}
