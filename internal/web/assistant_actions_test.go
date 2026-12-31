package web

import (
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"testing"

	"hobstack/internal/appprefs"
	"hobstack/internal/assistant"
	"hobstack/internal/store"
)

// Every route that changes something is in the assistant's list of actions or among the refused ones (with what to use
// instead), and every action is a real route.
func TestAssistantKnowsEveryRoute(t *testing.T) {
	files, _ := filepath.Glob("*.go")
	re := regexp.MustCompile(`HandleFunc\("((?:POST|PUT|PATCH|DELETE) /api/[^"]+)"`)
	var routes []string
	shape := regexp.MustCompile(`\{[^}]+\}`)
	for _, f := range files {
		if strings.HasSuffix(f, "_test.go") {
			continue
		}
		src, _ := os.ReadFile(f)
		for _, m := range re.FindAllStringSubmatch(string(src), -1) {
			routes = append(routes, shape.ReplaceAllString(m[1], "{}"))
			if !assistant.KnowsRoute(m[1]) {
				t.Errorf("%s: add it to actionGroups or elsewhere in internal/assistant/actions.go", m[1])
			}
		}
	}
	if len(routes) < 150 {
		t.Fatalf("only %d routes found", len(routes))
	}
	for _, r := range assistant.ActionRoutes() {
		if !slices.Contains(routes, shape.ReplaceAllString(r, "{}")) {
			t.Errorf("the action %s is not a route", r)
		}
	}
}

func TestAssistantStartsDebate(t *testing.T) {
	mode := appprefs.AssistantMixed
	e, am := changesEnv(t, &mode)
	p := e.createProject(t, t.TempDir())
	a := store.Agent{ProjectID: p.ID, Name: "Ana", Role: "Lead", Model: "sonnet"}
	if err := e.st.CreateAgent(&a); err != nil {
		t.Fatal(err)
	}
	args := map[string]any{"project": p.Name, "title": "Learning", "question": "How does it learn?", "participants": []any{"ana"}}
	// its own idea waits; what the user asked for starts
	answer, err := am.Change("r", "start_debate", args)
	if err != nil || !strings.Contains(answer, "Proposed") {
		t.Fatalf("%q %v", answer, err)
	}
	args["user_asked"] = true
	if answer, err = am.Change("r", "start_debate", args); err != nil || !strings.HasPrefix(answer, "Done") || !strings.Contains(answer, "/brainstorm/") {
		t.Fatalf("%q %v", answer, err)
	}
	topics, _ := e.st.ListTopics(p.ID)
	if len(topics) != 1 || topics[0].Description != "How does it learn?" || len(topics[0].Participants) != 1 {
		t.Fatalf("topics = %+v", topics)
	}
	if code, v, raw := e.batch(t, batchID(t, answer), "undo"); code != 200 || v.Status != store.BatchUndone {
		t.Fatalf("undo: %d %s", code, raw)
	}
	if topics, _ = e.st.ListTopics(p.ID); len(topics) != 0 {
		t.Fatal("Undo keeps the debate")
	}
	args["participants"] = []any{"Nobody"}
	if _, err := am.Change("r", "start_debate", args); err == nil || !strings.Contains(err.Error(), "Ana") {
		t.Fatalf("an unknown agent: %v", err)
	}
}

func TestAssistantDoAction(t *testing.T) {
	mode := appprefs.AssistantDirect
	e, am := changesEnv(t, &mode)
	p := e.createProject(t, t.TempDir())
	other := store.Project{Name: "Other", Workdir: t.TempDir(), MaxParallel: 1}
	if _, err := e.st.CreateProject(&other); err != nil {
		t.Fatal(err)
	}
	a := store.Agent{ProjectID: p.ID, Name: "Ana", Role: "Lead", Model: "sonnet"}
	if err := e.st.CreateAgent(&a); err != nil {
		t.Fatal(err)
	}
	pid := strconv.FormatInt(p.ID, 10)
	do := func(method, path string, body any, asked bool) (string, error) {
		return am.Change("r", "do_action", map[string]any{"method": method, "path": path, "body": body, "user_asked": asked})
	}
	if answer, err := do("POST", "/api/projects/"+pid+"/links", map[string]any{"projectId": float64(other.ID)}, true); err != nil || !strings.HasPrefix(answer, "Done") {
		t.Fatalf("link: %q %v", answer, err)
	}
	if linked, _ := e.st.LinkedProjects(p.ID); len(linked) != 1 {
		t.Fatal("not linked")
	}
	if all, _ := e.st.GetAssistantBatch(1); !strings.Contains(all.Changes, `"label":"Project","to":"Other"`) {
		t.Fatalf("the link's card: %s", all.Changes)
	}
	// it loosens what agents may do: a card in every mode, also when the user asked
	rules := []any{map[string]any{"prefix": "git push", "mode": "allow"}}
	answer, err := do("PUT", "/api/projects/"+pid+"/commands", rules, true)
	if err != nil || !strings.Contains(answer, "Proposed") {
		t.Fatalf("rules: %q %v", answer, err)
	}
	if got, _ := e.st.CommandRules(p.ID); len(got) != 0 {
		t.Fatal("changed before Apply")
	}
	if code, v, raw := e.batch(t, batchID(t, answer), "apply"); code != 200 || v.Status != store.BatchApplied || !v.NoUndo {
		t.Fatalf("apply: %d %s", code, raw)
	}
	if got, _ := e.st.CommandRules(p.ID); len(got) != 1 || got[0].Prefix != "git push" {
		t.Fatalf("rules = %+v", got)
	}
	// deleting waits when it was its own idea, also in Direct
	del := "/api/agents/" + strconv.FormatInt(a.ID, 10)
	if answer, err = do("DELETE", del, nil, false); err != nil || !strings.Contains(answer, "Proposed") {
		t.Fatalf("delete: %q %v", answer, err)
	}
	for name, c := range map[string]struct {
		method, path string
		body         any
		want         string
	}{
		"its own card":   {"POST", "/api/assistant/batches/1/apply", nil, "user's own side"},
		"its own mode":   {"PUT", "/api/assistant/settings", map[string]any{"mode": "direct"}, "unknown field"},
		"has a tool":     {"POST", "/api/projects/" + pid + "/tasks", nil, "create_task"},
		"a mod's folder": {"POST", "/api/mods/link", nil, "#/mods"},
		"a password":     {"POST", "/api/machines/m1/pair", nil, "types the password"},
		"a wrong field":  {"POST", "/api/projects/" + pid + "/links", map[string]any{"project": 2.0}, "projectId"},
		"no such agent":  {"DELETE", "/api/agents/9999", nil, "no agent"},
		"a sneaky path":  {"DELETE", "/api/agents/%31", nil, "plain path"},
		"not a route":    {"POST", "/api/nothing", nil, "not in the list"},
	} {
		if _, err := do(c.method, c.path, c.body, true); err == nil || !strings.Contains(err.Error(), c.want) {
			t.Errorf("%s: %v", name, err)
		}
	}
}

