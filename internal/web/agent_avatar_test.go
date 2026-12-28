package web

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

const foxAvatar = "bot:fox:#ffb340:#14171c"

func TestAgentAvatar(t *testing.T) {
	e := setup(t)
	p := e.createProject(t, t.TempDir())
	root := e.root(t, p.ID)
	url := "/api/agents/" + itoa(root.ID)
	set := func(v string) int {
		code, _ := e.do(t, "PUT", url+"/avatar", map[string]any{"avatar": v})
		return code
	}
	for _, bad := range []string{"fox", "bot:nope:#ffb340:#14171c", "bot:fox:red:#14171c", "bot:fox:#FFB340:#14171c", "bot:fox:#ffb340", "image:0123456789abcdef.png"} {
		if code := set(bad); code != 400 {
			t.Errorf("%q = %d, want 400", bad, code)
		}
	}
	if code := set(foxAvatar); code != 200 {
		t.Fatalf("set = %d", code)
	}
	// saving the agent's form, which does not carry the avatar, keeps it
	if code, raw := e.do(t, "PUT", url, map[string]any{"name": root.Name, "model": "sonnet", "avatar": ""}); code != 200 {
		t.Fatalf("save = %d %s", code, raw)
	}
	if a, _ := e.st.GetAgent(root.ID); a.Avatar != foxAvatar {
		t.Fatalf("after the form: %q", a.Avatar)
	}
	// the projects' list carries it (the leads' tabs) and so does the work list
	if _, raw := e.do(t, "GET", "/api/projects", nil); !strings.Contains(string(raw), foxAvatar) {
		t.Fatalf("not in the projects' list: %s", raw)
	}
	if code := set(""); code != 200 {
		t.Fatalf("clear = %d", code)
	}
	if a, _ := e.st.GetAgent(root.ID); a.Avatar != "" {
		t.Fatalf("not cleared: %q", a.Avatar)
	}
	if code, _ := e.do(t, "PUT", "/api/agents/99999/avatar", map[string]any{"avatar": foxAvatar}); code != 404 {
		t.Fatalf("unknown agent = %d", code)
	}
}

func TestAssistantBotAvatar(t *testing.T) {
	e, root := asstEnv(t)
	if code, raw := e.putImageTo(t, "/api/assistant/avatar", pngBytes(t, 30, 30)); code != 200 {
		t.Fatalf("image = %d %s", code, raw)
	}
	if code, _ := e.do(t, "PUT", "/api/assistant/avatar", map[string]any{"avatar": "bot:nope:#ffb340:#14171c"}); code != 400 {
		t.Fatalf("unknown shape = %d", code)
	}
	code, raw := e.do(t, "PUT", "/api/assistant/avatar", map[string]any{"avatar": foxAvatar})
	var out struct{ Avatar string }
	json.Unmarshal(raw, &out)
	if code != 200 || out.Avatar != foxAvatar {
		t.Fatalf("bot = %d %s", code, raw)
	}
	if files, _ := os.ReadDir(filepath.Join(root, "assistant-avatar")); len(files) != 0 {
		t.Fatalf("the old picture stayed: %v", files)
	}
}

// The live avatars read what an agent does from the projects' list.
func TestProjectsSayWhatAgentsDo(t *testing.T) {
	e := setup(t)
	p := e.createProject(t, t.TempDir())
	root := e.root(t, p.ID)
	doing := func() string {
		_, raw := e.do(t, "GET", "/api/projects", nil)
		var list []struct{ Team []memberBrief }
		if err := json.Unmarshal(raw, &list); err != nil || len(list) != 1 || len(list[0].Team) != 1 {
			t.Fatalf("projects: %v %s", err, raw)
		}
		return list[0].Team[0].Doing
	}
	if got := doing(); got != "" {
		t.Fatalf("before any run: %q", got)
	}
	e.tm.UserMessage(root.ID, "hello", nil)
	if err := e.tm.Reconcile(p.ID); err != nil {
		t.Fatal(err)
	}
	if got := doing(); got != "chat" {
		t.Fatalf("answering in chat: %q", got)
	}
}
