package web

import (
	"encoding/json"
	"net/http"
	"testing"

	"hobstack/internal/store"
)

func TestNewChatAndChatView(t *testing.T) {
	e := setup(t)
	p := e.createProject(t, t.TempDir())
	w := e.addWorker(t, p.ID, "Rook")
	base := "/api/agents/" + itoa(w.ID)
	e.do(t, "POST", base+"/messages", map[string]any{"text": "vechi"})
	// the not-yet-delivered message stays visible; we mark it delivered so it is "old"
	all, _ := e.st.ListMessages(w.ID)
	e.st.MarkDelivered([]int64{all[0].ID}, "")

	code, raw := e.do(t, "POST", base+"/new-chat", nil)
	if code != http.StatusCreated {
		t.Fatalf("new-chat: %d %s", code, raw)
	}
	e.do(t, "POST", base+"/messages", map[string]any{"text": "nou"})

	var view struct {
		Messages []store.Message `json:"messages"`
		Earlier  int             `json:"earlier"`
	}
	_, raw = e.do(t, "GET", base+"/messages?chat=1", nil)
	if err := json.Unmarshal(raw, &view); err != nil {
		t.Fatalf("%v %s", err, raw)
	}
	if view.Earlier != 1 || len(view.Messages) != 2 || view.Messages[0].Text != "New chat started." || view.Messages[1].Text != "nou" {
		t.Fatalf("chat: %s", raw)
	}
	// without ?chat=1: the whole history, as before
	var msgs []store.Message
	_, raw = e.do(t, "GET", base+"/messages", nil)
	json.Unmarshal(raw, &msgs)
	if len(msgs) != 3 {
		t.Fatalf("istoric complet: %s", raw)
	}
	if code, _ := e.do(t, "POST", "/api/agents/999999/new-chat", nil); code != http.StatusNotFound {
		t.Fatalf("agent inexistent: %d", code)
	}
}

// The chat in parts: ?limit=, then before= the oldest one read.
func TestChatInParts(t *testing.T) {
	e := setup(t)
	p := e.createProject(t, t.TempDir())
	w := e.addWorker(t, p.ID, "Rook")
	for range 25 {
		e.st.AddMessage(&store.Message{ProjectID: p.ID, AgentID: w.ID, Kind: store.KindMsg, Author: "Rook", Text: "x", Delivered: true})
	}
	base := "/api/agents/" + itoa(w.ID) + "/messages?limit=20&chat=1"
	get := func(path string) store.ChatPage {
		var page store.ChatPage
		code, raw := e.do(t, "GET", path, nil)
		if err := json.Unmarshal(raw, &page); code != http.StatusOK || err != nil {
			t.Fatalf("%s: %d %s", path, code, raw)
		}
		return page
	}
	first := get(base)
	if len(first.Messages) != 20 || !first.More {
		t.Fatalf("%d, more %v", len(first.Messages), first.More)
	}
	if rest := get(base + "&before=" + itoa(first.Messages[0].ID)); len(rest.Messages) != 5 || rest.More || rest.Messages[4].ID != first.Messages[0].ID-1 {
		t.Fatalf("%+v", rest)
	}
	for _, bad := range []string{"0", "x", "5000"} {
		if code, _ := e.do(t, "GET", "/api/agents/"+itoa(w.ID)+"/messages?limit="+bad, nil); code != http.StatusBadRequest {
			t.Fatalf("limit %s = %d", bad, code)
		}
	}
}
