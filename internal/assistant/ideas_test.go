package assistant

import (
	"fmt"
	"strings"
	"testing"
	"time"

	"hobstack/internal/mcp"
	"hobstack/internal/runner"
	"hobstack/internal/store"
)

// newIdeasEnv: a project the user wrote in, by someone who already talked to the assistant, at noon.
func newIdeasEnv(t *testing.T) *followEnv {
	t.Helper()
	e := newFollowEnv(t)
	n := time.Now()
	// noon of the next day: after the messages, which are saved at the real time
	e.at = time.Date(n.Year(), n.Month(), n.Day()+1, 12, 0, 0, 0, time.Local)
	e.m.d.Ideas = true
	if err := e.st.AddAssistantMessage(&store.AssistantMessage{Role: "user", Text: "hi"}); err != nil {
		t.Fatal(err)
	}
	e.says(t, "commit please")
	e.says(t, "Commit please.")
	return e
}

func (e *followEnv) says(t *testing.T, text string) {
	t.Helper()
	m := store.Message{ProjectID: e.p.ID, AgentID: e.lead.ID, Author: store.AuthorUser, Kind: store.KindMsg, Text: text}
	if err := e.st.AddMessage(&m); err != nil {
		t.Fatal(err)
	}
}

func idea(topic string) map[string]any {
	return map[string]any{"project": "Fernly", "topic": topic, "title": "Do " + topic, "seen": "3 times", "benefit": "Less typing", "do": "Add the hook " + topic}
}

func (e *followEnv) tool(t *testing.T, name string, args map[string]any) (string, error) {
	t.Helper()
	b, c := e.caller(t)
	return b.(mcp.AssistantBackend).AssistantTool(c, name, args)
}

func (e *followEnv) view(t *testing.T, id int64) BatchView {
	t.Helper()
	b, err := e.st.GetAssistantBatch(id)
	if err != nil {
		t.Fatal(err)
	}
	return e.m.View(b)
}

func (e *followEnv) lastBatch(t *testing.T) BatchView {
	t.Helper()
	msgs := e.messages(t)
	for i := len(msgs) - 1; i >= 0; i-- {
		if msgs[i].BatchID != 0 {
			return e.view(t, msgs[i].BatchID)
		}
	}
	t.Fatal("no card")
	return BatchView{}
}

func TestTheDailyLook(t *testing.T) {
	e := newIdeasEnv(t)
	e.m.ProjectChanged(e.p.ID)
	e.m.ProjectChanged(e.p.ID)
	if e.f.count() != 0 {
		t.Fatal("it looks in the middle of things")
	}
	e.pass(ideasAfter)
	if e.f.count() != 1 {
		t.Fatalf("starts = %d", e.f.count())
	}
	spec := e.f.specs[0]
	args := strings.Join(spec.Args, " ")
	if !strings.Contains(spec.Prompt, "commit please (2 times)") && !strings.Contains(spec.Prompt, "Commit please. (2 times)") {
		t.Fatalf("the digest does not count: %s", spec.Prompt)
	}
	if strings.Contains(args, "--resume") || strings.Contains(args, `"allow":["WebFetch"`) {
		t.Fatalf("args: %s", args)
	}
	// it changes nothing, whatever it claims
	if _, err := e.tool(t, "update_project", map[string]any{"project": "Fernly", "goal": "x", "user_asked": true}); err == nil {
		t.Fatal("a look changed something")
	}
	if _, err := e.tool(t, "suggest_idea", idea("commit")); err != nil {
		t.Fatal(err)
	}
	e.f.finish(0, runner.Outcome{Status: "done", Result: "One thing.", SessionID: "look"})
	if st, _ := e.st.AssistantState(); st.SessionID == "look" {
		t.Fatal("the look became the conversation")
	}
	msgs := e.messages(t)
	if m := msgs[len(msgs)-1]; m.Role != "batch" { // the card says it all
		t.Fatalf("last message: %+v", m)
	}
	if list := e.m.Suggestions(); len(list) != 1 || list[0].Title != "Do commit" {
		t.Fatalf("suggestions: %+v", list)
	}
	// once a day, and the next day only when the user did something new
	e.m.ProjectChanged(e.p.ID)
	e.pass(time.Hour)
	if e.f.count() != 1 {
		t.Fatal("a second look the same day")
	}
}

