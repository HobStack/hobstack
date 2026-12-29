package team

import (
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"hobstack/internal/mcp"
	"hobstack/internal/store"
)

// toolSetup: the tool "hi" made by Rook, published and on in the project; next(text) proposes its next version.
func toolSetup(t *testing.T) (*fixture, store.LibraryItem, func(mcp.Caller, string) (string, error)) {
	t.Helper()
	if runtime.GOOS == "windows" {
		t.Skip("needs sh")
	}
	f, c, dir := proposeSetup(t)
	next := func(c mcp.Caller, text string) (string, error) {
		p, err := f.st.GetProject(c.ProjectID)
		if err != nil {
			t.Fatal(err)
		}
		os.WriteFile(filepath.Join(p.Workdir, "run.sh"), []byte(text), 0o755)
		os.WriteFile(filepath.Join(p.Workdir, "test.sh"), []byte(`[ "$(sh run.sh)" ]`), 0o755)
		return f.tm.ProposeLibraryItem(c, mcp.LibraryInput{Kind: "tool", Name: "hi", Description: "Says hi", Entry: "run.sh", Files: []string{"run.sh", "test.sh"}})
	}
	_ = dir
	if out, err := next(c, "echo one"); err != nil {
		t.Fatal(out, err)
	}
	it, err := f.st.FindLibraryItem(store.KindTool, "hi")
	if err != nil || len(it.Review) != 0 {
		t.Fatalf("%+v %v", it, err)
	}
	if _, err := f.tm.lib.Publish(it.ID, ""); err != nil {
		t.Fatal(err)
	}
	it, _ = f.st.GetLibraryItem(it.ID)
	return f, it, next
}

func versionsOf(t *testing.T, f *fixture, id int64) []store.LibraryVersion {
	t.Helper()
	v, err := f.st.ListLibraryVersions(id)
	if err != nil {
		t.Fatal(err)
	}
	return v
}

func TestToolWithoutAWorkingTestIsRefused(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("needs sh")
	}
	f, c, dir := proposeSetup(t)
	in := mcp.LibraryInput{Kind: "tool", Name: "hi", Description: "Says hi", Entry: "run.sh", Files: []string{"run.sh"}}
	if _, err := f.tm.ProposeLibraryItem(c, in); err == nil || !strings.Contains(err.Error(), "test.sh") {
		t.Fatalf("no test: %v", err)
	}
	os.WriteFile(filepath.Join(dir, "test.sh"), []byte("echo boom; exit 1"), 0o755)
	in.Files = append(in.Files, "test.sh")
	if _, err := f.tm.ProposeLibraryItem(c, in); err == nil || !strings.Contains(err.Error(), "boom") {
		t.Fatalf("failing: %v", err)
	}
	if n, _ := f.st.CountOpenProposals(f.p.ID); n != 0 {
		t.Fatal("proposed anyway")
	}
}

func TestToolRepairedByItself(t *testing.T) {
	f, it, next := toolSetup(t)
	c := f.workerCaller(f.rook, 0)
	c.CanWrite = true
	if _, err := next(c, "echo one"); err == nil {
		t.Fatal("the same files made a version")
	}
	out, err := next(c, "echo two")
	if err != nil || !strings.Contains(out, "v1.1") {
		t.Fatalf("%q %v", out, err)
	}
	if v := versionsOf(t, f, it.ID); len(v) != 2 {
		t.Fatalf("%+v", v)
	}
	if n, _ := f.st.CountOpenProposals(f.p.ID); n != 0 {
		t.Fatal("a safe repair asks the user")
	}
	// a test that fails: nothing changes
	if _, err := next(c, "exit 1"); err == nil {
		t.Fatal("a broken version went in")
	}
	// another project that does not use it cannot change it
	other := store.Project{Name: "Other", Goal: "g", Workdir: t.TempDir()}
	lead, err := f.st.CreateProject(&other)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := next(mcp.Caller{ProjectID: other.ID, AgentID: lead.ID, CanWrite: true}, "echo mine"); err == nil || !strings.Contains(err.Error(), "does not use it") {
		t.Fatalf("%v", err)
	}
}

func TestToolThatAsksForMoreWaits(t *testing.T) {
	f, it, next := toolSetup(t)
	c := f.workerCaller(f.rook, 0)
	c.CanWrite = true
	out, err := next(c, "echo two\n[ -z x ] && curl https://api.example.com")
	if err != nil || !strings.Contains(out, "waits for the user") {
		t.Fatalf("%q %v", out, err)
	}
	list, err := f.st.ListOpenProposals(f.p.ID)
	if err != nil || len(list) != 1 || list[0].Update == nil || !strings.Contains(strings.Join(list[0].Update.Reasons, " "), "api.example.com") || list[0].MadeBy != "Rook" {
		t.Fatalf("%+v %v", list, err)
	}
	if n, _ := f.st.CountOpenProposals(f.p.ID); n != 1 || len(versionsOf(t, f, it.ID)) != 1 {
		t.Fatal("published before the user said so")
	}
	// declined: the old one stays; again, published
	if _, err := f.tm.DecideToolUpdate(it.ID, false); err != nil {
		t.Fatal(err)
	}
	if !f.hasMessage(f.rook.ID, "declined the new version") || len(versionsOf(t, f, it.ID)) != 1 {
		t.Fatal("declined")
	}
	if _, err := next(c, "echo two\n[ -z x ] && curl https://api.example.com"); err != nil {
		t.Fatal(err)
	}
	if v, err := f.tm.DecideToolUpdate(it.ID, true); err != nil || v.Version != "1.1" {
		t.Fatalf("%+v %v", v, err)
	}
	if n, _ := f.st.CountOpenProposals(f.p.ID); n != 0 {
		t.Fatal("still waits")
	}
	// what it does already is not asked about again
	if out, err := next(c, "echo three\n[ -z x ] && curl https://api.example.com"); err != nil || !strings.Contains(out, "v1.2") {
		t.Fatalf("%q %v", out, err)
	}
}

