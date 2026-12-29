package team

import (
	"errors"
	"fmt"
	"log"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"hobstack/internal/config"
	"hobstack/internal/longrun"
	"hobstack/internal/mcp"
	"hobstack/internal/prompt"
	"hobstack/internal/runner"
	"hobstack/internal/store"
)

// Long commands (MCP run_long_command): HobStack runs a build or a long test for an agent on a task, the agent ends its
// run and uses nothing meanwhile. The task waits In progress; at the end the agent is woken on it with the result and
// its own plan. The command is a process apart (internal/longrun): it goes on while HobStack is closed.

const (
	maxLongCommands = 3 // at once, per project
	maxLongLabel    = 60
	maxLongPlan     = 1000
	longTail        = 3000 // bytes of the output the agent gets
)

// longAskAfter: a command still running after this long is shown to the user, who leaves it or stops it.
var longAskAfter = 2 * time.Hour

func (t *Team) longDir(c store.LongCommand) string {
	return filepath.Join(config.ProjectCommandsDir(t.filesRoot, c.ProjectID), strconv.FormatInt(c.ID, 10))
}

// RunLongCommand (MCP run_long_command) starts the command and says how to wait for it.
func (t *Team) RunLongCommand(c mcp.Caller, command, label, plan string) (string, error) {
	command, label, plan = strings.TrimSpace(command), strings.Join(strings.Fields(label), " "), strings.TrimSpace(plan)
	if c.TaskID == 0 {
		return "", errors.New("run_long_command works only on a task: start one with start_task and run it there")
	}
	var problems []string
	if command == "" {
		problems = append(problems, "command: the exact command")
	}
	if label == "" || len([]rune(label)) > maxLongLabel {
		problems = append(problems, fmt.Sprintf("label: what it is, in 1-%d characters (docker build)", maxLongLabel))
	}
	if plan == "" || len([]rune(plan)) > maxLongPlan {
		problems = append(problems, fmt.Sprintf("then: what you do when it ends, also when it fails (at most %d characters)", maxLongPlan))
	}
	if len(problems) > 0 {
		return "", errors.New(strings.Join(problems, "; "))
	}
	if t.filesRoot == "" || t.hookExe == "" {
		return "", errors.New("not available here; run the command yourself with Bash")
	}
	t.work.Lock()
	defer t.work.Unlock()
	task, err := t.st.GetTask(c.TaskID)
	if err != nil {
		return "", err
	}
	if task.Status != store.StatusInProgress || task.AssigneeID != c.AgentID {
		return "", fmt.Errorf("%s is not in progress with you", task.Ref())
	}
	p, err := t.st.GetProject(c.ProjectID)
	if err != nil {
		return "", err
	}
	a, err := t.st.GetAgent(c.AgentID)
	if err != nil {
		return "", err
	}
	if problem, err := t.longProblem(a, task, command); err != nil {
		return "", err
	} else if problem != "" {
		return "", errors.New("HobStack cannot run this command: " + problem)
	}
	running, err := t.st.RunningLongCommands(c.ProjectID)
	if err != nil {
		return "", err
	}
	for _, r := range running {
		if r.TaskID == task.ID {
			return "", fmt.Errorf("%q already runs on %s: end your run without report_done, you are woken when it ends (or stop it with stop_long_command)", r.Label, task.Ref())
		}
	}
	if len(running) >= maxLongCommands {
		return "", fmt.Errorf("%d long commands already run in this project; run this one yourself or try later", len(running))
	}
	home := store.HomeFolder(a, p.Folders)
	lc := store.LongCommand{ProjectID: p.ID, TaskID: task.ID, AgentID: a.ID, RunID: c.RunID, Command: command, Label: label, Plan: plan, Workdir: home.Path}
	if err := t.st.AddLongCommand(&lc); err != nil {
		return "", err
	}
	dir := t.longDir(lc)
	if err := longrun.Start(t.hookExe, dir, longrun.Command{Command: command, Workdir: home.Path, Env: runner.CleanEnv(os.Environ())}); err != nil {
		if e := t.st.DropLongCommand(lc.ID); e != nil {
			log.Printf("long command %d: %v", lc.ID, e)
		}
		os.RemoveAll(dir)
		return "", err
	}
	t.taskEvent(task, "command_started", a.Name, fmt.Sprintf("%s started a long command, HobStack wakes them when it ends: %s", a.Name, label))
	t.emit(p.ID, "task", task)
	go t.waitLong(lc)
	return fmt.Sprintf("%q runs now. Its output goes to %s (you can read it). End your run now, without report_done and without waiting: %s stays in progress, "+
		"and you are woken on it when the command ends, with the result and your plan.", label, filepath.Join(dir, longrun.LogFile), task.Ref()), nil
}

