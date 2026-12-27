package store

import "database/sql"

// TaskSession returns the agent's Claude session on a task (empty = no row).
func (s *Store) TaskSession(taskID, agentID int64) (sessionID, hash string, err error) {
	err = s.db.QueryRow(`SELECT session_id, prompt_hash FROM task_sessions WHERE task_id = ? AND agent_id = ?`, taskID, agentID).
		Scan(&sessionID, &hash)
	if err == sql.ErrNoRows {
		return "", "", nil
	}
	return sessionID, hash, err
}

func (s *Store) SetTaskSession(taskID, agentID int64, sessionID, hash string) error {
	return s.SetTaskSessionRunner(taskID, agentID, sessionID, hash, "claude")
}

func (s *Store) SetTaskSessionRunner(taskID, agentID int64, sessionID, hash, runnerID string) error {
	if runnerID == "" {
		runnerID = "claude"
	}
	_, err := s.db.Exec(`INSERT INTO task_sessions (task_id, agent_id, session_id, prompt_hash, session_runner) VALUES (?, ?, ?, ?, ?)
		ON CONFLICT (task_id, agent_id) DO UPDATE SET session_id = excluded.session_id, prompt_hash = excluded.prompt_hash, session_runner = excluded.session_runner`,
		taskID, agentID, sessionID, hash, runnerID)
	return err
}

// TaskSessionRunner returns the runner that owns the task session ("" if none).
func (s *Store) TaskSessionRunner(taskID, agentID int64) (string, error) {
	var r string
	err := s.db.QueryRow(`SELECT session_runner FROM task_sessions WHERE task_id = ? AND agent_id = ?`, taskID, agentID).Scan(&r)
	if err == sql.ErrNoRows {
		return "", nil
	}
	return r, err
}

// SetRunContext records how much context the run used (tokens) and how big the model's window is.
func (s *Store) SetRunContext(runID string, tokens, window int64) error {
	return mustAffect(s.db.Exec(`UPDATE runs SET context_tokens = ?, context_window = ? WHERE id = ?`, tokens, window, runID))
}

// SetAgentContext records the context of the agent's chat session.
func (s *Store) SetAgentContext(agentID, tokens, window int64) error {
	return mustAffect(s.db.Exec(`UPDATE agents SET context_tokens = ?, context_window = ? WHERE id = ?`, tokens, window, agentID))
}

func (s *Store) SetHandoverDue(agentID int64, due bool) error {
	return mustAffect(s.db.Exec(`UPDATE agents SET handover_due = ? WHERE id = ?`, due, agentID))
}

// ClearAgentSession deletes the agent's chat session and its context, without hiding
// the history (chat_from stays, unlike New chat).
func (s *Store) ClearAgentSession(agentID int64) error {
	return mustAffect(s.db.Exec(`UPDATE agents SET session_id = '', prompt_hash = '', session_runner = '', context_tokens = 0, context_window = 0,
		handover_due = 0 WHERE id = ?`, agentID))
}

// ClearAgentSessions drops the chat, task and brainstorm sessions of one agent
// (used when the agent or its project switches runner).
func (s *Store) ClearAgentSessions(agentID int64) error {
	if err := s.ClearAgentSession(agentID); err != nil {
		return err
	}
	if _, err := s.db.Exec(`DELETE FROM task_sessions WHERE agent_id = ?`, agentID); err != nil {
		return err
	}
	_, err := s.db.Exec(`DELETE FROM brainstorm_sessions WHERE agent_id = ?`, agentID)
	return err
}

// ClearProjectSessions drops every session in the project (project runner change).
func (s *Store) ClearProjectSessions(projectID int64) error {
	agents, err := s.ListAgents(projectID)
	if err != nil {
		return err
	}
	for _, a := range agents {
		if err := s.ClearAgentSessions(a.ID); err != nil {
			return err
		}
	}
	return nil
}

// EffectiveRunner: the agent's runner, or the project's when the agent inherits.
func EffectiveRunner(p Project, a Agent) string {
	if a.RunnerID != "" {
		return a.RunnerID
	}
	if p.RunnerID != "" {
		return p.RunnerID
	}
	return "claude"
}

// LastTaskRunContext returns the context of the last finished run on the task (0 = unknown).
func (s *Store) LastTaskRunContext(taskID int64) (tokens, window int64, err error) {
	err = s.db.QueryRow(`SELECT context_tokens, context_window FROM runs
		WHERE task_id = ? AND ended_at IS NOT NULL AND context_tokens > 0
		ORDER BY started_at DESC, rowid DESC LIMIT 1`, taskID).Scan(&tokens, &window)
	if err == sql.ErrNoRows {
		return 0, 0, nil
	}
	return tokens, window, err
}

// TaskHasFinishedRuns: the task already has finished runs (any status other than running).
func (s *Store) TaskHasFinishedRuns(taskID int64) (bool, error) {
	var n int
	err := s.db.QueryRow(`SELECT EXISTS (SELECT 1 FROM runs WHERE task_id = ? AND status != 'running')`, taskID).Scan(&n)
	return n == 1, err
}

// TaskHasSessions: at least one session is saved on the task (of any agent).
func (s *Store) TaskHasSessions(taskID int64) (bool, error) {
	var n int
	err := s.db.QueryRow(`SELECT EXISTS (SELECT 1 FROM task_sessions WHERE task_id = ?)`, taskID).Scan(&n)
	return n == 1, err
}

// RunContext returns the context saved on a run (0 = unknown).
func (s *Store) RunContext(runID string) (tokens, window int64, err error) {
	err = s.db.QueryRow(`SELECT context_tokens, context_window FROM runs WHERE id = ?`, runID).Scan(&tokens, &window)
	if err == sql.ErrNoRows {
		return 0, 0, ErrNotFound
	}
	return tokens, window, err
}
