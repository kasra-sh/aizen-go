package conformance

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/kasra-sh/aizen-go/config"
	"github.com/kasra-sh/aizen-go/hook"
	"github.com/kasra-sh/aizen-go/provider"
	"github.com/kasra-sh/aizen-go/runtime"
	"github.com/kasra-sh/aizen-go/session"
	"github.com/kasra-sh/aizen-go/tool"
)

// Vector is a conformance test vector.
type Vector struct {
	ID       string   `json:"id"`
	Title    string   `json:"title"`
	Specs    []string `json:"specs"`
	Fixtures Fixtures `json:"fixtures"`
	Actions  []Action `json:"actions"`
	Expect   Expect   `json:"expect"`
}

type Fixtures struct {
	Agent                json.RawMessage                   `json:"agent"`
	Document             json.RawMessage                   `json:"document"`
	SessionAgentID       string                            `json:"sessionAgentId"`
	Tools                []MockTool                        `json:"tools"`
	Hooks                map[string]string                 `json:"hooks"` // name → behavior: "ok" | "fail"
	ProviderScript       []provider.ScriptEntry            `json:"providerScript"`
	ChildProviderScripts map[string][]provider.ScriptEntry `json:"childProviderScripts"`
	AskDecisions         []string                          `json:"askDecisions"`
	AskAutoTimeout       bool                              `json:"askAutoTimeout"`
	Skills               map[string]SkillFixture           `json:"skills"`
	SeedTranscript       []session.Item                    `json:"seedTranscript"`
}

type SkillFixture struct {
	Frontmatter map[string]any `json:"frontmatter"`
	Body        string         `json:"body"`
}

type MockTool struct {
	Name        string         `json:"name"`
	Description string         `json:"description"`
	InputSchema map[string]any `json:"inputSchema"`
	Permission  struct {
		Action       string `json:"action"`
		ResourceFrom string `json:"resourceFrom"`
	} `json:"permission"`
	Script []struct {
		WhenArgs map[string]any `json:"whenArgs"`
		Result   struct {
			IsError bool `json:"isError"`
			Content []struct {
				Type string `json:"type"`
				Text string `json:"text"`
			} `json:"content"`
		} `json:"result"`
	} `json:"script"`
}

type Action struct {
	Op            string   `json:"op"`
	Text          string   `json:"text"`
	Mode          string   `json:"mode"`
	Ms            int      `json:"ms"`
	Filename      string   `json:"filename"`
	MimeType      string   `json:"mimeType"`
	Content       string   `json:"content"`
	AttachmentIDs []string `json:"attachmentIds"`
	AttachmentRef string   `json:"attachmentRef"` // bind uploaded id into named slot for later submit
}

type Expect struct {
	DrainReason     string   `json:"drainReason"`
	TranscriptTypes []string `json:"transcriptTypes"`
	Events          []string `json:"events"`
	EventsExact     bool     `json:"eventsExact"`
	ActiveAgentID   string   `json:"activeAgentId"`
	Mode            string   `json:"mode"`
	HookOrder       []string `json:"hookOrder"`
	ToolResults     []struct {
		ToolCallID   string `json:"toolCallId"`
		IsError      *bool  `json:"isError"`
		TextContains string `json:"textContains"`
	} `json:"toolResults"`
	ProviderCalls []struct {
		AgentID              string `json:"agentId"`
		InstructionsContains string `json:"instructionsContains"`
	} `json:"providerCalls"`
	Transcript []struct {
		Type string `json:"type"`
		Role string `json:"role"`
	} `json:"transcript"`
	UserPartsContain []struct {
		Type         string `json:"type"`
		HasAttachment bool  `json:"hasAttachment"`
	} `json:"userPartsContain"`
	PlanTodosCount *int `json:"planTodosCount"`
}

