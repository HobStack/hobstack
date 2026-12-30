package assistant

// changes_work.go: the assistant works in the projects: it creates and deletes them, writes to agents, answers their
// questions and acts on tasks as the user's buttons do. Same model as changes.go. Only deleting a task and creating a
// project can be undone; a card on a task keeps the state it was proposed on, so an old card never decides on new work.

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"unicode/utf8"

	"hobstack/internal/models"
	"hobstack/internal/setup"
	"hobstack/internal/store"
)

const (
	opMessage  = "message"      // POST /api/agents/{id}/messages
	opAnswer   = "answer"       // POST /api/questions/{id}/answer
	opComment  = "comment"      // POST /api/tasks/{id}/comments
	opDecide   = "decide"       // POST /api/tasks/{id}/decide
	opMove     = "move"         // POST /api/tasks/{id}/move
	opStop     = "stop_task"    // POST /api/tasks/{id}/stop
	opResume   = "resume_task"  // POST /api/tasks/{id}/resume
	opTaskDel  = "delete_task"  // DELETE /api/tasks/{id}; Undo = POST .../restore
	opProjAdd  = "add_project"  // POST /api/projects or /api/projects/setup; CreatedID = the project
	opProjDel  = "drop_project" // DELETE /api/projects/{id}
	maxMessage = 10000          // as the routes
	maxText    = 4000
)

// noUndoOps: what cannot be taken back
var noUndoOps = []string{opMessage, opFar, opAnswer, opComment, opDecide, opMove, opStop, opResume, opProjDel, opAction, opIdea, opQuestion}

func noUndo(ops []op) bool {
	return slices.ContainsFunc(ops, func(o op) bool {
		if _, ok := addedHook(o); ok {
			return false
		}
		return slices.Contains(noUndoOps, o.Kind)
	})
}

// textArg: a required text argument with its limit
func textArg(args map[string]any, key string, max int) (string, error) {
	s := argString(args, key)
	if s == "" {
		return "", fmt.Errorf("%s is required", key)
	}
	if utf8.RuneCountInString(s) > max {
		return "", fmt.Errorf("%s is too long (%d characters at most)", key, max)
	}
	return s, nil
}

// findTask: "T-12", "12" or "#12" in the project
func (m *Manager) findTask(p store.Project, arg any) (store.Task, error) {
	var ref string
	switch v := arg.(type) {
	case string:
		ref = strings.TrimSpace(v)
	case float64:
		ref = strconv.FormatInt(int64(v), 10)
	}
	n, err := strconv.Atoi(strings.TrimPrefix(strings.TrimPrefix(strings.ToUpper(ref), "#"), "T-"))
	if err == nil {
		tasks, err := m.d.DB.ListTasks(p.ID)
		if err != nil {
			return store.Task{}, err
		}
		for _, t := range tasks {
			if t.Number == n {
				return t, nil
			}
		}
	}
	return store.Task{}, fmt.Errorf("no task %q in %s (use its T-number)", ref, p.Name)
}

// taskState: what a decision on the task was proposed on
func taskState(t store.Task) map[string]any {
	return normalizeMap(map[string]any{"status": t.Status, "reviewStage": t.ReviewStage, "stageId": t.StageID, "result": t.Result,
		"outcome": t.Outcome, "verified": t.Verified, "notDone": t.NotDone, "sendBacks": t.SendBacks})
}

// state: what the card's text describes, read again at Apply. A different one means the card is old: the thing changed,
// or its id now belongs to another agent or question (SQLite uses ids again after a delete).
func (m *Manager) state(o op) (map[string]any, error) {
	switch o.Kind {
	case opMessage:
		a, err := m.d.DB.GetAgent(o.AgentID)
		if err != nil || a.Deleted {
			return nil, errors.New("the agent no longer exists")
		}
		return normalizeMap(map[string]any{"project": a.ProjectID, "name": a.Name, "created": a.CreatedAt}), nil
	case opAnswer:
		q, err := m.d.DB.GetQuestion(o.ItemID)
		if err != nil {
			return nil, errors.New("the question no longer exists")
		}
		return normalizeMap(map[string]any{"project": q.ProjectID, "agent": q.AgentID, "text": q.Text, "status": q.Status, "created": q.CreatedAt}), nil
	case opDecide, opMove, opTaskDel:
		t, err := m.d.DB.GetTask(o.TaskID)
		if err != nil {
			return nil, errors.New("the task no longer exists")
		}
		st := taskState(t)
		if o.Kind == opTaskDel {
			tree, err := m.d.DB.TaskTree(t.ID)
			if err != nil {
				return nil, err
			}
			st["tasks"] = float64(len(tree))
		}
		return st, nil
	case opProjDel:
		c, err := m.projectCounts(o.ProjectID)
		return normalizeMap(map[string]any{"agents": c.agents, "tasks": c.tasks, "deletedTasks": c.archived}), err
	}
	return nil, nil
}

