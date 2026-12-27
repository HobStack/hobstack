package hooks

import (
	"context"
	"fmt"
	"log"
	"os"
	"strconv"

	"hobstack/internal/gitcmd"
	"hobstack/internal/store"
)

// GitEvent is a git event HobStack noticed: an agent's commit or push (on its task), the git bar's push,
// new commits or a new tag on the remote (no task).
type GitEvent struct {
	ProjectID, TaskID int64  // TaskID 0 = no task
	Event             string // store.HookGit*
	Folder            string // the checkout's path (the command's working directory)
	FolderID          int64  // the project folder it belongs to (0 = unknown: only rules for any folder)
	Branch            string // the branch; for git_new_version, the tag
	Remote            string
	From, To          string // the old and new commit ("" when not known)
	Commits           int
}

// gitRules: the project's enabled rules of the event that apply to its folder and branch.
func (m *Manager) gitRules(ev GitEvent) []store.Hook {
	return m.rulesFor(ev.ProjectID, ev.Event, func(h store.Hook) bool {
		if h.FolderID != nil && *h.FolderID != ev.FolderID {
			return false
		}
		return gitcmd.MatchBranch(h.Branch, ev.Branch)
	})
}

// gitEnv: the environment of a git event's command.
func (m *Manager) gitEnv(ev GitEvent) []string {
	p, err := m.st.GetProject(ev.ProjectID)
	if err != nil {
		log.Printf("hooks: project %d: %v", ev.ProjectID, err)
	}
	env := append(os.Environ(),
		"HOBSTACK_PROJECT="+strconv.FormatInt(ev.ProjectID, 10),
		"HOBSTACK_PROJECT_NAME="+p.Name,
		"HOBSTACK_EVENT="+ev.Event,
		"HOBSTACK_GIT_FOLDER="+ev.Folder,
		"HOBSTACK_GIT_REMOTE="+ev.Remote,
		"HOBSTACK_GIT_FROM="+ev.From,
		"HOBSTACK_GIT_TO="+ev.To,
	)
	if ev.Event == store.HookGitNewVersion {
		env = append(env, "HOBSTACK_GIT_TAG="+ev.Branch)
	} else {
		env = append(env, "HOBSTACK_GIT_BRANCH="+ev.Branch)
	}
	if ev.Commits > 0 || ev.To != "" {
		env = append(env, "HOBSTACK_GIT_COMMITS="+strconv.Itoa(ev.Commits))
	} else {
		env = append(env, "HOBSTACK_GIT_COMMITS=")
	}
	if ev.TaskID != 0 {
		if task, err := m.st.GetTask(ev.TaskID); err == nil {
			agent, _ := m.assignee(task)
			env = append(env, "HOBSTACK_TASK="+task.Ref(), "HOBSTACK_TASK_ID="+strconv.FormatInt(task.ID, 10),
				"HOBSTACK_TASK_TITLE="+task.Title, "HOBSTACK_AGENT="+agent.Name)
		}
	}
	return env
}

// newGitRuns records a waiting run per command rule and returns them (not started).
func (m *Manager) newGitRuns(ev GitEvent, commands []store.Hook) []*liveRun {
	env := m.gitEnv(ev)
	after := !store.IsGitBeforeEvent(ev.Event)
	var out []*liveRun
	for _, h := range commands {
		r := &liveRun{command: h.Text, dir: ev.Folder, env: env, gitAfter: after, wake: make(chan struct{}),
			run: store.HookRun{ProjectID: ev.ProjectID, TaskID: ev.TaskID, HookID: h.ID, HookName: h.Name, Event: ev.Event,
				Folder: ev.Folder, Branch: ev.Branch, Status: store.HookStatusWaiting}}
		if err := m.st.CreateHookRun(&r.run); err != nil {
			log.Printf("hooks: project %d: record git run: %v", ev.ProjectID, err)
			continue
		}
		pid, tid, hid, rid := ev.ProjectID, ev.TaskID, h.ID, r.run.ID
		r.out = newOutput(func(chunk string) {
			m.emit(pid, "hook", map[string]any{"taskId": tid, "hookId": hid, "runId": rid, "chunk": chunk})
		})
		out = append(out, r)
	}
	return out
}