// Dir returns the specs/conformance directory.
func Dir() (string, error) {
	candidates := []string{
		filepath.Join("..", "specs", "conformance"),
		filepath.Join("..", "..", "specs", "conformance"),
	}
	wd, _ := os.Getwd()
	for _, c := range candidates {
		p := filepath.Clean(filepath.Join(wd, c))
		if st, err := os.Stat(p); err == nil && st.IsDir() {
			return p, nil
		}
	}
	p := filepath.Join(wd, "..", "specs", "conformance")
	if st, err := os.Stat(p); err == nil && st.IsDir() {
		return p, nil
	}
	return "", fmt.Errorf("conformance dir not found from %s", wd)
}

// LoadAll loads all vector JSON files.
func LoadAll() ([]Vector, error) {
	dir, err := Dir()
	if err != nil {
		return nil, err
	}
	entries, err := os.ReadDir(dir)
	if err != nil {
		return nil, err
	}
	var out []Vector
	for _, e := range entries {
		if e.IsDir() || !strings.HasSuffix(e.Name(), ".json") {
			continue
		}
		b, err := os.ReadFile(filepath.Join(dir, e.Name()))
		if err != nil {
			return nil, err
		}
		var v Vector
		if err := json.Unmarshal(b, &v); err != nil {
			return nil, fmt.Errorf("%s: %w", e.Name(), err)
		}
		out = append(out, v)
	}
	return out, nil
}