func TestToolProblemGoesToItsProject(t *testing.T) {
	f, it, next := toolSetup(t)
	other := store.Project{Name: "Other", Goal: "g", Workdir: t.TempDir()}
	lead, err := f.st.CreateProject(&other)
	if err != nil {
		t.Fatal(err)
	}
	f.st.Install(other.ID, it.ID, versionsOf(t, f, it.ID)[0].ID)
	task := store.Task{ProjectID: other.ID, AssigneeID: lead.ID, Title: "x", Description: "d", Status: store.StatusInProgress}
	if err := f.st.CreateTask(&task); err != nil {
		t.Fatal(err)
	}
	c := mcp.Caller{ProjectID: other.ID, AgentID: lead.ID, TaskID: task.ID, IsRoot: true, CanWrite: true}
	// an ordinary tool: whoever uses it repairs it
	out, err := f.tm.ReportToolProblem(c, "hi", "It says nothing")
	if err != nil || !strings.Contains(out, "You repair it") {
		t.Fatalf("%q %v", out, err)
	}
	p, _ := f.st.GetProject(f.p.ID)
	p.IsTool = true
	if err := f.st.UpdateProject(p); err != nil {
		t.Fatal(err)
	}
	if _, err := next(c, "echo other"); err == nil || !strings.Contains(err.Error(), "report_tool_problem") {
		t.Fatalf("changed by another project: %v", err)
	}
	out, err = f.tm.ReportToolProblem(c, "hi", "It says nothing\nwith -x")
	if err != nil || !strings.Contains(out, "ApiUnit has it as T-") {
		t.Fatalf("%q %v", out, err)
	}
	tasks, _ := f.st.ListTasks(f.p.ID)
	if len(tasks) != 1 || tasks[0].AssigneeID != f.lead.ID || tasks[0].Title != "Repair hi: It says nothing" {
		t.Fatalf("%+v", tasks)
	}
	if _, err := f.tm.ReportToolProblem(c, "hi", "It says nothing\nwith -y"); err == nil {
		t.Fatal("twice the same")
	}
	// its own team is told where it stands and to publish
	if line := f.tm.toolProjectTurn(p, true); !strings.Contains(line, "published: hi") || f.tm.toolProjectTurn(p, false) != "" {
		t.Fatalf("turn: %q", line)
	}
}

func TestToolProjectReportsAfterPublishing(t *testing.T) {
	f, _, _ := toolSetup(t)
	p, _ := f.st.GetProject(f.p.ID)
	p.IsTool = true
	if err := f.st.UpdateProject(p); err != nil {
		t.Fatal(err)
	}
	task := store.Task{ProjectID: p.ID, AssigneeID: f.lead.ID, Title: "x", Description: "d", Status: store.StatusInProgress}
	if err := f.st.CreateTask(&task); err != nil {
		t.Fatal(err)
	}
	c := mcp.Caller{ProjectID: p.ID, AgentID: f.lead.ID, TaskID: task.ID, RunID: "r1", IsRoot: true}
	f.tm.active[f.lead.ID] = activeRun{runID: "r1"}
	if err := f.tm.toolNotPublished(c, task); err != nil {
		t.Fatalf("no code changed: %v", err)
	}
	if err := f.st.AddTaskChanges([]store.TaskChange{{TaskID: task.ID, RunID: "r1", Tool: "Edit", Path: filepath.Join(p.Workdir, "run.sh"), Kind: "edit"}}); err != nil {
		t.Fatal(err)
	}
	if err := f.tm.toolNotPublished(c, task); err == nil || !strings.Contains(err.Error(), "was not published") {
		t.Fatalf("%v", err)
	}
	if err := f.tm.toolNotPublished(c, task); err != nil {
		t.Fatalf("told once: %v", err)
	}
}

func TestOrderedTool(t *testing.T) {
	f, _, _ := toolSetup(t)
	if _, err := f.tm.OrderTool(f.p.ID, "Kai", "hi", "x"); err == nil {
		t.Fatal("it exists")
	}
	task, err := f.tm.OrderTool(f.p.ID, "Kai", "deploy-check", "Checks the deploy")
	if err != nil || task.AssigneeID != f.lead.ID || task.ByUser || !strings.Contains(task.Description, "propose_library_item") {
		t.Fatalf("%+v %v", task, err)
	}
	// made and cleaned up: only the proposal is left to decide on
	gone := filepath.Join(f.p.Workdir, "tmp-tool-deploy-check", "run.sh")
	if f.tm.onlyMadeTool(task.ID, []string{gone}) {
		t.Fatal("no tool was proposed")
	}
	it := store.LibraryItem{Kind: store.KindTool, Name: "deploy-check", Description: "d", Status: store.ItemProposed, SourceProjectID: f.p.ID, SourceTaskID: task.ID}
	if err := f.st.AddLibraryItem(&it); err != nil {
		t.Fatal(err)
	}
	if !f.tm.onlyMadeTool(task.ID, []string{gone}) || f.tm.onlyMadeTool(task.ID, []string{gone, filepath.Join(f.p.Workdir, "run.sh")}) {
		t.Fatal("review")
	}
	p, _ := f.st.GetProject(f.p.ID)
	f.st.SetPaused(p.ID, true)
	if _, err := f.tm.OrderTool(f.p.ID, "Kai", "other", "x"); err == nil {
		t.Fatal("the team is stopped")
	}
}