// keepErr: Apply was refused for now and nothing happened, so the card keeps waiting
type keepErr struct{ error }

type projectCounts struct{ agents, tasks, open, archived int }

func (m *Manager) projectCounts(id int64) (c projectCounts, err error) {
	agents, err := m.d.DB.ListAgents(id)
	if err != nil {
		return c, err
	}
	tasks, err := m.d.DB.ListTasks(id)
	if err != nil {
		return c, err
	}
	archived, err := m.d.DB.CountArchivedRoots(id)
	if err != nil {
		return c, err
	}
	c = projectCounts{agents: len(agents), tasks: len(tasks), archived: archived}
	for _, t := range tasks {
		if t.Status != store.StatusDone {
			c.open++
		}
	}
	return c, nil
}

func (m *Manager) planWork(p store.Project, tool string, args map[string]any) (planned, error) {
	switch tool {
	case "message_agent":
		return m.planMessage(p, args)
	case "answer_question":
		return m.planAnswer(p, args)
	case "delete_project":
		return m.planDeleteProject(p)
	}
	t, err := m.findTask(p, args["task"])
	if err != nil {
		return planned{}, err
	}
	o := op{ProjectID: p.ID, TaskID: t.ID, Body: map[string]any{}}
	out := planned{project: p.ID, changes: []Change{{Label: "Task", To: t.Ref() + " " + t.Title}}}
	title := ""
	switch tool {
	case "comment_task":
		text, err := textArg(args, "text", maxText)
		if err != nil {
			return planned{}, err
		}
		o.Kind, o.Body["text"], out.direct = opComment, text, true
		title = "Comment on " + t.Ref()
		out.changes = append(out.changes, Change{Label: "Comment", To: text, Full: true})
	case "stop_task", "resume_task":
		if tool == "stop_task" {
			if t.Stopped {
				return planned{project: p.ID}, nil
			}
			if t.Status != store.StatusQueued && t.Status != store.StatusInProgress {
				return planned{}, fmt.Errorf("%s is not being worked on (it is %s)", t.Ref(), t.Status)
			}
			o.Kind, title = opStop, "Stop "+t.Ref()
		} else {
			if !t.Stopped && len(t.After) == 0 { // a task that waits for others can be let to start now
				return planned{}, fmt.Errorf("%s is not stopped", t.Ref())
			}
			o.Kind, title = opResume, "Resume "+t.Ref()
			if t.Held {
				title = "Approve " + t.Ref()
			} else if !t.Stopped {
				title = "Start " + t.Ref() + " without waiting for the tasks before it"
			}
		}
		out.direct = !t.Held // the OK a held task waits for is the user's: only when they asked for it
	case "decide_task":
		title, err = m.planDecide(p, t, args, &o, &out)
	case "move_task":
		title, err = m.planMove(p, t, args, &o, &out)
	case "delete_task":
		tree, terr := m.d.DB.TaskTree(t.ID)
		if terr != nil {
			return planned{}, terr
		}
		o.Kind, title = opTaskDel, "Delete "+t.Ref()
		if n := len(tree) - 1; n > 0 {
			out.changes = append(out.changes, Change{Label: "Sub-tasks", To: count(n, "sub-task", "sub-tasks") + " deleted with it"})
		}
	}
	if err != nil {
		return planned{}, err
	}
	out.title = title + " (" + p.Name + ")"
	if o.Before, err = m.state(o); err != nil {
		return planned{}, err
	}
	out.ops = []op{o}
	return out, nil
}

func count(n int, one, many string) string {
	if n == 1 {
		return "1 " + one
	}
	return fmt.Sprintf("%d %s", n, many)
}

