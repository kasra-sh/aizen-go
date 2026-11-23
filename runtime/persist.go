package runtime

import (
	"github.com/kasra-sh/aizen-go/paths"
	"github.com/kasra-sh/aizen-go/session"
	"github.com/kasra-sh/aizen-go/skill"
	"github.com/kasra-sh/aizen-go/store"
)

// persistSession upserts durable session state. Errors are ignored for host UX
// (store failures must not abort the agent loop); hosts can inspect Store directly.
func (r *Runtime) persistSession(s *session.Session) {
	if r.Store == nil || s == nil {
		return
	}
	s.Lock()
	snap := store.FromSession(s)
	s.Unlock()
	_ = r.Store.SaveSession(snap)
}

// maybeSetTitle sets Title from the first non-empty user text while Title is empty.
func maybeSetTitle(s *session.Session, userText string) {
	if s.Title != "" {
		return
	}
	if t := store.TitleFromUserText(userText); t != "" {
		s.Title = t
	}
}

// LoadSession restores a durable session into the live map without re-firing before_session.
func (r *Runtime) LoadSession(id string) (*session.Session, error) {
	if r.Store == nil {
		return nil, NewError(CodeInternal, "no store configured", false)
	}
	snap, err := r.Store.LoadSession(id)
	if err != nil {
		if err == store.ErrNotFound {
			return nil, NewError(CodeInternal, "session not found", false)
		}
		return nil, NewError(CodeInternal, err.Error(), false)
	}
	s := session.New(snap.ID, snap.ActiveAgent)
	store.ApplyToSession(snap, s)
	wd := s.WorkDir
	if wd == "" {
		wd = r.WorkDir
	}
	if wd != "" {
		wc := skill.LoadWorkspaceContext(wd)
		s.AgentsMD = wc.AgentsMD
		s.RulesText = wc.RulesText
	}
	agent, err := r.Doc.Agent(s.ActiveAgent)
	if err != nil {
		return nil, err
	}
	packs, boundIDs, err := r.loadAgentSkills(agent)
	if err != nil {
		return nil, NewError(CodeUnknownSkill, err.Error(), false)
	}
	if len(s.BoundSkills) == 0 {
		s.BoundSkills = boundIDs
	}
	r.mu.Lock()
	r.sessions[s.ID] = s
	r.sessionSkills[s.ID] = packs
	r.mu.Unlock()
	return s, nil
}

// ListWorkspaceSessions returns top-level stored sessions for the workdir's workspace id.
func (r *Runtime) ListWorkspaceSessions(workdir string) ([]store.Meta, error) {
	if r.Store == nil {
		return nil, nil
	}
	wsID, err := paths.EnsureWorkspaceID(workdir)
	if err != nil {
		return nil, err
	}
	return r.Store.ListSessions(wsID)
}
