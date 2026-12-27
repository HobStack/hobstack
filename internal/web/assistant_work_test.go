package web

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"

	"hobstack/internal/appprefs"
	"hobstack/internal/assistant"
	"hobstack/internal/store"
)

// change runs a change tool and fails the test on an error
func change(t *testing.T, am *assistant.Manager, tool string, args map[string]any) string {
	t.Helper()
	answer, err := am.Change("r", tool, args)
	if err != nil {
		t.Fatalf("%s: %v", tool, err)
	}
	return answer
}

// reviewTask: a task made from the board that waits for the user's decision
func (e *env) reviewTask(t *testing.T, p store.Project, a store.Agent, title string) store.Task {
	t.Helper()
	task := store.Task{ProjectID: p.ID, Title: title, Description: "x", AssigneeID: a.ID, ByUser: true}
	if err := e.st.CreateTask(&task); err != nil {
		t.Fatal(err)
	}
	task.Status, task.ReviewStage, task.Result = store.StatusReview, store.StageLead, "first result"
	if err := e.st.SaveTask(&task); err != nil {
		t.Fatal(err)
	}
	return task
}

func (e *env) lastEvent(t *testing.T, task int64, kind string) store.TaskEvent {
	t.Helper()
	evs, _ := e.st.ListTaskEvents(task)
	for i := len(evs) - 1; i >= 0; i-- {
		if evs[i].Kind == kind {
			return evs[i]
		}
	}
	t.Fatalf("no %s event in %+v", kind, evs)
	return store.TaskEvent{}
}

func (e *env) pausedProject(t *testing.T) store.Project {
	t.Helper()
	p := e.createProject(t, t.TempDir())
	e.do(t, "POST", "/api/projects/"+itoa(p.ID)+"/stop", map[string]any{})
	return p
}

// Which actions wait for Apply, by mode.
func TestAssistantWorkModes(t *testing.T) {
	mode := ""
	e, am := changesEnv(t, &mode)
	p := e.pausedProject(t)
	dev := e.addWorker(t, p.ID, "Pixel")
	calls := map[string]func() map[string]any{
		"message_agent": func() map[string]any { return map[string]any{"agent": "pixel", "text": "hi"} },
		"comment_task":  func() map[string]any { return map[string]any{"task": e.reviewTask(t, p, dev, "a").Ref(), "text": "hi"} },
		"stop_task": func() map[string]any {
			task := store.Task{ProjectID: p.ID, Title: "q", AssigneeID: dev.ID}
			e.st.CreateTask(&task)
			return map[string]any{"task": task.Ref()}
		},
		"decide_task": func() map[string]any {
			return map[string]any{"task": e.reviewTask(t, p, dev, "b").Ref(), "decision": "accept"}
		},
		"move_task": func() map[string]any {
			return map[string]any{"task": e.reviewTask(t, p, dev, "c").Ref(), "to": "Queued", "reason": "redo"}
		},
		"delete_task": func() map[string]any { return map[string]any{"task": e.reviewTask(t, p, dev, "d").Ref()} },
		"answer_question": func() map[string]any {
			q := store.Question{ProjectID: p.ID, AgentID: dev.ID, Text: "Which?"}
			if err := e.st.AddQuestion(&q); err != nil {
				t.Fatal(err)
			}
			return map[string]any{"question": float64(q.ID), "answer": "This one"}
		},
	}
	directInMixed := map[string]bool{"message_agent": true, "comment_task": true, "stop_task": true}
	for _, md := range []string{"", appprefs.AssistantAsk, appprefs.AssistantMixed, appprefs.AssistantDirect} {
		mode = md
		for tool, args := range calls {
			a := args()
			a["project"] = p.Name
			got := strings.HasPrefix(change(t, am, tool, a), "Done")
			if want := md == appprefs.AssistantDirect || md == appprefs.AssistantMixed && directInMixed[tool]; got != want {
				t.Errorf("mode %q, %s: direct = %v, want %v", md, tool, got, want)
			}
		}
	}
	mode = appprefs.AssistantDirect
	for tool, args := range map[string]map[string]any{
		"create_project": {"name": "Shop"}, "delete_project": {"project": p.Name}} {
		if a := change(t, am, tool, args); !strings.Contains(a, "Proposed") {
			t.Errorf("%s in Direct mode: %s", tool, a)
		}
	}
}