// RunVector executes one vector.
func RunVector(t *testing.T, v Vector) {
	t.Helper()

	tmp := t.TempDir()
	cfgDir := filepath.Join(tmp, "cfg")
	wd := filepath.Join(tmp, "ws")
	_ = os.MkdirAll(cfgDir, 0o755)
	_ = os.MkdirAll(wd, 0o755)
	t.Setenv("AIZEN_CONFIG_DIR", cfgDir)

	if err := writeSkillFixtures(wd, v.Fixtures.Skills); err != nil {
		t.Fatalf("skills: %v", err)
	}

	doc, agentID, err := loadDoc(v)
	if err != nil {
		t.Fatalf("config: %v", err)
	}

	rt := runtime.New(doc)
	rt.WorkDir = wd
	rt.ConfigDir = cfgDir

	mock := provider.NewMock(normalizeScript(v.Fixtures.ProviderScript))
	if len(v.Fixtures.ChildProviderScripts) > 0 {
		children := map[string][]provider.ScriptEntry{}
		for k, script := range v.Fixtures.ChildProviderScripts {
			children[k] = normalizeScript(script)
		}
		mock.SetChildScripts(children)
	}
	rt.RegisterProvider(mock)

	for _, mt := range v.Fixtures.Tools {
		registerMockTool(rt, mt)
	}

	var hookOrder []string
	var hookMu sync.Mutex
	registerFixtureHooks(rt, v.Fixtures.Hooks, &hookOrder, &hookMu)

	var askMu sync.Mutex
	askIdx := 0
	decisions := append([]string{}, v.Fixtures.AskDecisions...)
	rt.Ask = func(sessionID, action, resource, toolCallID string) session.AskDecision {
		if v.Fixtures.AskAutoTimeout {
			time.Sleep(time.Hour) // wait for ask timeout
			return session.AskReject
		}
		askMu.Lock()
		defer askMu.Unlock()
		if askIdx >= len(decisions) {
			return session.AskReject
		}
		d := session.AskDecision(decisions[askIdx])
		askIdx++
		return d
	}

	sess, err := rt.Create(agentID)
	if err != nil {
		t.Fatalf("create: %v", err)
	}

	if len(v.Fixtures.SeedTranscript) > 0 {
		sess.Lock()
		for _, it := range v.Fixtures.SeedTranscript {
			if it.Type == "" {
				it.Type = session.ItemMessage
			}
			if it.CreatedAt.IsZero() {
				it.CreatedAt = time.Now().UTC()
			}
			sess.AppendItem(it)
		}
		sess.Unlock()
	}

	ctx := context.Background()
	var lastReason string
	attachmentSlots := map[string]string{}
	var asyncWG sync.WaitGroup
	var asyncErr error
	var asyncMu sync.Mutex

	for _, a := range v.Actions {
		switch a.Op {
		case "submit":
			in := session.UserInput{Text: a.Text, AttachmentIDs: resolveAttachmentIDs(a, attachmentSlots)}
			lastReason, err = rt.Submit(ctx, sess.ID, in)
			if err != nil {
				t.Fatalf("submit: %v", err)
			}
		case "submitAsync":
			asyncWG.Add(1)
			in := session.UserInput{Text: a.Text, AttachmentIDs: resolveAttachmentIDs(a, attachmentSlots)}
			go func() {
				defer asyncWG.Done()
				reason, e := rt.Submit(ctx, sess.ID, in)
				asyncMu.Lock()
				lastReason = reason
				if e != nil {
					asyncErr = e
				}
				asyncMu.Unlock()
			}()
		case "steer":
			lastReason, err = rt.Steer(ctx, sess.ID, session.UserInput{Text: a.Text})
			if err != nil {
				t.Fatalf("steer: %v", err)
			}
		case "awaitDrain":
			asyncWG.Wait()
			asyncMu.Lock()
			e := asyncErr
			asyncMu.Unlock()
			if e != nil {
				t.Fatalf("submitAsync: %v", e)
			}
		case "sleep":
			ms := a.Ms
			if ms <= 0 {
				ms = 50
			}
			time.Sleep(time.Duration(ms) * time.Millisecond)
		case "setMode":
			if err := rt.SetMode(ctx, sess.ID, a.Mode); err != nil {
				t.Fatalf("setMode: %v", err)
			}
		case "upload":
			mime := a.MimeType
			if mime == "" {
				mime = "text/plain"
			}
			name := a.Filename
			if name == "" {
				name = "file.txt"
			}
			meta, err := rt.Upload(sess.ID, name, mime, bytes.NewReader([]byte(a.Content)))
			if err != nil {
				t.Fatalf("upload: %v", err)
			}
			ref := a.AttachmentRef
			if ref == "" {
				ref = "att"
			}
			attachmentSlots[ref] = meta.ID
		default:
			t.Fatalf("unknown op %s", a.Op)
		}
	}
	asyncWG.Wait()

	if v.Expect.DrainReason != "" && lastReason != v.Expect.DrainReason {
		t.Fatalf("drainReason: got %q want %q", lastReason, v.Expect.DrainReason)
	}

	hist := sess.History()
	if len(v.Expect.TranscriptTypes) > 0 {
		got := make([]string, len(hist))
		for i, it := range hist {
			got[i] = it.Type
		}
		if !equalStrings(got, v.Expect.TranscriptTypes) {
			t.Fatalf("transcriptTypes: got %v want %v", got, v.Expect.TranscriptTypes)
		}
	}
	if len(v.Expect.Transcript) > 0 {
		if len(hist) != len(v.Expect.Transcript) {
			t.Fatalf("transcript len: got %d want %d", len(hist), len(v.Expect.Transcript))
		}
		for i, exp := range v.Expect.Transcript {
			if hist[i].Type != exp.Type {
				t.Fatalf("transcript[%d].type: got %q want %q", i, hist[i].Type, exp.Type)
			}
			if exp.Role != "" && hist[i].Role != exp.Role {
				t.Fatalf("transcript[%d].role: got %q want %q", i, hist[i].Role, exp.Role)
			}
		}
	}

	events := rt.Events()
	if len(v.Expect.Events) > 0 {
		types := make([]string, len(events))
		for i, e := range events {
			types[i] = e.Type
		}
		if v.Expect.EventsExact {
			if !equalStrings(types, v.Expect.Events) {
				t.Fatalf("events exact: got %v want %v", types, v.Expect.Events)
			}
		} else if !isSubsequence(types, v.Expect.Events) {
			t.Fatalf("events subsequence missing: got %v want subsequence %v", types, v.Expect.Events)
		}
	}

	if v.Expect.ActiveAgentID != "" && sess.ActiveAgent != v.Expect.ActiveAgentID {
		t.Fatalf("activeAgentId: got %q want %q", sess.ActiveAgent, v.Expect.ActiveAgentID)
	}
	if v.Expect.Mode != "" && sess.Mode != v.Expect.Mode {
		t.Fatalf("mode: got %q want %q", sess.Mode, v.Expect.Mode)
	}
	if len(v.Expect.HookOrder) > 0 {
		hookMu.Lock()
		got := append([]string{}, hookOrder...)
		hookMu.Unlock()
		if !equalStrings(got, v.Expect.HookOrder) {
			t.Fatalf("hookOrder: got %v want %v", got, v.Expect.HookOrder)
		}
	}
	if v.Expect.PlanTodosCount != nil {
		sess.Lock()
		n := len(sess.PlanTodos)
		sess.Unlock()
		if n != *v.Expect.PlanTodosCount {
			t.Fatalf("planTodosCount: got %d want %d", n, *v.Expect.PlanTodosCount)
		}
	}

	for _, tr := range v.Expect.ToolResults {
		found := false
		for _, it := range hist {
			if it.Type != session.ItemToolResult || it.ToolCallID != tr.ToolCallID {
				continue
			}
			found = true
			if tr.IsError != nil && it.IsError != *tr.IsError {
				t.Fatalf("toolResult %s isError: got %v want %v", tr.ToolCallID, it.IsError, *tr.IsError)
			}
			if tr.TextContains != "" && !strings.Contains(session.TextParts(it.Content), tr.TextContains) {
				t.Fatalf("toolResult %s text: %q missing %q", tr.ToolCallID, session.TextParts(it.Content), tr.TextContains)
			}
		}
		if !found {
			t.Fatalf("toolResult %s not found", tr.ToolCallID)
		}
	}

	if len(v.Expect.ProviderCalls) > 0 {
		if len(mock.Calls) < len(v.Expect.ProviderCalls) {
			t.Fatalf("providerCalls: got %d want >= %d", len(mock.Calls), len(v.Expect.ProviderCalls))
		}
		for i, exp := range v.Expect.ProviderCalls {
			call := mock.Calls[i]
			if exp.AgentID != "" && call.AgentID != exp.AgentID {
				t.Fatalf("providerCalls[%d].agentId: got %q want %q", i, call.AgentID, exp.AgentID)
			}
			if exp.InstructionsContains != "" && !strings.Contains(call.Instructions, exp.InstructionsContains) {
				t.Fatalf("providerCalls[%d].instructions missing %q in %q", i, exp.InstructionsContains, call.Instructions)
			}
		}
	}

	if len(v.Expect.UserPartsContain) > 0 {
		var user *session.Item
		for i := range hist {
			if hist[i].Type == session.ItemMessage && hist[i].Role == session.RoleUser {
				user = &hist[i]
				break
			}
		}
		if user == nil {
			t.Fatal("userPartsContain: no user message")
		}
		for _, exp := range v.Expect.UserPartsContain {
			found := false
			for _, p := range user.Content {
				if p.Type != exp.Type {
					continue
				}
				if exp.HasAttachment && p.AttachmentID == "" {
					continue
				}
				found = true
				break
			}
			if !found {
				t.Fatalf("userPartsContain: missing part type=%s hasAttachment=%v in %#v", exp.Type, exp.HasAttachment, user.Content)
			}
		}
	}
}