// planDecide: accept or send back, only while the decision is the user's (the board's own rule: userDecides)
func (m *Manager) planDecide(p store.Project, t store.Task, args map[string]any, o *op, out *planned) (string, error) {
	raw, err := m.api("GET", fmt.Sprintf("/api/projects/%d", p.ID), nil)
	if err != nil {
		return "", err
	}
	var view struct {
		UserDecides []int64 `json:"userDecides"`
	}
	if err := json.Unmarshal(raw, &view); err != nil {
		return "", err
	}
	if !slices.Contains(view.UserDecides, t.ID) {
		return "", fmt.Errorf("%s does not wait for the user's decision (it is %s)", t.Ref(), t.Status)
	}
	feedback := argString(args, "feedback")
	if utf8.RuneCountInString(feedback) > maxText {
		return "", fmt.Errorf("feedback is too long (%d characters at most)", maxText)
	}
	o.Kind = opDecide
	title := ""
	switch argString(args, "decision") {
	case "accept":
		// the agents wait for these answers; accepting here would leave them without one
		ds, err := m.d.DB.ListDecisions(t.ID)
		if err != nil {
			return "", err
		}
		for _, d := range ds {
			if d.AnsweredAt == nil {
				return "", fmt.Errorf("%s asks the user to choose (%s): open the task (id %d) so they answer there", t.Ref(), cut(d.Question, 200), t.ID)
			}
		}
		o.Body["action"], title = "accept", "Accept "+t.Ref()
	case "send_back":
		if feedback == "" {
			return "", errors.New("feedback is required to send a task back: what to change")
		}
		o.Body["action"], title = "send_back", "Send back "+t.Ref()
	default:
		return "", errors.New("decision must be accept or send_back")
	}
	if feedback != "" {
		o.Body["feedback"] = feedback
		out.changes = append(out.changes, Change{Label: "Feedback", To: feedback, Full: true})
	}
	return title, nil
}

// planMove: Queued, Done or one of the project's own columns, as a drag on the board
func (m *Manager) planMove(p store.Project, t store.Task, args map[string]any, o *op, out *planned) (string, error) {
	want := argString(args, "to")
	stages, err := m.d.DB.ListStages(p.ID)
	if err != nil {
		return "", err
	}
	to, name := "", ""
	names := []string{"Queued", "Done"}
	for _, s := range stages {
		names = append(names, s.Name)
		if strings.EqualFold(s.Name, want) {
			to, name = fmt.Sprintf("stage:%d", s.ID), s.Name
		}
	}
	if to == "" {
		switch strings.ToLower(want) {
		case "queued":
			to, name = "queued", "Queued"
		case "done":
			to, name = "done", "Done"
		default:
			return "", fmt.Errorf("tasks can be moved to: %s", strings.Join(names, ", "))
		}
	}
	if t.Status == store.StatusInProgress {
		return "", fmt.Errorf("an agent is working on %s; wait for it or stop the task first", t.Ref())
	}
	if to == "queued" && t.Held && t.StageID == nil {
		return "", fmt.Errorf("%s waits in Queued for the user's OK: resume_task approves it, when they asked for that", t.Ref())
	}
	stopped := t.Status == store.StatusQueued && t.StageID == nil && t.Stopped // Queued resumes it
	if to == "queued" && t.Status == store.StatusQueued && t.StageID == nil && !stopped || to == "done" && t.Status == store.StatusDone ||
		t.Status == store.StatusQueued && t.StageID != nil && to == fmt.Sprintf("stage:%d", *t.StageID) {
		return "", fmt.Errorf("%s is already in %s", t.Ref(), name)
	}
	// Done from Review is a decision: decide_task has its checks (whose it is, the choices the user still has to make)
	if to == "done" && t.Status == store.StatusReview {
		return "", fmt.Errorf("%s waits for a decision: use decide_task when it is the user's; otherwise open the task (id %d) and let them decide", t.Ref(), t.ID)
	}
	reason := argString(args, "reason")
	if to == "done" && t.Status == store.StatusBlocked && reason != "" {
		return "", fmt.Errorf("leave the reason out: it is not kept when a blocked task moves to Done; use comment_task to say it")
	}
	if utf8.RuneCountInString(reason) > maxText {
		return "", fmt.Errorf("reason is too long (%d characters at most)", maxText)
	}
	if reason == "" && to != "done" && (t.Status == store.StatusReview || t.Status == store.StatusDone) {
		return "", fmt.Errorf("a reason is required to move %s back: what to change", t.Ref())
	}
	from := map[string]string{store.StatusQueued: "Queued", store.StatusReview: "Review", store.StatusDone: "Done", store.StatusBlocked: "Blocked"}[t.Status]
	for _, s := range stages {
		if t.StageID != nil && *t.StageID == s.ID && t.Status == store.StatusQueued {
			from = s.Name
		}
	}
	o.Kind = opMove
	o.Body["to"], o.Body["reason"] = to, reason
	out.changes = append(out.changes, Change{Label: "Column", From: from, To: name})
	if reason != "" {
		out.changes = append(out.changes, Change{Label: "Reason", To: reason, Full: true})
	}
	return "Move " + t.Ref() + " to " + name, nil
}