func TestALookThatFoundNothingIsQuiet(t *testing.T) {
	e := newIdeasEnv(t)
	before := len(e.messages(t))
	e.m.ProjectChanged(e.p.ID)
	e.pass(ideasAfter)
	e.f.finish(0, runner.Outcome{Status: "done", Result: "nothing"})
	if len(e.messages(t)) != before {
		t.Fatalf("it wrote: %+v", e.messages(t))
	}
	if at, _ := e.st.IdeasLookedAt(); at.IsZero() {
		t.Fatal("the look was not kept")
	}
	e.at = e.at.AddDate(0, 0, 1)
	e.m.ProjectChanged(e.p.ID)
	e.pass(ideasAfter)
	if e.f.count() != 1 {
		t.Fatal("it looked again with nothing new")
	}
}

func TestTheUserGoesBeforeALook(t *testing.T) {
	e := newIdeasEnv(t)
	e.m.ProjectChanged(e.p.ID)
	e.pass(ideasAfter)
	if _, err := e.m.Send("quick question", Page{}); err != nil {
		t.Fatal(err)
	}
	if len(e.f.stopped) != 1 || e.f.stopped[0] != e.f.specs[0].ID {
		t.Fatalf("the look goes on: %v", e.f.stopped)
	}
	e.f.finish(0, runner.Outcome{Status: "stopped"})
	if e.f.count() != 2 || !strings.Contains(e.f.specs[1].Prompt, "quick question") {
		t.Fatalf("the user waits: %d", e.f.count())
	}
	e.f.finish(1, runner.Outcome{Status: "done", Result: "Here."})
	e.m.ProjectChanged(e.p.ID)
	e.pass(ideasRetry / 2)
	if e.f.count() != 2 {
		t.Fatal("it looks again at once")
	}
	e.pass(ideasRetry)
	e.m.ProjectChanged(e.p.ID)
	e.pass(ideasAfter)
	if e.f.count() != 3 {
		t.Fatalf("it never came back: %d", e.f.count())
	}
}

func TestNoLookWhenOffOrNeverUsed(t *testing.T) {
	e := newIdeasEnv(t)
	e.prefs.IdeasOff = true
	e.m.ProjectChanged(e.p.ID)
	e.pass(ideasAfter)
	if e.f.count() != 0 || e.m.Look(true) == nil {
		t.Fatal("it looks although it is off")
	}
	e2 := newFollowEnv(t)
	e2.m.d.Ideas = true
	e2.says(t, "hello")
	e2.m.ProjectChanged(e2.p.ID)
	e2.pass(ideasAfter)
	if e2.f.count() != 0 {
		t.Fatal("it starts by itself for someone who never wrote to it")
	}
}

func TestSuggestionDecisions(t *testing.T) {
	e := newIdeasEnv(t)
	e.m.Send("what could be better?", Page{})
	suggest := func(topic string) error { _, err := e.tool(t, "suggest_idea", idea(topic)); return err }
	if err := suggest("commit"); err != nil {
		t.Fatal(err)
	}
	if err := suggest("Commit"); err == nil {
		t.Fatal("the same twice, while it waits")
	}
	v := e.lastBatch(t)
	if v.Status != "proposed" || v.Then == "" {
		t.Fatalf("card: %+v", v)
	}
	// Not now: not again for two weeks
	if _, err := e.m.Drop(v.ID); err != nil {
		t.Fatal(err)
	}
	if err := suggest("commit"); err == nil {
		t.Fatal("back right after Not now")
	}
	e.at = time.Now().AddDate(0, 0, laterDays+1)
	if err := suggest("commit"); err != nil {
		t.Fatalf("never back after Not now: %v", err)
	}
	// never
	if v, err := e.m.Never(e.lastBatch(t).ID); err != nil || v.Status != "dropped" {
		t.Fatalf("%+v %v", v, err)
	}
	e.at = e.at.AddDate(1, 0, 0)
	if err := suggest("commit"); err == nil || !strings.Contains(err.Error(), "does not want") {
		t.Fatalf("never came back: %v", err)
	}
	// Apply: it goes on with what the card says, in a run of the conversation
	if err := suggest("deploy"); err != nil {
		t.Fatal(err)
	}
	v = e.lastBatch(t)
	if v, err := e.m.ApplyFrom(v.ID, nil, Page{}); err != nil || v.Status != "applied" || !v.NoUndo {
		t.Fatalf("%+v %v", v, err)
	}
	e.f.finish(0, runner.Outcome{Status: "done", Result: "ok"})
	if e.f.count() != 2 || !strings.Contains(e.f.specs[1].Prompt, "Add the hook deploy") || !strings.Contains(e.f.specs[1].Prompt, "Do deploy (project Fernly)") {
		t.Fatalf("nothing goes on after Apply: %d", e.f.count())
	}
	if err := suggest("deploy"); err == nil {
		t.Fatal("suggested again after a yes")
	}
}

