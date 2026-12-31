package store

import (
	"testing"
	"time"
)

func TestAssistantMessagesRoundTrip(t *testing.T) {
	s := newStore(t)
	in := []AssistantMessage{
		{Role: "user", Text: "hello", Page: `{"route":"#/"}`},
		{Role: "assistant", Text: "hi", RunID: "r1"},
		{Role: "event", Text: "Created project"},
	}
	for i := range in {
		if err := s.AddAssistantMessage(&in[i]); err != nil {
			t.Fatal(err)
		}
		if in[i].ID == 0 || in[i].CreatedAt.IsZero() {
			t.Fatalf("ID / CreatedAt not set: %+v", in[i])
		}
	}
	got, err := s.AssistantMessages(0, 50)
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 3 || got[0].Text != "hello" || got[2].Role != "event" {
		t.Fatalf("order: %+v", got)
	}
	if got[0].Page != `{"route":"#/"}` || got[1].RunID != "r1" {
		t.Fatalf("fields lost: %+v", got)
	}
	// limit keeps the newest rows, still oldest first
	got, _ = s.AssistantMessages(0, 2)
	if len(got) != 2 || got[0].Text != "hi" || got[1].Text != "Created project" {
		t.Fatalf("limit: %+v", got)
	}
}

func TestAssistantNewChatHidesOld(t *testing.T) {
	s := newStore(t)
	var last int64
	for _, txt := range []string{"a", "b"} {
		m := AssistantMessage{Role: "user", Text: txt}
		if err := s.AddAssistantMessage(&m); err != nil {
			t.Fatal(err)
		}
		last = m.ID
	}
	if err := s.SetAssistantSession("sess-1", "hash"); err != nil {
		t.Fatal(err)
	}
	if err := s.SetAssistantContext(42000); err != nil {
		t.Fatal(err)
	}
	if st, _ := s.AssistantState(); st.ContextTokens != 42000 {
		t.Fatalf("context = %d, want 42000", st.ContextTokens)
	}
	if err := s.AssistantNewChat(); err != nil {
		t.Fatal(err)
	}
	m := AssistantMessage{Role: "user", Text: "c"}
	if err := s.AddAssistantMessage(&m); err != nil {
		t.Fatal(err)
	}
	st, err := s.AssistantState()
	if err != nil {
		t.Fatal(err)
	}
	if st.ChatFrom <= last || st.SessionID != "" || st.ContextTokens != 0 {
		t.Fatalf("state: %+v (last old id %d)", st, last)
	}
	got, _ := s.AssistantMessages(st.ChatFrom, 50)
	if len(got) != 1 || got[0].Text != "c" {
		t.Fatalf("visible: %+v", got)
	}
}

func TestAssistantSpendRollsMonth(t *testing.T) {
	s := newStore(t)
	at := func(y int, m time.Month, d int) time.Time { return time.Date(y, m, d, 12, 0, 0, 0, time.Local) }
	for _, c := range []struct {
		usd float64
		t   time.Time
	}{{0.5, at(2026, 12, 30)}, {0.25, at(2026, 12, 31)}} {
		if err := s.AddAssistantSpend(c.usd, c.t); err != nil {
			t.Fatal(err)
		}
	}
	st, _ := s.AssistantState()
	if st.SpendMonth != "2026-12" || st.SpendMonthUSD != 0.75 || st.SpendTotalUSD != 0.75 {
		t.Fatalf("december: %+v", st)
	}
	if err := s.AddAssistantSpend(1.0, at(2027, 1, 2)); err != nil {
		t.Fatal(err)
	}
	st, _ = s.AssistantState()
	if st.SpendMonth != "2027-01" || st.SpendMonthUSD != 1.0 || st.SpendTotalUSD != 1.75 {
		t.Fatalf("january: %+v", st)
	}
}