func TestAssistantMessageAgent(t *testing.T) {
	mode := appprefs.AssistantDirect
	e, am := changesEnv(t, &mode)
	p := e.pausedProject(t)
	root := e.root(t, p.ID)
	long := strings.Repeat("a long request ", 40)
	id := batchID(t, change(t, am, "message_agent", map[string]any{"project": p.Name, "text": long})) // no agent = the root lead
	msgs, _ := e.st.ListMessages(root.ID)
	if len(msgs) != 1 || msgs[0].Text != strings.TrimSpace(long) || msgs[0].Author != store.AuthorUser || msgs[0].Via != "Kai" {
		t.Fatalf("messages: %+v", msgs)
	}
	b, _ := e.st.GetAssistantBatch(id)
	v := am.View(b)
	if !v.NoUndo || !v.Changes[len(v.Changes)-1].Full {
		t.Fatalf("the card: %+v", v)
	}
	if code, _, body := e.batch(t, id, "undo"); code != 400 || !strings.Contains(body, "can't be undone") {
		t.Fatalf("undo: %d %s", code, body)
	}
	// a message the user writes has no mark
	e.do(t, "POST", "/api/agents/"+itoa(root.ID)+"/messages", map[string]any{"text": "mine"})
	if msgs, _ = e.st.ListMessages(root.ID); msgs[1].Via != "" {
		t.Fatalf("the user's own message: %+v", msgs[1])
	}
	for _, bad := range []map[string]any{{"agent": "Nobody", "text": "x"}, {"text": "  "}, {"text": strings.Repeat("a", 10001)}} {
		bad["project"] = p.Name
		if _, err := am.Change("r", "message_agent", bad); err == nil {
			t.Errorf("accepted %.60v", bad)
		}
	}
	// two roots: the agent must be named
	two := store.Agent{ProjectID: p.ID, Name: "Second", Model: "sonnet"}
	if err := e.st.CreateAgent(&two); err != nil {
		t.Fatal(err)
	}
	if _, err := am.Change("r", "message_agent", map[string]any{"project": p.Name, "text": "x"}); err == nil || !strings.Contains(err.Error(), "Second") {
		t.Fatalf("two roots: %v", err)
	}
}

func TestAssistantTaskActions(t *testing.T) {
	mode := appprefs.AssistantDirect
	e, am := changesEnv(t, &mode)
	p := e.pausedProject(t)
	dev := e.addWorker(t, p.ID, "Pixel")
	status := func(id int64) string { x, _ := e.st.GetTask(id); return x.Status }
	args := func(task store.Task, more map[string]any) map[string]any {
		more["project"], more["task"] = p.Name, task.Ref()
		return more
	}

	a := e.reviewTask(t, p, dev, "Accept me")
	change(t, am, "decide_task", args(a, map[string]any{"decision": "accept"}))
	if status(a.ID) != store.StatusDone || e.lastEvent(t, a.ID, "user_accepted").Text != "You accepted (via Kai)" {
		t.Fatalf("accept: %s %+v", status(a.ID), e.lastEvent(t, a.ID, "user_accepted"))
	}
	if _, err := am.Change("r", "decide_task", args(a, map[string]any{"decision": "accept"})); err == nil {
		t.Fatal("decided a task that is not the user's to decide")
	}

	b := e.reviewTask(t, p, dev, "Send me back")
	if _, err := am.Change("r", "decide_task", args(b, map[string]any{"decision": "send_back"})); err == nil {
		t.Fatal("sent back with no feedback")
	}
	change(t, am, "decide_task", args(b, map[string]any{"decision": "send_back", "feedback": "Note: tests are missing"}))
	if got := e.lastEvent(t, b.ID, "sent_back").Text; status(b.ID) != store.StatusQueued || got != "You sent it back (via Kai): Note: tests are missing" {
		t.Fatalf("send back: %s %q", status(b.ID), got)
	}

	change(t, am, "comment_task", args(b, map[string]any{"text": "Look at T-1 too"}))
	if got := e.lastEvent(t, b.ID, "comment"); got.Text != "You commented (via Kai)" || got.Body != "Look at T-1 too" {
		t.Fatalf("comment: %+v", got)
	}

	change(t, am, "stop_task", args(b, map[string]any{}))
	if x, _ := e.st.GetTask(b.ID); !x.Stopped {
		t.Fatal("not stopped")
	}
	change(t, am, "resume_task", args(b, map[string]any{}))
	if x, _ := e.st.GetTask(b.ID); x.Stopped {
		t.Fatal("not resumed")
	}

	if _, err := am.Change("r", "move_task", args(a, map[string]any{"to": "Queued"})); err == nil || !strings.Contains(err.Error(), "reason") {
		t.Fatalf("reopened with no reason: %v", err)
	}
	if _, err := am.Change("r", "move_task", args(a, map[string]any{"to": "In progress", "reason": "x"})); err == nil {
		t.Fatal("moved to In progress")
	}
	change(t, am, "move_task", args(a, map[string]any{"to": "queued", "reason": "Not ready"}))
	if status(a.ID) != store.StatusQueued {
		t.Fatalf("move: %s", status(a.ID))
	}

	id := batchID(t, change(t, am, "delete_task", args(a, map[string]any{})))
	if status(a.ID) != store.StatusArchived {
		t.Fatalf("delete: %s", status(a.ID))
	}
	if code, _, body := e.batch(t, id, "undo"); code != 200 || status(a.ID) != store.StatusQueued {
		t.Fatalf("restore: %d %s %s", code, body, status(a.ID))
	}
	if _, err := am.Change("r", "comment_task", map[string]any{"project": p.Name, "task": "T-999", "text": "x"}); err == nil {
		t.Fatal("unknown task accepted")
	}
}