func TestSuggestionsADay(t *testing.T) {
	e := newIdeasEnv(t)
	e.at = time.Now()
	e.prefs.IdeasMax = 2
	e.m.Send("hi", Page{})
	for i := range 3 {
		_, err := e.tool(t, "suggest_idea", idea(fmt.Sprint("topic ", i)))
		if (err != nil) != (i == 2) {
			t.Fatalf("suggestion %d: %v", i, err)
		}
	}
	// a lead's count too
	if _, err := e.m.SuggestFrom(e.p.ID, "Mara", idea("lead")); err == nil {
		t.Fatal("a lead goes over the day's number")
	}
}

func TestALeadSuggests(t *testing.T) {
	e := newIdeasEnv(t)
	if _, err := e.m.SuggestFrom(e.p.ID, "Mara", idea("lead")); err != nil {
		t.Fatal(err)
	}
	v := e.lastBatch(t)
	if v.Changes[0].Label != "What Mara noticed" || v.ProjectID != e.p.ID {
		t.Fatalf("card: %+v", v)
	}
	e.prefs.IdeasOff = true
	if _, err := e.m.SuggestFrom(e.p.ID, "Mara", idea("other")); err == nil {
		t.Fatal("suggestions are off")
	}
}

func TestQuestionAndAnswer(t *testing.T) {
	e := newIdeasEnv(t)
	e.at = time.Now()
	e.m.Send("hi", Page{})
	ask := func(topic string) error {
		_, err := e.tool(t, "ask_question", map[string]any{"project": "Fernly", "topic": topic, "question": "How does " + topic + " work?",
			"options": []any{"rsync", "docker"}, "next": "Prepare the tool"})
		return err
	}
	if err := ask("deploy"); err != nil {
		t.Fatal(err)
	}
	if err := ask("requests"); err == nil {
		t.Fatal("two questions in a day")
	}
	v := e.lastBatch(t)
	if len(v.Options) != 2 {
		t.Fatalf("options: %+v", v)
	}
	if v, err := e.m.ApplyFrom(v.ID, nil, Page{}); err == nil {
		t.Fatalf("a question applied: %+v", v)
	}
	if v := e.view(t, v.ID); v.Status != "proposed" {
		t.Fatalf("the question is gone: %+v", v)
	}
	if _, err := e.m.Answer(v.ID, "  ", Page{}); err == nil {
		t.Fatal("an empty answer")
	}
	v, err := e.m.Answer(v.ID, "docker", Page{})
	if err != nil || v.Status != "applied" || len(v.Options) != 0 {
		t.Fatalf("%+v %v", v, err)
	}
	if _, err := e.m.Answer(v.ID, "rsync", Page{}); err != ErrBatchState {
		t.Fatalf("answered twice: %v", err)
	}
	e.f.finish(0, runner.Outcome{Status: "done", Result: "ok"})
	p := e.f.specs[1].Prompt
	if !strings.Contains(p, "docker") || !strings.Contains(p, "Prepare the tool") {
		t.Fatalf("turn: %s", p)
	}
	// it is known in every new conversation, and never asked again
	e.at = e.at.AddDate(0, 0, 40)
	if err := ask("deploy"); err == nil {
		t.Fatal("asked again")
	}
	e.f.finish(1, runner.Outcome{Status: "done", Result: "ok"})
	if err := e.m.NewChat(); err != nil {
		t.Fatal(err)
	}
	e.m.Send("hello", Page{})
	if p := e.f.specs[2].Prompt; !strings.Contains(p, "How does deploy work? → docker") {
		t.Fatalf("forgotten: %s", p)
	}
}

