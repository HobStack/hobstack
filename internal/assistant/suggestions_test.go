package assistant

import (
	"strings"
	"testing"

	"hobstack/internal/runner"
	"hobstack/internal/store"
)

// suggested: a suggestion left while the user talked, and its run over
func suggested(t *testing.T) (*followEnv, BatchView) {
	t.Helper()
	e := newIdeasEnv(t)
	e.m.Send("what could be better?", Page{})
	if _, err := e.tool(t, "suggest_idea", idea("deploy")); err != nil {
		t.Fatal(err)
	}
	v := e.lastBatch(t)
	e.f.finish(0, runner.Outcome{Status: "done", Result: "ok"})
	return e, v
}

func TestAnAcceptedSuggestionLeavesOnlyItsSummary(t *testing.T) {
	e, v := suggested(t)
	if _, err := e.m.ApplyFrom(v.ID, nil, Page{}); err != nil {
		t.Fatal(err)
	}
	// a message meanwhile is answered in a run of its own
	e.m.Send("something else", Page{})
	if p := e.f.specs[1].Prompt; !strings.Contains(p, "Add the hook deploy") || !strings.Contains(p, "short summary") || strings.Contains(p, "something else") {
		t.Fatalf("prompt: %s", p)
	}
	e.m.mu.Lock()
	r := e.m.cur
	e.m.mu.Unlock()
	e.m.heard(r, []byte(`{"type":"assistant","message":{"content":[{"type":"text","text":"Let me look."},{"type":"tool_use","name":"x","input":{}}]}}`))
	if _, err := e.tool(t, "create_task", map[string]any{"project": "Fernly", "title": "A step"}); err != nil {
		t.Fatal(err)
	}
	step := e.lastBatch(t)
	e.f.finish(1, runner.Outcome{Status: "done", Result: "Fernly: the hook."})
	var summary bool
	for _, m := range e.messages(t) {
		if m.Role == "aside" {
			t.Fatalf("it told its steps: %+v", m)
		}
		if m.BatchID == step.ID && m.About != v.ID {
			t.Fatalf("the step is not tied to the suggestion: %+v", m)
		}
		if m.Text == "Fernly: the hook." {
			summary = m.About == v.ID
		}
	}
	if !summary {
		t.Fatal("no summary tied to the suggestion")
	}
	if e.f.count() != 3 || !strings.Contains(e.f.specs[2].Prompt, "something else") {
		t.Fatalf("the user's message was lost: %d", e.f.count())
	}
	if len(e.m.Suggestions()) != 0 {
		t.Fatal("still among the open ones")
	}
	// the user's Apply on a step goes on for the same suggestion
	if about, _ := e.st.BatchAbout(step.ID); about != v.ID {
		t.Fatalf("about = %d", about)
	}
}

func TestTheStepsOfASuggestionAreNotUnread(t *testing.T) {
	e, v := suggested(t)
	e.st.AssistantSeen()
	b := store.AssistantBatch{Status: store.BatchApplied, Tool: "create_task", Title: "x", Ops: "[]", Changes: "[]"}
	if err := e.st.AddAssistantBatch(&b); err != nil {
		t.Fatal(err)
	}
	for _, m := range []store.AssistantMessage{{Role: "event", Text: "You said yes", About: v.ID}, {Role: "batch", BatchID: b.ID, About: v.ID}} {
		e.st.AddAssistantMessage(&m)
		if unread, err := e.st.AssistantUnread(); unread || err != nil {
			t.Fatalf("%s: unread %v %v", m.Role, unread, err)
		}
	}
	e.st.AddAssistantMessage(&store.AssistantMessage{Role: "assistant", Text: "Done.", About: v.ID})
	if unread, _ := e.st.AssistantUnread(); !unread {
		t.Fatal("the summary is not unread")
	}
}

func TestReplyToASuggestion(t *testing.T) {
	e, v := suggested(t)
	if _, err := e.m.SendAbout("why?", Page{}, 9999); err == nil {
		t.Fatal("a reply to nothing")
	}
	msg, err := e.m.SendAbout("only for the API?", Page{}, v.ID)
	if err != nil || msg.About != v.ID {
		t.Fatalf("%+v %v", msg, err)
	}
	p := e.f.specs[1].Prompt
	for _, want := range []string{"Do deploy", "3 times", "Add the hook deploy", "only for the API?", "decide_suggestion"} {
		if !strings.Contains(p, want) {
			t.Errorf("the turn misses %q: %s", want, p)
		}
	}
	if len(e.m.Suggestions()) != 1 {
		t.Fatal("talking about it closed it")
	}
	out, err := e.tool(t, "decide_suggestion", map[string]any{"suggestion": float64(v.ID), "decision": "yes"})
	if err != nil || !strings.Contains(out, "Add the hook deploy") {
		t.Fatalf("%q %v", out, err)
	}
	e.f.finish(1, runner.Outcome{Status: "done", Result: "Set up."})
	msgs := e.messages(t)
	if m := msgs[len(msgs)-1]; m.About != v.ID || e.view(t, v.ID).Status != "applied" || e.f.count() != 2 {
		t.Fatalf("%+v, runs %d", m, e.f.count())
	}
}

func TestDecideSuggestionLaterAndNever(t *testing.T) {
	for decision, want := range map[string]string{"later": store.IdeaLater, "never": store.IdeaNever} {
		e, v := suggested(t)
		e.m.SendAbout("no", Page{}, v.ID)
		if _, err := e.tool(t, "decide_suggestion", map[string]any{"suggestion": float64(v.ID), "decision": decision}); err != nil {
			t.Fatal(err)
		}
		if list, _ := e.st.Ideas(); list[0].Status != want {
			t.Fatalf("%s: %s", decision, list[0].Status)
		}
		if _, err := e.tool(t, "decide_suggestion", map[string]any{"suggestion": float64(v.ID), "decision": "yes"}); err == nil {
			t.Fatal("decided twice")
		}
	}
}