// A card proposed on one state is not applied on another one.
func TestAssistantStaleCards(t *testing.T) {
	mode := appprefs.AssistantAsk
	e, am := changesEnv(t, &mode)
	p := e.pausedProject(t)
	dev := e.addWorker(t, p.ID, "Pixel")
	task := e.reviewTask(t, p, dev, "Report")
	args := map[string]any{"project": p.Name, "task": task.Ref(), "decision": "accept"}
	id := batchID(t, change(t, am, "decide_task", args))
	task, _ = e.st.GetTask(task.ID)
	task.Result = "another result"
	e.st.SaveTask(&task)
	_, v, body := e.batch(t, id, "apply")
	if x, _ := e.st.GetTask(task.ID); v.Status != "failed" || !strings.Contains(v.Error, "changed since") || x.Status != store.StatusReview {
		t.Fatalf("applied on a new result: %s %s", x.Status, body)
	}

	// a deleted project's id is used again by a new one: the old card must not touch it
	id = batchID(t, change(t, am, "delete_project", map[string]any{"project": p.Name}))
	if err := e.st.DeleteProject(p.ID); err != nil {
		t.Fatal(err)
	}
	other := e.createProject(t, t.TempDir())
	if other.ID != p.ID {
		t.Skipf("the id was not used again (%d, %d)", p.ID, other.ID)
	}
	if _, v, _ := e.batch(t, id, "apply"); v.Status != "failed" {
		t.Fatalf("applied on another project: %+v", v)
	}
	if _, err := e.st.GetProject(other.ID); err != nil {
		t.Fatal("deleted another project")
	}
}

func TestAssistantAnswerQuestion(t *testing.T) {
	mode := appprefs.AssistantDirect
	e, am := changesEnv(t, &mode)
	p := e.pausedProject(t)
	q := store.Question{ProjectID: p.ID, AgentID: e.root(t, p.ID).ID, Text: "Which provider?"}
	if err := e.st.AddQuestion(&q); err != nil {
		t.Fatal(err)
	}
	args := map[string]any{"project": p.Name, "question": float64(q.ID), "answer": "Stripe"}
	answer := change(t, am, "answer_question", args)
	got, _ := e.st.GetQuestion(q.ID)
	if got.Status != store.QuestionAnswered || got.Answer != "Stripe" || got.TaskID == nil {
		t.Fatalf("question: %+v", got)
	}
	task, _ := e.st.GetTask(*got.TaskID)
	if !strings.Contains(answer, task.Ref()) || e.lastEvent(t, task.ID, "answered").Text != "You answered (via Kai)" {
		t.Fatalf("the answer names the task: %q, event %+v", answer, e.lastEvent(t, task.ID, "answered"))
	}
	if ev := e.lastEvent(t, task.ID, "asked"); strings.Contains(ev.Text, "via Kai") {
		t.Fatalf("the agent's own event is marked: %+v", ev)
	}
	if _, err := am.Change("r", "answer_question", args); err == nil {
		t.Fatal("answered twice")
	}
}