func (m *Manager) planMessage(p store.Project, args map[string]any) (planned, error) {
	text, err := textArg(args, "text", maxMessage)
	if err != nil {
		return planned{}, err
	}
	agents, err := m.d.DB.ListAgents(p.ID)
	if err != nil {
		return planned{}, err
	}
	var a store.Agent
	if who := argString(args, "agent"); who != "" {
		var ok bool
		if a, ok = agentNamed(agents, who); !ok {
			return planned{}, fmt.Errorf("no agent named %q in %s; agents: %s", who, p.Name, agentNames(agents))
		}
	} else {
		var roots []store.Agent
		for _, x := range agents {
			if x.ParentID == nil && !x.Detached {
				roots = append(roots, x)
			}
		}
		if len(roots) != 1 {
			return planned{}, fmt.Errorf("say which agent: %s has %s (%s)", p.Name, count(len(roots), "root lead", "root leads"), agentNames(roots))
		}
		a = roots[0]
	}
	if a.Detached {
		return planned{}, fmt.Errorf("%s is detached from the team, so it gets no messages; link it back first", a.Name)
	}
	if a.ParentID != nil {
		return planned{}, fmt.Errorf("%s is not a root lead: only root leads get messages. Leave agent empty to write to the project's lead, "+
			"which passes the work on; about a task of %s, use comment_task", a.Name, a.Name)
	}
	o := op{Kind: opMessage, ProjectID: p.ID, AgentID: a.ID, Body: map[string]any{"text": text}, Follow: args["follow"] != false}
	if o.Before, err = m.state(o); err != nil {
		return planned{}, err
	}
	return planned{title: "Message " + a.Name + " (" + p.Name + ")", project: p.ID, direct: true,
		ops:     []op{o},
		changes: []Change{{Label: "To", To: a.Name}, {Label: "Message", To: text, Full: true}}}, nil
}

func (m *Manager) planAnswer(p store.Project, args map[string]any) (planned, error) {
	text, err := textArg(args, "answer", maxText)
	if err != nil {
		return planned{}, err
	}
	open, err := m.d.DB.ListOpenQuestions(p.ID)
	if err != nil {
		return planned{}, err
	}
	id := int64(toFloat(args["question"]))
	for _, q := range open {
		if q.ID != id {
			continue
		}
		who := "an agent"
		if a, err := m.d.DB.GetAgent(q.AgentID); err == nil {
			who = a.Name
		}
		o := op{Kind: opAnswer, ProjectID: p.ID, ItemID: q.ID, Body: map[string]any{"text": text}}
		if o.Before, err = m.state(o); err != nil {
			return planned{}, err
		}
		changes := []Change{{Label: "Question", To: q.Text}}
		if len(q.Options) > 0 {
			changes = append(changes, Change{Label: "Its options", To: strings.Join(q.Options, " · ")})
		}
		return planned{title: "Answer " + who + " (" + p.Name + ")", project: p.ID, ops: []op{o},
			changes: append(changes, Change{Label: "Answer", To: text, Full: true})}, nil
	}
	return planned{}, fmt.Errorf("no open question with id %d in %s (get_project lists them)", id, p.Name)
}

// ---- projects ----

const askNewProject = "Always asks you: a new project can create folders on this computer"
const askDeleteProject = "Always asks you: its tasks, chats, memory and files in HobStack are deleted for good. The working folders on disk stay"