func resolveAttachmentIDs(a Action, slots map[string]string) []string {
	if len(a.AttachmentIDs) > 0 {
		out := make([]string, len(a.AttachmentIDs))
		for i, id := range a.AttachmentIDs {
			if v, ok := slots[id]; ok {
				out[i] = v
			} else {
				out[i] = id
			}
		}
		return out
	}
	if a.AttachmentRef != "" {
		if v, ok := slots[a.AttachmentRef]; ok {
			return []string{v}
		}
	}
	return nil
}

func writeSkillFixtures(workdir string, skills map[string]SkillFixture) error {
	if len(skills) == 0 {
		return nil
	}
	root := filepath.Join(workdir, ".aizen", "skills")
	for id, sk := range skills {
		dir := filepath.Join(root, id)
		if err := os.MkdirAll(dir, 0o755); err != nil {
			return err
		}
		var fm strings.Builder
		fm.WriteString("---\n")
		name, _ := sk.Frontmatter["name"].(string)
		if name == "" {
			name = id
		}
		fm.WriteString("name: " + name + "\n")
		if d, ok := sk.Frontmatter["description"].(string); ok {
			fm.WriteString("description: " + d + "\n")
		}
		if a, ok := sk.Frontmatter["always"].(bool); ok {
			fm.WriteString(fmt.Sprintf("always: %v\n", a))
		}
		if a, ok := sk.Frontmatter["autoInvoke"].(bool); ok {
			fm.WriteString(fmt.Sprintf("autoInvoke: %v\n", a))
		}
		fm.WriteString("---\n\n")
		fm.WriteString(sk.Body)
		if err := os.WriteFile(filepath.Join(dir, "SKILL.md"), []byte(fm.String()), 0o644); err != nil {
			return err
		}
	}
	return nil
}

