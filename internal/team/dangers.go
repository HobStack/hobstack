package team

import (
	"errors"
	"fmt"
	"log"
	"slices"
	"strings"

	"hobstack/internal/mcp"
	"hobstack/internal/prompt"
	"hobstack/internal/store"
)

const (
	maxDangerCommand = 4000 // the user approves exactly this command, so it is never cut
	maxDangerEffect  = 200
)

// AskPermission (MCP ask_permission): the agent judged that a command does something the project's descriptions put on Ask
// (or on Block, when its task cannot do without it). It opens a card with the exact command; the user allows that command
// on the task (or in the chat), allows the description in the project, or refuses. Each wakes the agent.
func (t *Team) AskPermission(c mcp.Caller, command, danger, effect, why string) (string, error) {
	command, effect, why = strings.TrimSpace(command), strings.TrimSpace(effect), strings.TrimSpace(why)
	t.work.Lock()
	defer t.work.Unlock()
	list, err := t.st.ProjectDangers(c.ProjectID)
	if err != nil {
		return "", err
	}
	var keys, problems []string
	for _, d := range list {
		if d.Mode != store.CmdAllow {
			keys = append(keys, d.Key)
		}
	}
	// the name, or the whole line of the list ("data: Deletes, ...")
	name, _, _ := strings.Cut(strings.TrimPrefix(strings.TrimSpace(danger), "- "), ":")
	i := slices.IndexFunc(list, func(d store.Danger) bool {
		return d.Key == strings.TrimSpace(name) || strings.EqualFold(d.Text, strings.TrimSpace(danger))
	})
	if i < 0 {
		problems = append(problems, "danger: one of "+strings.Join(keys, ", "))
	}
	if command == "" || len([]rune(command)) > maxDangerCommand {
		problems = append(problems, fmt.Sprintf("command: the exact command, at most %d characters", maxDangerCommand))
	}
	if effect == "" {
		problems = append(problems, "effect: what the command does and what is lost or changed")
	}
	if why == "" {
		problems = append(problems, "why: why you need it")
	}
	if len(problems) > 0 {
		return "", errors.New(strings.Join(problems, "; "))
	}
	a, err := t.st.GetAgent(c.AgentID)
	if err != nil {
		return "", err
	}
	d := list[i]
	approved, err := t.st.ApprovedCommands(a.ID, c.TaskID)
	if err != nil {
		return "", err
	}
	if slices.Contains(approved, command) {
		return "The user already allowed this command: run it exactly as written.", nil
	}
	if d.Mode == store.CmdAllow {
		return "This needs no permission in this project: run it.", nil
	}
	if d.Mode == store.CmdBlock && c.TaskID == 0 {
		return "", fmt.Errorf("blocked in this project (%s): do not run it", d.Text)
	}
	if prompt.AlwaysDeniedBash(command, a.Tools, nil) {
		return "This installs packages, which has its own approval: run it, and the user gets a card for it by itself.", nil
	}
	var task *store.Task
	if c.TaskID != 0 {
		tk, err := t.st.GetTask(c.TaskID)
		if err != nil {
			return "", err
		}
		task = &tk
	}
	if err := t.recordDanger(c.ProjectID, a, task, command, d, clipTo(effect, maxDangerEffect), clipTo(why, maxNeedReason)); err != nil {
		return "", err
	}
	if task == nil {
		return "Sent to the user. Say in one line what you are waiting for and end your run; you are woken with their answer.", nil
	}
	return fmt.Sprintf("Sent to the user: %s waits for their answer. End your run now without report_done; you are woken with it.", task.Ref()), nil
}

// recordDanger opens the card and tells the task and the page. Called with t.work locked.
func (t *Team) recordDanger(projectID int64, a store.Agent, task *store.Task, command string, d store.Danger, effect, why string) error {
	var tid *int64
	if task != nil {
		tid = &task.ID
	}
	before, _ := t.st.CountOpenAccessRequests(projectID)
	if err := t.st.RecordDanger(projectID, a.ID, tid, command, d.Key, effect, why); err != nil {
		return err
	}
	if after, err := t.st.CountOpenAccessRequests(projectID); err == nil && after > before && task != nil {
		what := effect
		if what == "" {
			what = d.Text
		}
		t.taskEvent(*task, "needs_command", a.Name, fmt.Sprintf("%s asked for your OK: %s", a.Name, what))
		if t.hooks != nil {
			t.hookEvent(*task, store.HookNeedsYou)
		}
	}
	t.emit(projectID, "access", map[string]any{"agentId": a.ID})
	return nil
}

// dangerOf: the description whose known command stopped the agent; false when the rule is an exact command of the user's.
func (t *Team) dangerOf(projectID int64, prefix string) (store.Danger, bool) {
	list, err := t.st.ProjectDangers(projectID)
	if err != nil {
		log.Printf("project %d: descriptions: %v", projectID, err)
		return store.Danger{}, false
	}
	i := slices.IndexFunc(list, func(d store.Danger) bool { return slices.Contains(d.Commands, prefix) })
	if i < 0 {
		return store.Danger{}, false
	}
	for _, level := range []int64{projectID, 0} {
		rules, err := t.st.CommandRules(level)
		if err != nil || slices.ContainsFunc(rules, func(r store.CommandRule) bool { return r.Prefix == prefix }) {
			return store.Danger{}, false
		}
	}
	return list[i], true
}

// dangerTurn: what is risky in this project, for the run's turn.
func (t *Team) dangerTurn(projectID, agentID, taskID int64) string {
	list, err := t.st.ProjectDangers(projectID)
	if err != nil {
		log.Printf("project %d: descriptions: %v", projectID, err)
		return ""
	}
	rules, err := t.EffectiveCommandRules(projectID)
	if err != nil {
		log.Printf("project %d: command rules: %v", projectID, err)
		return ""
	}
	known := store.DangerCommands(list)
	var allowed []string
	for _, r := range rules {
		// an allowed description needs no words; an exact command that is allowed does
		if r.Mode == store.CmdAllow && !slices.Contains(known, r) {
			allowed = append(allowed, r.Prefix)
		}
	}
	if mode, _ := prompt.MatchCommand("git push", rules); mode == "" {
		allowed = append(allowed, "git push (not forced)")
	}
	approved, err := t.st.ApprovedCommands(agentID, taskID)
	if err != nil {
		log.Printf("agent %d: approved commands: %v", agentID, err)
	}
	return prompt.DangerTurn(list, allowed, approved, taskID != 0)
}