// planCreateProject: the project and its team in one step. Without agents: one named Lead, as a project made by hand.
func (m *Manager) planCreateProject(args map[string]any) (planned, error) {
	prop := setup.Proposal{Name: argString(args, "name"), Goal: argString(args, "goal"), Context: argString(args, "context")}
	category := argString(args, "category")
	if utf8.RuneCountInString(category) > 40 {
		return planned{}, errors.New("category is too long (40 characters at most)")
	}
	if err := m.nameFree(prop.Name); err != nil {
		return planned{}, err
	}
	folders, err := objects(args, "folders")
	if err != nil {
		return planned{}, err
	}
	for _, f := range folders {
		path := argString(f, "path")
		if path != "" && !filepath.IsAbs(path) && path != "~" && !strings.HasPrefix(path, "~/") {
			return planned{}, fmt.Errorf("the folder %q must be an absolute path, e.g. /Users/you/project or ~/project", path)
		}
		prop.Folders = append(prop.Folders, setup.ProposedFolder{Path: path, Name: argString(f, "name"), Context: argString(f, "context")})
	}
	if err := separateFolders(prop.Folders); err != nil {
		return planned{}, err
	}
	agents, err := objects(args, "agents")
	if err != nil {
		return planned{}, err
	}
	for _, a := range agents {
		model := argString(a, "model")
		if model == "" {
			model = DefaultModel
		} else if !models.Valid(model) {
			return planned{}, fmt.Errorf("unknown model %q; use one of: %s", model, modelIDs())
		}
		lead := argString(a, "lead")
		if noOne(lead) {
			lead = ""
		}
		prop.Agents = append(prop.Agents, setup.ProposedAgent{Name: argString(a, "name"), Role: argString(a, "role"), Model: model,
			ReportsTo: lead, Responsibilities: argString(a, "responsibilities"), Folder: argString(a, "folder"), Tools: []string{}})
	}
	check := prop // the checks fill names in, also for the default team
	check.Folders = slices.Clone(prop.Folders)
	check.Agents = slices.Clone(prop.Agents)
	if len(check.Agents) == 0 {
		check.Agents = []setup.ProposedAgent{{Name: "Lead", Role: "Lead", Model: DefaultModel}}
	}
	if err := setup.ValidateProposal(&check, false, nil); err != nil {
		return planned{}, err
	}

	changes := []Change{{Label: "Name", To: check.Name}}
	for _, c := range []Change{{Label: "Goal", To: check.Goal}, {Label: "Shared context", To: check.Context}, {Label: "Category", To: category}} {
		if c.To != "" {
			changes = append(changes, c)
		}
	}
	if len(check.Folders) == 0 {
		changes = append(changes, Change{Label: "Folder", To: "a new one in ~/HobStack"})
	}
	for _, f := range check.Folders {
		to := f.Path
		if to == "" {
			to = "a new one in ~/HobStack"
		} else if !folderExists(to) {
			to += " (will be created)"
		}
		changes = append(changes, Change{Label: "Folder " + f.Name, To: to})
		if f.Context != "" {
			changes = append(changes, Change{Label: "Context of folder " + f.Name, To: f.Context})
		}
	}
	for _, a := range check.Agents {
		parts := []string{}
		for _, s := range []string{a.Role, a.Model} {
			if s != "" {
				parts = append(parts, s)
			}
		}
		boss := "reports to you"
		if a.ReportsTo != "" {
			boss = "reports to " + a.ReportsTo
		}
		parts = append(parts, boss)
		if a.Folder != "" {
			parts = append(parts, "works in "+a.Folder)
		}
		changes = append(changes, Change{Label: "Agent " + a.Name, To: strings.Join(parts, " · ")})
		if a.Responsibilities != "" {
			changes = append(changes, Change{Label: a.Name + "'s responsibilities", To: a.Responsibilities})
		}
	}

	o := op{Kind: opProjAdd}
	if len(prop.Agents) == 0 {
		o.Path = "/api/projects" // makes its own Lead
		o.Body = map[string]any{"name": check.Name, "goal": check.Goal, "context": check.Context, "category": category, "folders": check.Folders}
	} else {
		o.Path = "/api/projects/setup"
		o.Body = map[string]any{"proposal": check, "category": category}
	}
	o.Body = normalizeMap(o.Body)
	return planned{title: "Create project " + check.Name, ops: []op{o}, changes: changes, always: askNewProject}, nil
}