func registerFixtureHooks(rt *runtime.Runtime, hooks map[string]string, order *[]string, mu *sync.Mutex) {
	if len(hooks) == 0 {
		return
	}
	for name, behavior := range hooks {
		n, b := name, behavior
		rt.Hooks.Register(n, func(ctx context.Context, hc hook.Context) error {
			mu.Lock()
			*order = append(*order, hc.Point)
			mu.Unlock()
			if b == "fail" {
				return fmt.Errorf("hook failed: %s", n)
			}
			return nil
		})
	}
}

func loadDoc(v Vector) (*config.Document, string, error) {
	if len(v.Fixtures.Document) > 0 && string(v.Fixtures.Document) != "null" {
		doc, err := config.ParseJSON(v.Fixtures.Document)
		if err != nil {
			return nil, "", err
		}
		id := v.Fixtures.SessionAgentID
		if id == "" {
			for k := range doc.Agents {
				id = k
				break
			}
			if doc.Single != nil {
				id = doc.Single.ID
			}
		}
		return doc, id, nil
	}
	doc, err := config.ParseJSON(v.Fixtures.Agent)
	if err != nil {
		return nil, "", err
	}
	return doc, doc.Single.ID, nil
}

func normalizeScript(in []provider.ScriptEntry) []provider.ScriptEntry {
	out := make([]provider.ScriptEntry, len(in))
	for i, e := range in {
		out[i] = e
		if e.Message != nil {
			m := *e.Message
			m.Type = session.ItemMessage
			if m.Role == "" {
				m.Role = session.RoleAssistant
			}
			out[i].Message = &m
		}
	}
	return out
}

func registerMockTool(rt *runtime.Runtime, mt MockTool) {
	def := tool.Definition{
		Name:        mt.Name,
		Description: mt.Description,
		InputSchema: mt.InputSchema,
		Permission: tool.PermSpec{
			Action:       mt.Permission.Action,
			ResourceFrom: mt.Permission.ResourceFrom,
		},
	}
	scripts := mt.Script
	rt.Tools.Register(def, func(ctx context.Context, name string, args map[string]any) (tool.Result, error) {
		for _, s := range scripts {
			if argsMatch(s.WhenArgs, args) {
				parts := make([]tool.ContentPart, 0, len(s.Result.Content))
				for _, c := range s.Result.Content {
					parts = append(parts, tool.ContentPart{Type: c.Type, Text: c.Text})
				}
				return tool.Result{IsError: s.Result.IsError, Content: parts}, nil
			}
		}
		return tool.TextResult("mock_tool_no_script", true, "mock_tool_no_script"), nil
	})
}

func argsMatch(when, args map[string]any) bool {
	if len(when) == 0 && len(args) == 0 {
		return true
	}
	for k, v := range when {
		av, ok := args[k]
		if !ok {
			return false
		}
		if fmt.Sprint(av) != fmt.Sprint(v) {
			return false
		}
	}
	return true
}

func equalStrings(a, b []string) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}

func isSubsequence(haystack, needle []string) bool {
	i := 0
	for _, h := range haystack {
		if i < len(needle) && h == needle[i] {
			i++
		}
	}
	return i == len(needle)
}
