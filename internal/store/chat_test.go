package store

import (
	"errors"
	"testing"
)

func TestStartNewChat(t *testing.T) {
	s := newStore(t)
	p, _ := newProject(t, s)
	w := newWorker(t, s, p.ID, "Rook")
	if err := s.SetSession(w.ID, "sess-1", "hash-1"); err != nil {
		t.Fatal(err)
	}
	add := func(text string, delivered bool) Message {
		m := Message{ProjectID: p.ID, AgentID: w.ID, Kind: KindMsg, Author: AuthorUser, Text: text, Delivered: delivered}
		if err := s.AddMessage(&m); err != nil {
			t.Fatal(err)
		}
		return m
	}
	add("old 1", true)
	add("old 2", true)
	pending := add("nelivrat", false)

	// without New chat: the whole thread, nothing hidden
	msgs, earlier, err := s.ListChat(w.ID)
	if err != nil || len(msgs) != 3 || earlier != 0 {
		t.Fatalf("before: %d messages, %d hidden, %v", len(msgs), earlier, err)
	}

	note, err := s.StartNewChat(w.ID, "New chat started.")
	if err != nil {
		t.Fatal(err)
	}
	if note.Kind != KindEvent || note.Text != "New chat started." || !note.Delivered {
		t.Fatalf("note: %+v", note)
	}
	a, _ := s.GetAgent(w.ID)
	if a.SessionID != "" || a.PromptHash != "" {
		t.Fatalf("the session should have been cleared: %q %q", a.SessionID, a.PromptHash)
	}
	add("new", true)

	// after: the undelivered message stays visible, the old delivered ones are hidden
	msgs, earlier, err = s.ListChat(w.ID)
	if err != nil || earlier != 2 || len(msgs) != 3 {
		t.Fatalf("after: %d messages, %d hidden, %v", len(msgs), earlier, err)
	}
	if msgs[0].ID != pending.ID || msgs[1].ID != note.ID || msgs[2].Text != "new" {
		t.Fatalf("order: %+v", msgs)
	}
	// the full history stays saved
	if all, _ := s.ListMessages(w.ID); len(all) != 5 {
		t.Fatalf("full history: %d", len(all))
	}
	if _, err := s.StartNewChat(999999, "x"); err == nil {
		t.Fatal("nonexistent agent: want an error")
	}
}

// A chat read in parts: the newest first, then the ones before; the chats before "New chat" only with all; a task's notes never.
func TestChatPage(t *testing.T) {
	s := newStore(t)
	proj, _ := newProject(t, s)
	w := newWorker(t, s, proj.ID, "Rook")
	add := func(n int) {
		for range n {
			if err := s.AddMessage(&Message{ProjectID: w.ProjectID, AgentID: w.ID, Kind: KindMsg, Author: AuthorUser, Text: "x", Delivered: true}); err != nil {
				t.Fatal(err)
			}
		}
	}
	add(30)
	note, err := s.StartNewChat(w.ID, "New chat started.")
	if err != nil {
		t.Fatal(err)
	}
	add(44)
	task := &Task{ProjectID: w.ProjectID, Title: "T", AssigneeID: w.ID, Status: StatusQueued}
	if err := s.CreateTask(task); err != nil {
		t.Fatal(err)
	}
	if err := s.AddMessage(&Message{ProjectID: w.ProjectID, AgentID: w.ID, Kind: KindMsg, Author: AuthorUser, Text: "answer", Reply: true, TaskID: &task.ID, Delivered: true}); err != nil {
		t.Fatal(err)
	}
	var got []int64
	before := int64(0)
	for _, want := range []int{20, 20, 5} {
		p, err := s.ChatPage(w.ID, false, before, 20)
		if err != nil || len(p.Messages) != want || p.More != (want == 20) || p.Earlier != 30 || p.From != note.ID {
			t.Fatalf("before %d: %d messages, more %v, earlier %d, from %d, %v", before, len(p.Messages), p.More, p.Earlier, p.From, err)
		}
		before = p.Messages[0].ID
		got = append(got, before)
	}
	if got[2] != note.ID {
		t.Fatalf("the chat starts at %d, want %d", got[2], note.ID)
	}
	if p, _ := s.ChatPage(w.ID, true, note.ID, 20); len(p.Messages) != 20 || !p.More || p.Messages[19].ID != note.ID-1 {
		t.Fatalf("the chat before: %+v", p)
	}
	if _, err := s.ChatPage(999999, false, 0, 20); !errors.Is(err, ErrNotFound) {
		t.Fatalf("a missing agent: %v", err)
	}
}