func (m *Manager) nameFree(name string) error {
	projects, err := m.d.DB.ListProjects()
	if err != nil {
		return err
	}
	if slices.ContainsFunc(projects, func(p store.Project) bool { return strings.EqualFold(p.Name, name) }) {
		return fmt.Errorf("a project named %s already exists; choose another name", name)
	}
	return nil
}

// separateFolders: no folder twice or inside another one, and none is a file. The route checks it too, but only after it
// started to create them.
func separateFolders(folders []setup.ProposedFolder) error {
	var seen []string
	for _, f := range folders {
		if f.Path == "" {
			continue
		}
		dir := filepath.Clean(expandHome(f.Path))
		if info, err := os.Stat(dir); err == nil && !info.IsDir() {
			return fmt.Errorf("%s is a file, not a folder", f.Path)
		}
		for _, o := range seen {
			sep := string(filepath.Separator)
			if dir == o || strings.HasPrefix(dir, o+sep) || strings.HasPrefix(o, dir+sep) {
				return fmt.Errorf("the folders %s and %s overlap; a project's folders must be separate", o, dir)
			}
		}
		seen = append(seen, dir)
	}
	return nil
}

// objects: a list argument whose items are objects; another shape is refused, not dropped
func objects(args map[string]any, key string) ([]map[string]any, error) {
	v, ok := args[key]
	if !ok || v == nil {
		return nil, nil
	}
	list, ok := v.([]any)
	if !ok {
		return nil, fmt.Errorf("%s must be a list of objects", key)
	}
	var out []map[string]any
	for _, x := range list {
		o, ok := x.(map[string]any)
		if !ok {
			return nil, fmt.Errorf("%s must be a list of objects", key)
		}
		out = append(out, o)
	}
	return out, nil
}

func expandHome(path string) string {
	if rest, ok := strings.CutPrefix(path, "~"); ok {
		if home, err := os.UserHomeDir(); err == nil {
			return filepath.Join(home, rest)
		}
	}
	return path
}

func folderExists(path string) bool {
	info, err := os.Stat(expandHome(path))
	return err == nil && info.IsDir()
}

func (m *Manager) planDeleteProject(p store.Project) (planned, error) {
	c, err := m.projectCounts(p.ID)
	if err != nil {
		return planned{}, err
	}
	o := op{Kind: opProjDel, ProjectID: p.ID}
	if o.Before, err = m.state(o); err != nil {
		return planned{}, err
	}
	lost := count(c.agents, "agent", "agents") + ", " + count(c.tasks, "task", "tasks")
	if c.open > 0 {
		lost += fmt.Sprintf(" (%d not done)", c.open)
	}
	if c.archived > 0 {
		lost += fmt.Sprintf(", %d in Deleted", c.archived)
	}
	changes := []Change{{Label: "Deleted", To: lost}}
	for _, f := range p.Folders {
		changes = append(changes, Change{Label: "Stays on disk", To: f.Path})
	}
	return planned{title: "Delete project " + p.Name, project: p.ID, always: askDeleteProject,
		ops: []op{o}, changes: changes}, nil
}

// ---- Apply / Undo ----

func isWork(kind string) bool {
	return kind == opTaskDel || kind == opProjAdd || kind != opAction && slices.Contains(noUndoOps, kind)
}