func TestFailedRuns(t *testing.T) {
	s := newStore(t)
	p, lead := newProject(t, s)
	other := newAgent(t, s, p.ID, "Helper", &lead.ID)
	p2, lead2 := newProject(t, s)
	_ = p2
	mk := func(id string, agent int64, status string) {
		t.Helper()
		if err := s.CreateRun(&Run{ID: id, AgentID: agent}); err != nil {
			t.Fatal(err)
		}
		if err := s.FinishRun(id, status, 0, "boom "+id); err != nil {
			t.Fatal(err)
		}
		time.Sleep(2 * time.Millisecond) // distinct started_at
	}
	mk("ok", lead.ID, RunDone)
	mk("f1", lead.ID, RunFailed)
	mk("f2", other.ID, RunFailed)
	mk("elsewhere", lead2.ID, RunFailed)
	got, err := s.FailedRuns(p.ID, 10)
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 2 || got[0].ID != "f2" || got[1].ID != "f1" || got[0].Error != "boom f2" {
		t.Fatalf("%+v", got)
	}
	if got, _ = s.FailedRuns(p.ID, 1); len(got) != 1 || got[0].ID != "f2" {
		t.Fatalf("limit: %+v", got)
	}
}

func TestAssistantUnread(t *testing.T) {
	s := newStore(t)
	say := func(role string) {
		t.Helper()
		if err := s.AddAssistantMessage(&AssistantMessage{Role: role, Text: "x"}); err != nil {
			t.Fatal(err)
		}
	}
	want := func(when string, unread bool) {
		t.Helper()
		if got, err := s.AssistantUnread(); err != nil || got != unread {
			t.Errorf("%s: unread = %v, %v; want %v", when, got, err, unread)
		}
	}
	want("an empty chat", false)
	say("user")
	say("aside")
	want("the user's own words and what it says while it works", false)
	say("assistant")
	want("an answer", true)
	if changed, err := s.AssistantSeen(); err != nil || !changed {
		t.Errorf("seen: %v, %v", changed, err)
	}
	want("after it was seen", false)
	if changed, _ := s.AssistantSeen(); changed {
		t.Error("seen twice: nothing changes")
	}
	say("event")
	want("a piece of news", true)
	if err := s.AssistantNewChat(); err != nil {
		t.Fatal(err)
	}
	want("a new chat hides it", false)
}

func TestAssistantNudge(t *testing.T) {
	s := newStore(t)
	add := func(m AssistantMessage) int64 {
		t.Helper()
		if err := s.AddAssistantMessage(&m); err != nil {
			t.Fatal(err)
		}
		return m.ID
	}
	get := func() *AssistantNudge {
		t.Helper()
		n, err := s.AssistantNudge()
		if err != nil {
			t.Fatal(err)
		}
		return n
	}
	add(AssistantMessage{Role: "user", Text: "x"})
	if n := get(); n != nil {
		t.Errorf("nothing unread: %+v", n)
	}
	b := AssistantBatch{Status: BatchProposed, Tool: "create_task", Title: "x", Ops: "[]", Changes: "[]"}
	if err := s.AddAssistantBatch(&b); err != nil {
		t.Fatal(err)
	}
	add(AssistantMessage{Role: "batch", BatchID: b.ID, RunID: "r1"})
	add(AssistantMessage{Role: "assistant", Text: "x", RunID: "r1", Bubbles: []string{"one", "two"}})
	last := add(AssistantMessage{Role: "event", Text: "a fresh session", RunID: "r1"})
	if n := get(); n == nil || n.ID != last || !n.Ask || n.Card != 0 || len(n.Lines) != 2 || n.Lines[0] != "one" || n.At.IsZero() {
		t.Errorf("after an answer: %+v", n)
	}
	add(AssistantMessage{Role: "event", Text: "news"})
	if n := get(); n == nil || len(n.Lines) != 0 {
		t.Errorf("news it did not write: its old lines do not fit: %+v", n)
	}
	if _, err := s.AssistantSeen(); err != nil {
		t.Fatal(err)
	}
	if n := get(); n != nil {
		t.Errorf("seen: %+v", n)
	}
	for _, tool := range []string{"suggest_idea", "ask_question"} {
		b := AssistantBatch{Status: BatchProposed, Tool: tool, Title: "x", Ops: "[]", Changes: "[]"}
		if err := s.AddAssistantBatch(&b); err != nil {
			t.Fatal(err)
		}
		add(AssistantMessage{Role: "batch", BatchID: b.ID})
		if n := get(); n == nil || !n.Idea || n.Question != (tool == "ask_question") || n.Card != b.ID {
			t.Errorf("%s: %+v", tool, n)
		}
	}
}