func TestFactsAreTheUsers(t *testing.T) {
	e := newIdeasEnv(t)
	e.m.Send("hi", Page{})
	if out, err := e.tool(t, "remember_fact", map[string]any{"text": "Wants short answers"}); err != nil {
		t.Fatal(out, err)
	}
	list, _ := e.st.Facts()
	if len(list) != 1 {
		t.Fatalf("facts: %+v", list)
	}
	if _, err := e.tool(t, "remember_fact", map[string]any{"text": "wants short answers"}); err != nil {
		t.Fatal(err)
	}
	if list, _ := e.st.Facts(); len(list) != 1 {
		t.Fatalf("twice: %+v", list)
	}
	if err := e.m.ForgetFact(list[0].ID); err != nil {
		t.Fatal(err)
	}
	e.f.finish(0, runner.Outcome{Status: "done", Result: "ok", SessionID: "s"})
	e.m.Send("again", Page{})
	if p := e.f.specs[1].Prompt; !strings.Contains(p, "deleted this from what you know") {
		t.Fatalf("it is not told: %s", p)
	}
}

func TestTopCommands(t *testing.T) {
	list := topCommands([]store.Counted{
		{Text: `cd /x && ssh web@10.0.0.4 "docker compose up -d"`, Count: 2},
		{Text: `ssh -p 22 web@10.0.0.4 "docker compose up -d"`, Count: 2},
		{Text: "rsync -a ./a/ /tmp/b/", Count: 50},
		{Text: "rsync -a ./a/ web@10.0.0.4:/srv/", Count: 4},
		{Text: `git commit -m "one"`, Count: 3},
		{Text: "git status && ls -la", Count: 90},
	}, 10)
	got := fmt.Sprint(list)
	for _, want := range []string{"rsync … web@10.0.0.4:/srv/ 4", "{git commit 3}"} {
		if !strings.Contains(got, want) {
			t.Errorf("no %q in %s", want, got)
		}
	}
	if strings.Contains(got, "/tmp/b") || strings.Contains(got, "status") {
		t.Errorf("noise: %s", got)
	}
	if !strings.HasPrefix(got, "[{rsync") && !strings.HasPrefix(got, "[{ssh web@10.0.0.4 docker compose") && !strings.Contains(got, "docker compose up -d 4}") {
		t.Errorf("the deploy over ssh is not counted: %s", got)
	}
}

func TestShortWords(t *testing.T) {
	got := shortWords(map[string][]string{
		"Shop": {"push it", "commit and push please", "Push!", strings.Repeat("a very long story about push ", 5)},
		"Site": {"please push"},
	}, 10)
	if len(got) != 1 || got[0] != "push: 4 messages in 2 projects, most in Shop (3)" {
		t.Fatalf("%q", got)
	}
}

func TestOrderTool(t *testing.T) {
	e := newIdeasEnv(t)
	e.at = time.Now()
	var got []string
	e.m.d.OrderTool = func(pid int64, by, name, what string) (store.Task, error) {
		got = append(got, fmt.Sprint(pid, by, name, what))
		return store.Task{ID: 1, ProjectID: pid, Number: 7}, nil
	}
	task := store.Task{ProjectID: e.p.ID, AssigneeID: e.lead.ID, Title: "x"}
	if err := e.st.CreateTask(&task); err != nil {
		t.Fatal(err)
	}
	order := func(name, command string) error {
		_, err := e.tool(t, "order_tool", map[string]any{"project": "Fernly", "name": name, "commands": []any{command}, "what": "Sends the files"})
		return err
	}
	e.m.Send("hi", Page{})
	ran := func(n int) {
		for range n {
			if err := e.st.AddTaskChanges([]store.TaskChange{{TaskID: task.ID, Tool: "Bash", Kind: "command", Command: "rsync -a ./a/ web@10.0.0.4:/srv/"}}); err != nil {
				t.Fatal(err)
			}
		}
	}
	key := "rsync … web@10.0.0.4:/srv/"
	ran(4)
	if err := order("ship", key); err == nil || !strings.Contains(err.Error(), "5 times") {
		t.Fatalf("4 times: %v", err)
	}
	ran(1)
	if err := order("Ship It", key); err == nil {
		t.Fatal("name")
	}
	if err := order("ship", key); err != nil || len(got) != 1 || !strings.Contains(got[0], "(5 times)") {
		t.Fatalf("%v %v", err, got)
	}
	if err := order("other", key); err == nil || !strings.Contains(err.Error(), "today") {
		t.Fatalf("two in a day: %v", err)
	}
	e.at = e.at.AddDate(0, 0, 1)
	if err := order("ship", key); err == nil || len(got) != 1 {
		t.Fatal("ordered twice")
	}
}
