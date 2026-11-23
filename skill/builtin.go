package skill

import "sort"

// Builtin catalog ids (v1).
const (
	BuiltinShell = "shell"
	BuiltinWrite = "write"
)

// Builtin returns a copy of a predefined skill pack, or nil if id is unknown.
func Builtin(id string) *Pack {
	p, ok := builtinCatalog[id]
	if !ok {
		return nil
	}
	cp := *p
	if len(p.Tools) > 0 {
		cp.Tools = append([]string(nil), p.Tools...)
	}
	return &cp
}

// BuiltinIDs returns sorted predefined skill ids.
func BuiltinIDs() []string {
	ids := make([]string, 0, len(builtinCatalog))
	for id := range builtinCatalog {
		ids = append(ids, id)
	}
	sort.Strings(ids)
	return ids
}

var builtinCatalog = map[string]*Pack{
	BuiltinShell: {
		ID:          BuiltinShell,
		Name:        BuiltinShell,
		Description: "One command per shell call, with stderr left visible. Stop when a status check has answered.",
		Always:      true,
		AutoInvoke:  false,
		Tools:       []string{"shell"},
		Body: `A status recheck ("again", "check again") repeats the check that answered last time and stops when that result answers the question.
One shell call is one command. A single pipeline that is one filter is fine (rfkill list bluetooth). Do not join unrelated probes with ; or &&.
Leave stderr visible on a probe whose failure is the result. If a command prints nothing, report that and check command -v before inspecting the device.
On a yes/no status question, state the unknown in one clause. Package-install and sudo steps wait until the user asks how to fix it.`,
		Path: "builtin:shell",
	},
	BuiltinWrite: {
		ID:          BuiltinWrite,
		Name:        BuiltinWrite,
		Description: "When writing a session log, record real tool arguments and keep summaries separate.",
		Always:      true,
		AutoInvoke:  false,
		Tools:       []string{"write"},
		Body: `When writing a session log, record each tool call's real arguments and the tool result.
Put summaries and suggestions in a clearly marked section, separate from the event log.`,
		Path: "builtin:write",
	},
}