// register puts the runs in the live set; false (and the runs closed as interrupted) after KillAll.
func (m *Manager) register(runs []*liveRun) bool {
	m.mu.Lock()
	if m.closed || len(runs) == 0 {
		m.mu.Unlock()
		for _, r := range runs {
			m.st.FinishHookRun(r.run.ID, store.HookStatusInterrupted, nil, "")
		}
		return false
	}
	for _, r := range runs {
		m.runs[r.run.ID] = r
	}
	m.wg.Add(1)
	m.mu.Unlock()
	return true
}

// Git runs the rules of a git event in the background: instructions go as notes (to the task's assignee,
// or to the root lead when there is no task), commands one after another in the event's folder.
func (m *Manager) Git(ev GitEvent) {
	if m.isClosed() {
		return
	}
	commands, instructions := split(m.gitRules(ev))
	for _, h := range instructions {
		text := fmt.Sprintf("Project hook %q: %s", h.Name, h.Text)
		var err error
		if ev.TaskID != 0 {
			var task store.Task
			if task, err = m.st.GetTask(ev.TaskID); err == nil {
				err = m.n.NoteOnTask(task, text)
			}
		} else {
			err = m.n.NoteToRoot(ev.ProjectID, text)
		}
		if err != nil {
			log.Printf("hooks: project %d: git instruction %s: %v", ev.ProjectID, h.Name, err)
		}
	}
	runs := m.newGitRuns(ev, commands)
	if !m.register(runs) {
		return
	}
	go func() {
		defer m.wg.Done()
		for _, r := range runs {
			m.runOne(r)
		}
	}()
}

// GitBlocking runs the command rules of a Before event now, one after another, and stops at the first that
// fails: blockedBy is its name and output its output ("" = every rule passed or there were none). A cancelled
// ctx stops the running command: blockedBy "(stopped)". Instructions are not run (no agent reads them here).
func (m *Manager) GitBlocking(ctx context.Context, ev GitEvent) (blockedBy, output string) {
	if m.isClosed() {
		return "", ""
	}
	commands, _ := split(m.gitRules(ev))
	runs := m.newGitRuns(ev, commands)
	if !m.register(runs) {
		return "", ""
	}
	defer m.wg.Done()
	for i, r := range runs {
		stopWatch := make(chan struct{})
		go func(id int64) {
			select {
			case <-ctx.Done():
				m.Stop(id)
			case <-stopWatch:
			}
		}(r.run.ID)
		ran := false
		var code int
		var startErr, waitErr error
		if m.acquire(r) {
			ran = true
			code, startErr, waitErr = m.execute(r)
			m.release(r.run.ProjectID)
		}
		close(stopWatch)
		m.mu.Lock()
		stopped := r.stopReq
		m.mu.Unlock()
		m.finish(r, ran, code, startErr, waitErr)
		if stopped || startErr != nil || waitErr != nil || code != 0 {
			for _, rest := range runs[i+1:] { // never started
				m.mu.Lock()
				delete(m.runs, rest.run.ID)
				m.mu.Unlock()
				m.st.FinishHookRun(rest.run.ID, store.HookStatusStopped, nil, "")
			}
			if stopped {
				return "(stopped)", r.out.text()
			}
			return r.run.HookName, r.out.text()
		}
	}
	return "", ""
}

// GitAfterRunning: an After / remote git command of some project is waiting or running in dir.
func (m *Manager) GitAfterRunning(dir string) bool {
	m.mu.Lock()
	defer m.mu.Unlock()
	for _, r := range m.runs {
		if r.gitAfter && r.dir == dir && r.state != stateEnded {
			return true
		}
	}
	return false
}
