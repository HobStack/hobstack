package team

// own_tools.go: the tools agents make and repair by themselves (library/own_tools.go). propose_library_item with the name
// of a published tool is its next version: published at once when its test passes and it asks for nothing more than the one
// in use, else it waits in Needs you. A tool that comes from a tool project (store.Project.IsTool) is repaired only there:
// report_tool_problem brings the problem to that project's team as a task, with no approval.

import (
	"errors"
	"fmt"
	"log"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"unicode/utf8"

	"hobstack/internal/library"
	"hobstack/internal/mcp"
	"hobstack/internal/store"
)

// maxToolReports: how many problems a tool project can have open from the other projects at once.
const maxToolReports = 5

// checkTool says what the user should know about a tool's files before they are used ([] = its test passed and nothing new
// shows). old = the version in use, "" for a new tool. The error is for the agent: the test is missing or fails.
func (t *Team) checkTool(projectID int64, old, dir string) ([]string, error) {
	rules, err := t.EffectiveCommandRules(projectID)
	if err != nil {
		return nil, err
	}
	reasons, err := library.Risks(old, dir, rules)
	if err != nil {
		return nil, err
	}
	// the test runs outside the agent's own checks: not when they would have had a word to say
	hooks, err := t.st.ListHooks(projectID)
	if err != nil {
		return nil, err
	}
	why := ""
	if slices.ContainsFunc(reasons, func(r string) bool { return strings.HasPrefix(r, "It runs ") }) {
		why = "it runs commands that need your OK"
	} else if slices.ContainsFunc(hooks, func(h store.Hook) bool { return h.Enabled && h.Event == store.HookPreToolUse }) {
		why = "this project has a hook that looks at every command first"
	}
	if why == "" {
		if err := library.TestTool(dir); errors.Is(err, library.ErrNoShell) {
			why = err.Error()
		} else if err != nil {
			return nil, err
		}
	}
	if why != "" {
		reasons = append(reasons, "Not tested: "+why)
	}
	return reasons, nil
}

// toolOwner: the tool project a tool belongs to; false = no such project, anyone who uses it can repair it.
func (t *Team) toolOwner(it store.LibraryItem) (store.Project, bool) {
	if it.SourceProjectID == 0 {
		return store.Project{}, false
	}
	p, err := t.st.GetProject(it.SourceProjectID)
	return p, err == nil && p.IsTool
}

// usesTool: the project has the tool on, or it comes from there.
func (t *Team) usesTool(projectID int64, it store.LibraryItem) (bool, error) {
	if it.SourceProjectID == projectID {
		return true, nil
	}
	installs, err := t.st.EffectiveInstalls(projectID)
	return slices.ContainsFunc(installs, func(in store.LibraryInstall) bool { return in.ItemID == it.ID && in.Enabled }), err
}

func union(a, b []string) (all, added []string) {
	all = slices.Clone(a)
	for _, x := range b {
		if !slices.Contains(all, x) {
			all, added = append(all, x), append(added, x)
		}
	}
	return all, added
}