func (m *Manager) applyWork(o *op) error {
	task := fmt.Sprintf("/api/tasks/%d", o.TaskID)
	if o.Before != nil {
		now, err := m.state(*o)
		if err != nil {
			return err
		}
		if !equal(now, o.Before) {
			return errors.New("it changed since this was proposed, so nothing was done; look at it again")
		}
	}
	post := func(path string) error {
		_, err := m.api("POST", path, o.Body)
		return err
	}
	switch o.Kind {
	case opMessage:
		out, err := m.api("POST", fmt.Sprintf("/api/agents/%d/messages", o.AgentID), o.Body)
		o.CreatedID = idOf(out)
		return err
	case opAnswer:
		out, err := m.api("POST", fmt.Sprintf("/api/questions/%d/answer", o.ItemID), o.Body)
		var v struct {
			TaskRef string `json:"taskRef"`
		}
		if json.Unmarshal(out, &v) == nil && v.TaskRef != "" {
			o.Result = "the conversation goes on in " + v.TaskRef
		}
		return err
	case opComment:
		return post(task + "/comments")
	case opDecide:
		return post(task + "/decide")
	case opMove:
		return post(task + "/move")
	case opStop:
		return post(task + "/stop")
	case opResume:
		return post(task + "/resume")
	case opTaskDel:
		_, err := m.api("DELETE", task, nil)
		return err
	case opProjDel:
		if _, err := m.api("DELETE", fmt.Sprintf("/api/projects/%d", o.ProjectID), nil); err != nil {
			return keepErr{err} // the team works: stop it, then Apply again
		}
		return nil
	case opProjAdd:
		name := argString(o.Body, "name")
		if prop, ok := o.Body["proposal"].(map[string]any); ok {
			name = argString(prop, "name")
		}
		if err := m.nameFree(name); err != nil {
			return err
		}
		out, err := m.api("POST", o.Path, o.Body)
		if err != nil {
			return err
		}
		o.CreatedID = idOf(out)
		o.Result = fmt.Sprintf("the new project has id %d", o.CreatedID)
		if made, err := m.d.DB.ProjectFootprint(o.CreatedID); err == nil {
			o.After = map[string]any{"made": made}
		}
		return nil
	}
	return fmt.Errorf("unknown change %q", o.Kind)
}

func (m *Manager) canUndoWork(o op) error {
	switch o.Kind {
	case opTaskDel:
		if t, err := m.d.DB.GetTask(o.TaskID); err != nil || t.Status != store.StatusArchived {
			return errors.New("the task is no longer deleted")
		}
		return nil
	case opProjAdd:
		used, err := m.d.DB.ProjectUsed(o.CreatedID)
		if err != nil {
			return err
		}
		if used {
			return errors.New("the project already has tasks, messages or runs; delete it from its settings if you no longer want it")
		}
		now, err := m.d.DB.ProjectFootprint(o.CreatedID)
		if err != nil {
			return err
		}
		if now != o.After["made"] {
			return errors.New("the project was changed since; delete it from its settings if you no longer want it")
		}
		return nil
	}
	return errors.New("this can't be undone")
}

func (m *Manager) undoWork(o op) error {
	if o.Kind == opTaskDel {
		_, err := m.api("POST", fmt.Sprintf("/api/tasks/%d/restore", o.TaskID), map[string]any{})
		return err
	}
	_, err := m.api("DELETE", fmt.Sprintf("/api/projects/%d", o.CreatedID), nil)
	return err
}

// resultOf: what the applied operations made, for the model ("" = nothing to name)
func resultOf(ops []op) string {
	var out []string
	for _, o := range ops {
		if o.Result != "" {
			out = append(out, o.Result)
		}
	}
	return strings.Join(out, "; ")
}

// goOn starts a run that continues with the card's `then` after the user's Apply. The chat shows a quiet row; the
// instruction goes only into the turn.
func (m *Manager) goOn(v BatchView, page Page) {
	row, about := fmt.Sprintf("Going on after #%d: %s", v.ID, v.Then), int64(0)
	if isSuggestion(v.AssistantBatch) {
		row, about = "You said yes: "+v.Title, v.ID
	} else if about, _ = m.d.DB.BatchAbout(v.ID); about != 0 { // a step of an accepted suggestion
		row = "You approved: " + v.Title
	}
	m.goOnWith(row, about,
		fmt.Sprintf("The user applied your card #%d (%s). Go on with what you said comes next: %s", v.ID, m.cardName(v.AssistantBatch), v.Then), page)
}

// goOnWith: row is what the chat shows, text what the run gets; about = the suggestion it does, 0 = none.
func (m *Manager) goOnWith(row string, about int64, text string, page Page) {
	if about != 0 {
		text += summaryRule
	}
	data, _ := json.Marshal(page)
	msg := store.AssistantMessage{Role: "event", Text: row, Page: string(data), About: about}
	if err := m.d.DB.AddAssistantMessage(&msg); err != nil {
		return
	}
	m.publish("message", msg)
	msg.Text = text
	m.mu.Lock()
	m.pending = append(m.pending, msg)
	m.held = false
	m.mu.Unlock()
	m.next(false)
}
