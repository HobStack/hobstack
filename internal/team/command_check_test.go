package team

import (
	"encoding/json"
	"slices"
	"strings"
	"testing"

	"hobstack/internal/prompt"
	"hobstack/internal/runner"
	"hobstack/internal/store"
)

// every run gets the check of its commands, with the rules and the grants of its task
func TestCommandCheckInRuns(t *testing.T) {
	f := setup(t)
	if _, _, ok := f.tm.commandCheck(prompt.Decision{}); ok {
		t.Fatal("a check without a binary")
	}
	f.tm.SetHookExe("/Apps/It's here/hobstack")
	hook, env, ok := f.tm.commandCheck(prompt.Decision{Rules: store.DefaultCommandRules, Granted: []string{"ssh"}, Roots: []string{"/w"}})
	if !ok || hook.Event != store.HookPreToolUse || hook.Matcher != "Bash" || !strings.HasSuffix(hook.Command, " command-check || exit 2") {
		t.Fatalf("%+v", hook)
	}
	raw, found := strings.CutPrefix(env, prompt.CommandRulesEnv+"=")
	var d prompt.Decision
	if !found || json.Unmarshal([]byte(raw), &d) != nil || len(d.Rules) != len(store.DefaultCommandRules) || !slices.Equal(d.Granted, []string{"ssh"}) || !slices.Equal(d.Roots, []string{"/w"}) {
		t.Fatalf("%s", env)
	}
}

// the card names the rule that covers the command, not how the command starts
func TestDenialByMeaningMakesItsCard(t *testing.T) {
	f := setup(t)
	task := f.task(t, "X", f.rook, store.StatusInProgress)
	ar := activeRun{projectID: f.p.ID, taskID: task.ID}
	for _, c := range []string{"git -C ../x push -f origin main", "docker-compose -f a.yml down --volumes", "bash -c 'rm -r src'"} {
		f.tm.recordDenials(ar, f.rook, []runner.Denial{{Tool: "Bash", Detail: c, Command: c}})
	}
	reqs, _ := f.st.ListOpenAccessRequests(f.p.ID)
	var got []string
	for _, r := range reqs {
		got = append(got, r.Prefix)
	}
	slices.Sort(got)
	if strings.Join(got, ", ") != "docker compose down -v, git push --force, rm -rf" {
		t.Fatalf("%v", got)
	}
}

// the run itself: the hook and its environment, and claude's own deny list without what the check decides better
func TestRunIsCheckedByMeaning(t *testing.T) {
	f := setup(t)
	f.tm.SetHookExe("/x/hobstack")
	f.task(t, "Ship", f.rook, store.StatusQueued)
	mustReconcile(t, f)
	spec := f.fs.last(t, f.rook)
	if !strings.Contains(argAfter(spec.Args, "--settings"), "command-check || exit 2") {
		t.Fatal("no check in the run's settings")
	}
	if !slices.ContainsFunc(spec.HookEnv, func(e string) bool { return strings.HasPrefix(e, prompt.CommandRulesEnv+"=") }) {
		t.Fatalf("env %v", spec.HookEnv)
	}
	deny := denyOf(t, spec)
	if !slices.Contains(deny, "Bash(sudo:*)") || !slices.Contains(deny, "Bash(ssh:*)") || slices.Contains(deny, "Bash(rm -rf:*)") || slices.Contains(deny, "Bash(git push:*)") {
		t.Fatalf("deny %v", deny)
	}
}