// longProblem: the command rules, the user's grants on the task and the project's own checks, as for a Bash call.
func (t *Team) longProblem(a store.Agent, task store.Task, command string) (string, error) {
	hooks, err := t.st.ListHooks(a.ProjectID)
	if err != nil {
		return "", err
	}
	for _, h := range hooks {
		if h.Enabled && h.Event == store.HookPreToolUse {
			return fmt.Sprintf("the project's hook %q looks at every tool call before it runs; run it yourself with Bash", h.Name), nil
		}
	}
	rules, err := t.EffectiveCommandRules(a.ProjectID)
	if err != nil {
		return "", err
	}
	granted, err := t.st.CommandGrants(a.ID, task.ID)
	if err != nil {
		return "", err
	}
	unblocked, err := t.st.UnblockGrants(a.ID, task.ID)
	if err != nil {
		return "", err
	}
	approved, err := t.st.ApprovedCommands(a.ID, task.ID)
	if err != nil {
		return "", err
	}
	return prompt.LongCommandProblem(command, a.Tools, rules, granted, unblocked, approved...), nil
}

// waitLong waits for the end (the system says when: longrun.Wait) and wakes the agent. After longAskAfter the user is
// asked once about it.
func (t *Team) waitLong(c store.LongCommand) {
	if c.Ask == "" {
		timer := time.AfterFunc(time.Until(c.StartedAt.Add(longAskAfter)), func() { t.askLong(c) })
		defer timer.Stop()
	}
	r, err := longrun.Wait(t.longDir(c))
	if err != nil {
		log.Printf("long command %d (%s): %v", c.ID, c.Label, err)
		r = longrun.Result{Interrupted: true, Exit: -1}
	}
	if err := t.longEnded(c, r); err != nil {
		log.Printf("long command %d (%s): %v", c.ID, c.Label, err)
	}
}

func (t *Team) longEnded(c store.LongCommand, r longrun.Result) error {
	t.work.Lock()
	defer t.work.Unlock()
	status := store.LongEnded
	if r.Interrupted {
		status = store.LongInterrupted
	}
	if ended, err := t.st.EndLongCommand(c.ID, status, r.Exit); err != nil || !ended {
		return err // stopped meanwhile: whoever stopped it has told
	}
	task, err := t.st.GetTask(c.TaskID)
	if err != nil {
		return err
	}
	took := ""
	if !r.EndedAt.IsZero() {
		took = " after " + longAge(r.EndedAt.Sub(c.StartedAt))
	}
	how := "ended well" + took
	switch {
	case r.Interrupted:
		how = "was interrupted (the computer was restarted or its process was ended from outside); nobody knows how far it got"
	case r.Error != "":
		how = "failed" + took + ": " + r.Error
	case r.Exit != 0:
		how = fmt.Sprintf("failed%s with exit code %d", took, r.Exit)
	}
	t.taskEvent(task, "command_ended", actorHobStack, fmt.Sprintf("%s %s", c.Label, how))
	dir := t.longDir(c)
	text := fmt.Sprintf("Your long command on %s, %q, %s.\nCommand: %s\nYour plan for this moment: %s", task.Ref(), c.Label, how, c.Command, c.Plan)
	if out := strings.TrimSpace(longrun.Tail(dir, longTail)); out != "" {
		text += fmt.Sprintf("\nThe end of its output (all of it: %s):\n%s", filepath.Join(dir, longrun.LogFile), out)
	}
	defer t.Kick(c.ProjectID)
	t.emit(c.ProjectID, "task", task)
	if task.AssigneeID != c.AgentID || task.Status != store.StatusInProgress && task.Status != store.StatusQueued {
		return nil // the task moved on without it
	}
	if err := t.noteOnTask(task, c.AgentID, clip(text)); err != nil {
		return err
	}
	return t.resumeWaiting(task, c.Label+" ended; back in the queue")
}