// updateTool: a new version of a published tool. in is already validated.
func (t *Team) updateTool(c mcp.Caller, p store.Project, a store.Agent, home store.Folder, it store.LibraryItem, in mcp.LibraryInput) (string, error) {
	if on, err := t.usesTool(c.ProjectID, it); err != nil {
		return "", err
	} else if !on {
		return "", fmt.Errorf("there is already a tool named %q and this project does not use it; pick another name", it.Name)
	}
	if owner, ok := t.toolOwner(it); ok && owner.ID != c.ProjectID {
		return "", fmt.Errorf("%s belongs to the project %s, which repairs it: call report_tool_problem", it.Name, owner.Name)
	}
	if filepath.Clean(in.Entry) != filepath.Clean(it.Entry) {
		return "", fmt.Errorf("keep the entry file's name: %s", it.Entry)
	}
	versions, err := t.st.ListLibraryVersions(it.ID)
	if err != nil {
		return "", err
	}
	if len(versions) == 0 {
		return "", errors.New("this tool has no version to start from")
	}
	base := versions[0]
	t.mu.Lock()
	ar, running := t.active[a.ID]
	t.mu.Unlock()
	if running && ar.runID == c.RunID && base.CreatedAt.After(ar.started) && !slices.Contains(ar.toolVersions, base.ID) {
		return "", fmt.Errorf("%s got v%s (%s) while you worked; start again from its files in %s, so that change is not lost", it.Name, base.Version, base.Note, base.Dir)
	}
	kind := in.Kind
	if p.IsTool {
		kind = library.ToolProject
	}
	staging, _, _, err := t.lib.CopyStaged(kind, home.Path, in.Files)
	if err != nil {
		return "", err
	}
	defer os.RemoveAll(staging) // once published or kept it no longer exists
	u := store.ToolUpdate{ItemID: it.ID, ProjectID: c.ProjectID, AgentID: a.ID, TaskID: c.TaskID, Base: base.ID, Description: in.Description, Dir: staging}
	var needs, secrets []string
	u.Needs, needs = union(it.Needs, in.Needs)
	u.Secrets, secrets = union(it.Secrets, in.Secrets)
	if library.SameFiles(base.Dir, staging) && len(needs)+len(secrets) == 0 && in.Description == it.Description {
		return "", fmt.Errorf("nothing differs from v%s, which is in use", base.Version)
	}
	if u.Reasons, err = t.checkTool(c.ProjectID, base.Dir, staging); err != nil {
		return "", err
	}
	if len(secrets) > 0 {
		u.Reasons = append(u.Reasons, "It needs a new key: "+strings.Join(secrets, ", "))
	}
	if len(needs) > 0 {
		u.Reasons = append(u.Reasons, "It says it needs more than before: "+strings.Join(needs, ", "))
	}
	if it.MadeBy == "You" {
		u.Reasons = append(u.Reasons, "You made this tool yourself")
	}
	task := t.callerTask(c.TaskID)
	u.Note = "By " + a.Name
	if task != nil {
		u.Note = clipTo(u.Note+": "+task.Title, 200)
	}

	t.work.Lock()
	defer t.work.Unlock()
	if len(u.Reasons) == 0 {
		v, err := t.lib.PublishToolUpdate(u)
		if errors.Is(err, library.ErrMoved) {
			return "", fmt.Errorf("%s got another version meanwhile; look at the files of the one in use and try again", it.Name)
		} else if err != nil {
			return "", err
		}
		t.madeVersion(a.ID, v.ID)
		if err := t.dropToolUpdate(it.ID); err != nil { // an older one that still waited is out of date
			log.Printf("library: %s: %v", it.Name, err)
		}
		said := fmt.Sprintf("Updated the tool %s to v%s", it.Name, v.Version)
		if task != nil {
			t.taskEvent(*task, "tool_updated", a.Name, said)
		}
		t.note(c.ProjectID, a.ID, said+". Its test passed; you can go back to v"+base.Version+" on its page in the Library.", true)
		t.emit(c.ProjectID, "library", it)
		return fmt.Sprintf("%s is now v%s in every project that uses it, from their next run. Do not keep a copy in this project.", it.Name, v.Version), nil
	}
	if err := t.dropToolUpdate(it.ID); err != nil {
		return "", err
	}
	if u.Dir, err = t.lib.KeepUpdate(staging); err != nil {
		return "", err
	}
	if err := t.st.SaveToolUpdate(&u); err != nil {
		os.RemoveAll(u.Dir)
		return "", err
	}
	if task != nil {
		t.taskEvent(*task, "tool_updated", a.Name, "Asked you to publish a new version of the tool "+it.Name)
	}
	t.emit(c.ProjectID, "library", it)
	return fmt.Sprintf("The new version of %s waits for the user in Needs you, because it asks for more than v%s: %s. Until then everyone has v%s. Go on with your work.",
		it.Name, base.Version, strings.Join(u.Reasons, "; "), base.Version), nil
}

// madeVersion: the agent's run knows this version, so it can go on from it.
func (t *Team) madeVersion(agentID, versionID int64) {
	t.mu.Lock()
	defer t.mu.Unlock()
	if ar, ok := t.active[agentID]; ok {
		ar.toolVersions = append(slices.Clone(ar.toolVersions), versionID)
		t.active[agentID] = ar
	}
}

// dropToolUpdate forgets the tool's version that waits for the user, with its files.
func (t *Team) dropToolUpdate(itemID int64) error {
	u, err := t.st.ToolUpdateOf(itemID)
	if errors.Is(err, store.ErrNotFound) {
		return nil
	} else if err != nil {
		return err
	}
	os.RemoveAll(u.Dir)
	return t.st.DeleteToolUpdate(u.ID)
}