// The card of an approval says what is allowed, and an Apply on a request that changed since is refused.
func TestAssistantApprovalShowsTheHook(t *testing.T) {
	mode := appprefs.AssistantDirect
	e, am := changesEnv(t, &mode)
	p := e.createProject(t, t.TempDir())
	h := store.Hook{ProjectID: p.ID, Name: "Lint", Event: store.HookTaskCreated, Action: store.HookActionCommand, Text: "npm run lint", Enabled: true}
	if err := e.st.CreateHook(&h); err != nil {
		t.Fatal(err)
	}
	answer, err := am.Change("r", "do_action", map[string]any{"method": "DELETE", "path": "/api/hooks/" + strconv.FormatInt(h.ID, 10)})
	if err != nil {
		t.Fatal(err)
	}
	id := batchID(t, answer)
	b, _ := e.st.GetAssistantBatch(id)
	if !strings.Contains(b.Changes, "npm run lint") {
		t.Fatalf("the card does not show the command: %s", b.Changes)
	}
	h.Text = "npm test"
	if err := e.st.UpdateHook(&h); err != nil {
		t.Fatal(err)
	}
	if _, v, raw := e.batch(t, id, "apply"); v.Status != store.BatchFailed || !strings.Contains(raw, "changed since") {
		t.Fatalf("apply on a changed hook: %s", raw)
	}
}

// A hook it adds: in words on the card, and Undo takes it out unless it was changed meanwhile.
func TestAssistantAddsAHook(t *testing.T) {
	mode := appprefs.AssistantDirect
	e, am := changesEnv(t, &mode)
	p := e.createProject(t, t.TempDir())
	add := func() int64 {
		answer, err := am.Change("r", "do_action", map[string]any{"method": "POST", "path": "/api/projects/" + strconv.FormatInt(p.ID, 10) + "/hooks", "user_asked": true,
			"body": map[string]any{"name": "Commit", "event": "entered_column", "column": "done", "action": "instruction", "text": "Commit it", "enabled": true}})
		if err != nil || !strings.Contains(answer, "Proposed") {
			t.Fatalf("%q %v", answer, err)
		}
		id := batchID(t, answer)
		if code, v, raw := e.batch(t, id, "apply"); code != 200 || v.NoUndo || v.Changes[1].To != "When a task enters Done" || strings.Contains(raw, "entered_column\"}") {
			t.Fatalf("apply: %d %s", code, raw)
		}
		return id
	}
	if code, v, raw := e.batch(t, add(), "undo"); code != 200 || v.Status != store.BatchUndone {
		t.Fatalf("undo: %d %s", code, raw)
	}
	if list, _ := e.st.ListHooks(p.ID); len(list) != 0 {
		t.Fatalf("still there: %+v", list)
	}
	id := add()
	list, _ := e.st.ListHooks(p.ID)
	list[0].Text = "My own words"
	if err := e.st.UpdateHook(&list[0]); err != nil {
		t.Fatal(err)
	}
	if code, _, _ := e.batch(t, id, "undo"); code == 200 {
		t.Fatal("Undo removed a hook the user changed")
	}
}

// update_agent: the extra tools and the folder
func TestAssistantAgentToolsAndFolder(t *testing.T) {
	mode := appprefs.AssistantDirect
	e, am := changesEnv(t, &mode)
	p := e.createProject(t, t.TempDir())
	a := store.Agent{ProjectID: p.ID, Name: "Ana", Role: "Lead", Model: "sonnet"}
	if err := e.st.CreateAgent(&a); err != nil {
		t.Fatal(err)
	}
	folders, _ := e.st.ListFolders(p.ID)
	if _, err := am.Change("r", "update_agent", map[string]any{"project": p.Name, "agent": "Ana", "tools": []any{"web"}, "folder": folders[0].Name}); err != nil {
		t.Fatal(err)
	}
	got, _ := e.st.GetAgent(a.ID)
	if !slices.Contains(got.Tools, "web") || !slices.Contains(got.Tools, "shell") || got.FolderID == nil || *got.FolderID != folders[0].ID {
		t.Fatalf("agent = %+v", got)
	}
	if _, err := am.Change("r", "update_project", map[string]any{"project": p.Name, "task_sessions": true, "context_limit": 200000.0}); err != nil {
		t.Fatal(err)
	}
	if q, _ := e.st.GetProject(p.ID); !q.TaskSessions || q.ContextLimit != 200000 {
		t.Fatalf("project = %+v", q)
	}
}
