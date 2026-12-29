package team

import (
	"encoding/json"
	"log"
	"strconv"

	"hobstack/internal/config"
	"hobstack/internal/hooks"
	"hobstack/internal/prompt"
	"hobstack/internal/store"
)

// claudeHooks returns the project's Claude Code hooks for a run (group A rules) and the environment
// the wrapper sees: HOBSTACK_PROJECT, _PROJECT_NAME, _AGENT and, on a task, _TASK and _TASK_ID.
// The variables go in Spec.HookEnv, not Spec.Env: a non-empty Env makes the runner drop the
// inherited account variables. Nothing without the files root or the binary path (tests).
// A failure is logged and the run goes on without hooks.
func (t *Team) claudeHooks(p store.Project, a store.Agent, taskID int64) ([]prompt.HookCmd, []string) {
	if t.filesRoot == "" || t.hookExe == "" {
		return nil, nil
	}
	rules, err := t.st.ListHooks(p.ID)
	if err != nil {
		log.Printf("project %d: hooks: %v", p.ID, err)
		return nil, nil
	}
	folders := map[int64]string{}
	for _, f := range p.Folders {
		folders[f.ID] = f.Path
	}
	cmds, err := hooks.ClaudeHooks(config.ProjectHooksDir(t.filesRoot, p.ID), t.hookExe, rules, folders)
	if err != nil {
		log.Printf("project %d: hook files: %v", p.ID, err)
		return nil, nil
	}
	if len(cmds) == 0 {
		return nil, nil
	}
	env := []string{
		"HOBSTACK_PROJECT=" + strconv.FormatInt(p.ID, 10),
		"HOBSTACK_PROJECT_NAME=" + p.Name,
		"HOBSTACK_AGENT=" + a.Name,
		"HOBSTACK_AGENT_ID=" + strconv.FormatInt(a.ID, 10),
		"HOBSTACK_HOOK_REPORT=" + t.HookReportURL(), // the wrapper reports running commands here (hooks/report.go)
	}
	if taskID != 0 {
		if task, err := t.st.GetTask(taskID); err == nil {
			env = append(env, "HOBSTACK_TASK="+task.Ref(), "HOBSTACK_TASK_ID="+strconv.FormatInt(task.ID, 10))
		}
	}
	return cmds, env
}

// commandCheck: the hook that checks each Bash command of a run against the command rules, and the environment it reads
// them from. A check that cannot run refuses the command (|| exit 2). ok = false without the binary's path (tests).
func (t *Team) commandCheck(d prompt.Decision) (hook prompt.HookCmd, env string, ok bool) {
	if t.hookExe == "" {
		return prompt.HookCmd{}, "", false
	}
	raw, err := json.Marshal(d)
	if err != nil {
		log.Printf("command rules: %v", err)
		return prompt.HookCmd{}, "", false
	}
	return prompt.HookCmd{Event: store.HookPreToolUse, Matcher: "Bash", Command: hooks.QuoteExe(t.hookExe) + " command-check || exit 2"},
		prompt.CommandRulesEnv + "=" + string(raw), true
}

// commandRoots: the project's folders and its files folder, as the command rules see them.
func commandRoots(p store.Project, files string) []string {
	var roots []string
	for _, f := range p.Folders {
		roots = append(roots, f.Path)
	}
	if files != "" {
		roots = append(roots, files)
	}
	return roots
}