// DecideToolUpdate: the user publishes or declines the version that waits. The agent hears of it.
func (t *Team) DecideToolUpdate(itemID int64, publish bool) (store.LibraryVersion, error) {
	var v store.LibraryVersion
	t.work.Lock()
	defer t.work.Unlock()
	u, err := t.st.ToolUpdateOf(itemID)
	if err != nil {
		return v, err
	}
	it, err := t.st.GetLibraryItem(itemID)
	if err != nil {
		return v, err
	}
	said := fmt.Sprintf("The user declined the new version of the tool %s; the one in use stays.", it.Name)
	if publish {
		if v, err = t.lib.PublishToolUpdate(u); err != nil {
			return v, err
		}
		t.madeVersion(u.AgentID, v.ID)
		said = fmt.Sprintf("The user published your new version of the tool %s: v%s.", it.Name, v.Version)
	}
	if err := t.dropToolUpdate(itemID); err != nil {
		return v, err
	}
	if u.AgentID != 0 {
		if err := t.note(u.ProjectID, u.AgentID, said, publish); err != nil {
			log.Printf("library: %s: %v", it.Name, err)
		}
	}
	t.emit(u.ProjectID, "library", it)
	return v, nil
}

// ReportToolProblem is the report_tool_problem tool.
func (t *Team) ReportToolProblem(c mcp.Caller, name, problem string) (string, error) {
	name, problem = strings.TrimSpace(name), strings.TrimSpace(problem)
	switch {
	case name == "" || problem == "":
		return "", errors.New("tool and problem are required")
	case utf8.RuneCountInString(problem) > 4000:
		return "", errors.New("problem: at most 4000 characters")
	case t.lib == nil:
		return "", errors.New("the library is not available")
	}
	t.work.Lock()
	defer t.work.Unlock()
	it, err := t.st.FindLibraryItem(store.KindTool, name)
	if errors.Is(err, store.ErrNotFound) || err == nil && it.Status != store.ItemPublished {
		return "", fmt.Errorf("there is no tool %q in the Library", name)
	} else if err != nil {
		return "", err
	}
	if on, err := t.usesTool(c.ProjectID, it); err != nil {
		return "", err
	} else if !on {
		return "", fmt.Errorf("this project does not use %s", name)
	}
	owner, ok := t.toolOwner(it)
	if !ok || owner.ID == c.ProjectID {
		versions, err := t.st.ListLibraryVersions(it.ID)
		if err != nil || len(versions) == 0 {
			return "", errors.Join(errors.New("its files are missing"), err)
		}
		how := ""
		if c.TaskID == 0 {
			how = "Repair it on a task (start_task), not here in chat. "
		}
		if owner.ID == c.ProjectID && ok {
			return how + "This project is where it is made: repair it here, then publish it with propose_library_item under the same name.", nil
		}
		return how + fmt.Sprintf("You repair it: copy its files from %s to a new folder of yours (then chmod -R u+w), change them, add the case that failed to %s, and "+
			"call propose_library_item with the same name and entry and all the files. When the test passes and it asks for nothing new, every project gets it at once. Then delete your copy.",
			versions[0].Dir, library.TestFile), nil
	}
	if task := t.callerTask(c.TaskID); task != nil && task.RequestID != nil {
		return "", fmt.Errorf("you are doing work another project asked for; go on without %s and say in your report what is wrong with it", name)
	}
	open, err := t.st.OpenRequestsTo(owner.ID)
	if err != nil {
		return "", err
	}
	title := clipTo("Repair "+it.Name+": "+firstLine(problem, 150), 200)
	n := 0
	for _, r := range open {
		if r.Kind != store.RequestWork || r.Status != store.ReqApproved {
			continue
		}
		n++
		if r.FromProject == c.ProjectID && r.Title == title {
			return "", fmt.Errorf("%s already has this from you as %s", owner.Name, r.Ref())
		}
	}
	if n >= maxToolReports {
		return "", fmt.Errorf("%s already has %d problems to solve; go on without the tool and try again later", owner.Name, n)
	}
	r := store.ProjectRequest{Kind: store.RequestWork, FromProject: c.ProjectID, FromAgent: &c.AgentID, ToProject: owner.ID, Status: store.ReqPending, Title: title,
		Text: fmt.Sprintf("An agent that uses the tool %s found a problem with it:\n\n%s\n\nRepair it, add the case to %s, and publish the new version before you report.", it.Name, problem, library.TestFile)}
	if _, ok, err := t.rootOf(owner.ID); err != nil || !ok {
		return "", errors.Join(fmt.Errorf("%s has no lead to receive it", owner.Name), err)
	}
	if c.TaskID != 0 {
		r.FromTask = &c.TaskID
	}
	if err := t.st.AddProjectRequest(&r); err != nil {
		return "", err
	}
	task, err := t.startRequestedWork(&r)
	if err != nil {
		return "", err
	}
	t.Kick(owner.ID)
	said := fmt.Sprintf("%s has it as %s.", owner.Name, task.Ref())
	if owner.Paused {
		said += " Its team is stopped now: it starts on it when the user starts the team, so finish without the tool if you can."
	}
	return said + waitHint(c.TaskID), nil
}