func TestAssistantCreateProject(t *testing.T) {
	mode := appprefs.AssistantDirect
	e, am := changesEnv(t, &mode)
	dir := filepath.Join(t.TempDir(), "shop")
	id := batchID(t, change(t, am, "create_project", map[string]any{"name": "Shop", "goal": "Sell", "category": "Work",
		"folders": []any{map[string]any{"path": dir, "name": "app"}},
		"agents": []any{
			map[string]any{"name": "Mara", "role": "Lead", "model": "opus"},
			map[string]any{"name": "Pixel", "role": "Frontend", "lead": "Mara", "folder": "app"},
		}}))
	if _, err := os.Stat(dir); err == nil {
		t.Fatal("the folder was created before Apply")
	}
	code, v, body := e.batch(t, id, "apply")
	if code != 200 || v.Status != "applied" || v.ProjectName != "Shop" {
		t.Fatalf("apply: %d %s", code, body)
	}
	p, err := e.st.GetProject(v.ProjectID)
	agents, _ := e.st.ListAgents(v.ProjectID)
	if err != nil || p.Category != "Work" || p.Folders[0].Path != dir || len(agents) != 2 || agents[1].ParentID == nil || *agents[1].ParentID != agents[0].ID {
		t.Fatalf("%v %+v %+v", err, p, agents)
	}
	// Undo is refused once there is work in it, then removes the project and keeps the folder
	task := store.Task{ProjectID: p.ID, Title: "x", AssigneeID: agents[0].ID}
	e.st.CreateTask(&task)
	if code, _, body := e.batch(t, id, "undo"); code != 400 || !strings.Contains(body, "already has tasks") {
		t.Fatalf("undo with a task: %d %s", code, body)
	}
	id = batchID(t, change(t, am, "create_project", map[string]any{"name": "Empty", "folders": []any{map[string]any{"path": dir + "2"}}}))
	_, v, body = e.batch(t, id, "apply")
	if agents, _ := e.st.ListAgents(v.ProjectID); len(agents) != 1 || agents[0].Name != "Lead" {
		t.Fatalf("default team: %s %+v", body, agents)
	}
	if code, _, body := e.batch(t, id, "undo"); code != 200 {
		t.Fatalf("undo: %d %s", code, body)
	}
	if _, err := e.st.GetProject(v.ProjectID); err == nil {
		t.Fatal("the project is still there")
	}
	if _, err := os.Stat(dir + "2"); err != nil {
		t.Fatal("the folder on disk must stay")
	}
	for _, bad := range []map[string]any{{"name": " "}, {"name": "X", "folders": []any{map[string]any{"path": "relative/path"}}},
		{"name": "X", "agents": []any{map[string]any{"name": "A", "lead": "Ghost"}}},
		{"name": "X", "agents": []any{map[string]any{"name": "A", "model": "nope"}}}} {
		if _, err := am.Change("r", "create_project", bad); err == nil {
			t.Errorf("accepted %v", bad)
		}
	}
}

func TestAssistantDeleteProject(t *testing.T) {
	mode := appprefs.AssistantDirect
	e, am := changesEnv(t, &mode)
	p := e.pausedProject(t)
	e.reviewTask(t, p, e.root(t, p.ID), "x")
	id := batchID(t, change(t, am, "delete_project", map[string]any{"project": p.Name}))
	b, _ := e.st.GetAssistantBatch(id)
	card, _ := json.Marshal(am.View(b))
	if !strings.Contains(string(card), "1 agent") || !strings.Contains(string(card), "1 task") || !am.View(b).NoUndo {
		t.Fatalf("card: %s", card)
	}
	if _, v, body := e.batch(t, id, "apply"); v.Status != "applied" {
		t.Fatalf("apply: %s", body)
	}
	if _, err := e.st.GetProject(p.ID); err == nil {
		t.Fatal("not deleted")
	}
	if _, err := os.Stat(p.Folders[0].Path); err != nil {
		t.Fatal("the working folder must stay")
	}
}

func TestAssistantReadsTaskAndChat(t *testing.T) {
	mode := appprefs.AssistantDirect
	e, am := changesEnv(t, &mode)
	p := e.pausedProject(t)
	root := e.root(t, p.ID)
	task := e.reviewTask(t, p, root, "Report")
	q := store.Question{ProjectID: p.ID, AgentID: root.ID, TaskID: &task.ID, Text: "Ship it?"}
	e.st.AddQuestion(&q)
	out, err := am.Read("get_task", map[string]any{"project": p.Name, "task": strconv.Itoa(task.Number)})
	for _, want := range []string{"first result", "Ship it?", `"statusLine"`, `"id":` + itoa(task.ID)} {
		if err != nil || !strings.Contains(out, want) {
			t.Fatalf("get_task lacks %s: %v %s", want, err, out)
		}
	}
	for i := 0; i < 25; i++ {
		e.st.AddMessage(&store.Message{ProjectID: p.ID, AgentID: root.ID, Kind: store.KindMsg, Author: root.Name, Text: "line-" + strconv.Itoa(i) + " sk-ant-oat01-SECRETVALUE"})
	}
	out, err = am.Read("get_agent_chat", map[string]any{"project": p.Name, "agent": root.Name})
	if err != nil || strings.Contains(out, "line-4 ") || !strings.Contains(out, "line-5 ") || !strings.Contains(out, "line-24 ") || strings.Contains(out, "SECRETVALUE") {
		t.Fatalf("chat: %v %s", err, out)
	}
}