// longAge: "40 s", "12 min", "1 h 5 min"
func longAge(d time.Duration) string {
	switch {
	case d < time.Minute:
		return fmt.Sprintf("%d s", max(int(d.Seconds()), 0))
	case d < time.Hour:
		return fmt.Sprintf("%d min", int(d.Minutes()))
	}
	return fmt.Sprintf("%d h %d min", int(d.Hours()), int(d.Minutes())%60)
}

// askLong: it runs for hours; the user sees it in Needs you.
func (t *Team) askLong(c store.LongCommand) {
	if err := t.st.SetLongAsk(c.ID, store.LongAsked); err != nil {
		return // it just ended
	}
	t.emit(c.ProjectID, "task", map[string]int64{"id": c.TaskID, "projectId": c.ProjectID})
}

// LeaveLong: the user lets the task's command go on, however long it takes.
func (t *Team) LeaveLong(taskID int64) error {
	c, err := t.st.TaskLongCommand(taskID)
	if err != nil {
		return err
	}
	if c == nil {
		return StopError("The command is already over.")
	}
	if err := t.st.SetLongAsk(c.ID, store.LongLeave); err != nil {
		return err
	}
	t.emit(c.ProjectID, "task", map[string]int64{"id": c.TaskID, "projectId": c.ProjectID})
	return nil
}

// stopLong stops the task's command, if one runs (Stop, Delete); its end wakes nobody.
func (t *Team) stopLong(taskID int64) (label string, stopped bool) {
	c, err := t.st.TaskLongCommand(taskID)
	if err != nil {
		log.Printf("long command: %v", err)
	}
	if c == nil {
		return "", false
	}
	ended, err := t.st.EndLongCommand(c.ID, store.LongStopped, -1)
	if err != nil || !ended {
		return "", false
	}
	go func() { // it may take a few seconds to end
		if err := longrun.Stop(t.longDir(*c)); err != nil {
			log.Printf("stopping long command %d (%s): %v", c.ID, c.Label, err)
		}
	}()
	return c.Label, true
}

// StopLongCommand (MCP stop_long_command): the agent gives up on the command it started on its task.
func (t *Team) StopLongCommand(c mcp.Caller) (string, error) {
	if c.TaskID == 0 {
		return "", errors.New("stop_long_command works only on the task the command runs on")
	}
	t.work.Lock()
	defer t.work.Unlock()
	task, err := t.st.GetTask(c.TaskID)
	if err != nil {
		return "", err
	}
	if task.AssigneeID != c.AgentID {
		return "", fmt.Errorf("%s is not yours", task.Ref())
	}
	label, ok := t.stopLong(task.ID)
	if !ok {
		return "No long command runs on this task.", nil
	}
	a, err := t.st.GetAgent(c.AgentID)
	if err != nil {
		return "", err
	}
	t.taskEvent(task, "command_stopped", a.Name, a.Name+" stopped the long command "+label)
	t.emit(task.ProjectID, "task", task)
	return fmt.Sprintf("%q is stopped.", label), nil
}

// recoverLong: at startup, wait again for the commands that went on while HobStack was closed (one that ended meanwhile
// is heard at once).
func (t *Team) recoverLong() error {
	running, err := t.st.RunningLongCommands(0)
	if err != nil {
		return err
	}
	for _, c := range running {
		go t.waitLong(c)
	}
	return nil
}