// toolProjectTurn: what the lead of a tool project has to know about publishing; "" elsewhere.
func (t *Team) toolProjectTurn(p store.Project, isRoot bool) string {
	if !p.IsTool || !isRoot || t.lib == nil {
		return ""
	}
	tools, err := t.st.ToolsFrom(p.ID)
	if err != nil {
		log.Printf("project %d: its tools: %v", p.ID, err)
	}
	has := "nothing is published yet"
	if len(tools) > 0 {
		var names []string
		for _, it := range tools {
			names = append(names, it.Name)
		}
		has = "published: " + strings.Join(names, ", ")
	}
	return "This project is a tool that agents of other projects use (" + has + "). When a task changed what the tool ships, publish it with propose_library_item " +
		"(kind tool, always the same name and entry, every file it needs to run, " + library.TestFile + " included) before you report the task. Problems other projects have with it come to you as tasks."
}

// toolNotPublished: a tool project's lead reports code that nobody gets yet. Said once per run: maybe the tool itself did not change.
func (t *Team) toolNotPublished(c mcp.Caller, task store.Task) error {
	p, err := t.st.GetProject(task.ProjectID)
	if err != nil || !p.IsTool || t.lib == nil || len(t.treeCode(task.ID)) == 0 {
		return err
	}
	if done, err := t.st.ToolWorkSince(p.ID, task.CreatedAt); err != nil || done {
		return err
	}
	t.mu.Lock()
	defer t.mu.Unlock()
	ar, ok := t.active[c.AgentID]
	if !ok || ar.runID != c.RunID || ar.toolAsked {
		return nil
	}
	ar.toolAsked = true
	t.active[c.AgentID] = ar
	return errors.New("the code changed but the tool was not published: other projects still have the old one. Publish it with propose_library_item, then report. If nothing the tool ships changed, report again")
}

// OrderTool gives a project's root lead the task of making a tool the assistant found worth having. It ends as a proposal
// the user publishes; the task itself needs no review when it leaves nothing behind (onlyMadeTool).
func (t *Team) OrderTool(projectID int64, by, name, description string) (store.Task, error) {
	t.work.Lock()
	defer t.work.Unlock()
	p, err := t.st.GetProject(projectID)
	if err != nil {
		return store.Task{}, err
	}
	if p.Paused {
		return store.Task{}, fmt.Errorf("the team of %s is stopped; suggest it instead", p.Name)
	}
	if _, err := t.st.FindLibraryItem(store.KindTool, name); err == nil {
		return store.Task{}, fmt.Errorf("a tool named %q exists already", name)
	} else if !errors.Is(err, store.ErrNotFound) {
		return store.Task{}, err
	}
	root, ok, err := t.rootOf(projectID)
	if err != nil {
		return store.Task{}, err
	}
	if !ok {
		return store.Task{}, fmt.Errorf("%s has no lead", p.Name)
	}
	dir := "tmp-tool-" + name
	task := store.Task{ProjectID: projectID, AssigneeID: root.ID, Title: "Make the tool " + name, Description: description + fmt.Sprintf("\n\nBuild it in the folder %s: the script and %s. "+
		"The test must run anywhere, without keys and without this project's files. Take what differs from one use to the next as arguments, and never write a password or a key in it. "+
		"Then propose it with propose_library_item, and delete the folder with delete_files. Change nothing else in the project.", dir, library.TestFile)}
	if err := t.st.CreateTask(&task); err != nil {
		return task, err
	}
	t.taskEvent(task, "created", by, "Asked for by "+by)
	t.emit(projectID, "task", task)
	t.Kick(projectID)
	return task, nil
}

// onlyMadeTool: the task proposed a tool and none of the code it wrote is still there: there is nothing to review but the
// proposal, which has its own card.
func (t *Team) onlyMadeTool(taskID int64, code []string) bool {
	if made, err := t.st.ToolFromTask(taskID); err != nil || !made {
		return false
	}
	for _, path := range code {
		if !filepath.IsAbs(path) {
			return false
		}
		if _, err := os.Lstat(path); !errors.Is(err, os.ErrNotExist) {
			return false
		}
	}
	return true
}
