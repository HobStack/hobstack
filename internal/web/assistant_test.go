package web

import (
	"bufio"
	"bytes"
	"encoding/json"
	"io"
	"mime/multipart"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"hobstack/internal/appprefs"
	"hobstack/internal/assistant"
	"hobstack/internal/runner"
	"hobstack/internal/store"
)

type asstStarter struct {
	mu    sync.Mutex
	count int
	fail  error // every Start fails with it
}

func (f *asstStarter) Start(runner.Spec, func(runner.Outcome)) (*runner.Run, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.fail != nil {
		return nil, f.fail
	}
	f.count++
	return nil, nil
}
func (f *asstStarter) Stop(string) error { return nil }

// asstEnv: a test server with an assistant on a fake starter and an app.json in a temporary folder.
func asstEnv(t *testing.T) (*env, string) {
	e, root, _ := asstEnvWith(t, &asstStarter{})
	return e, root
}

func asstEnvWith(t *testing.T, f *asstStarter) (*env, string, *assistant.Manager) {
	t.Helper()
	e := setup(t)
	root := t.TempDir()
	e.srv.SetApp("", t.TempDir(), root, "", func() {})
	am := assistant.New(assistant.Deps{
		Starter: f, DB: e.st, BaseURL: "http://127.0.0.1:1", Dir: filepath.Join(t.TempDir(), "assistant"),
		Prefs:   func() appprefs.Assistant { return appprefs.Assistant{} },
		Publish: func(ev assistant.Event) { e.srv.hub.PublishApp("assistant", ev) },
	})
	e.srv.SetAssistant(am)
	return e, root, am
}

func TestAssistantUnavailable(t *testing.T) {
	e := setup(t)
	for _, c := range [][2]string{{"GET", "/api/assistant"}, {"POST", "/api/assistant/messages"}, {"POST", "/api/assistant/stop"},
		{"POST", "/api/assistant/new-chat"}, {"PUT", "/api/assistant/settings"}} {
		if code, _ := e.do(t, c[0], c[1], map[string]any{"text": "x"}); code != 503 {
			t.Fatalf("%s %s = %d, want 503", c[0], c[1], code)
		}
	}
}

func TestAssistantAPIRoundTrip(t *testing.T) {
	e, _ := asstEnv(t)
	code, raw := e.do(t, "POST", "/api/assistant/messages", map[string]any{"text": "  hello  ", "page": map[string]any{"route": "#/", "clientId": "c1"}})
	if code != 200 {
		t.Fatalf("post = %d %s", code, raw)
	}
	var posted struct {
		Message struct {
			ID         int64
			Role, Text string
		} `json:"message"`
		Status struct{ Working bool } `json:"status"`
	}
	json.Unmarshal(raw, &posted)
	if posted.Message.ID == 0 || posted.Message.Role != "user" || posted.Message.Text != "hello" || !posted.Status.Working {
		t.Fatalf("post answer %s", raw)
	}
	var out struct {
		Status   struct{ Working bool } `json:"status"`
		Messages []struct{ Role, Text string }
	}
	code, raw = e.do(t, "GET", "/api/assistant", nil)
	if code != 200 {
		t.Fatalf("get = %d %s", code, raw)
	}
	json.Unmarshal(raw, &out)
	if !out.Status.Working || len(out.Messages) == 0 || out.Messages[0].Text != "hello" || out.Messages[0].Role != "user" {
		t.Fatalf("got %s", raw)
	}
	for _, bad := range []string{"   ", strings.Repeat("x", 8001)} {
		if code, _ := e.do(t, "POST", "/api/assistant/messages", map[string]any{"text": bad}); code != 400 {
			t.Fatalf("bad text = %d", code)
		}
	}
}

func TestAssistantNewChatConflict(t *testing.T) {
	e, _ := asstEnv(t)
	if code, _ := e.do(t, "POST", "/api/assistant/new-chat", nil); code != 204 {
		t.Fatalf("idle new chat = %d", code)
	}
	e.do(t, "POST", "/api/assistant/messages", map[string]any{"text": "hi"})
	if code, _ := e.do(t, "POST", "/api/assistant/new-chat", nil); code != 409 {
		t.Fatalf("working new chat = %d, want 409", code)
	}
}

func TestAssistantSettingsValidation(t *testing.T) {
	e, root := asstEnv(t)
	for _, body := range []map[string]any{
		{"mode": "bogus"}, {"model": "nope-9"}, {"effort": "extreme"}, {"accountId": 999}, {"contextLimit": 500},
	} {
		if code, raw := e.do(t, "PUT", "/api/assistant/settings", body); code != 400 {
			t.Fatalf("%v = %d %s, want 400", body, code, raw)
		}
	}
	// another app.json field survives
	yes := true
	appprefs.Update(root, func(p *appprefs.Prefs) { p.NotifyDone = &yes })
	code, raw := e.do(t, "PUT", "/api/assistant/settings", map[string]any{"mode": "mixed", "effort": "high"})
	if code != 200 {
		t.Fatalf("good = %d %s", code, raw)
	}
	code, _ = e.do(t, "PUT", "/api/assistant/settings", map[string]any{"hidden": true, "contextLimit": 100000})
	p := appprefs.Load(root)
	if code != 200 || p.Assistant == nil || p.Assistant.Mode != "mixed" || p.Assistant.Effort != "high" || !p.Assistant.Hidden ||
		p.Assistant.ContextLimit != 100000 {
		t.Fatalf("saved = %+v", p.Assistant)
	}
	if p.NotifyDone == nil || !*p.NotifyDone {
		t.Fatal("another app.json field was lost")
	}
	if _, err := os.Stat(filepath.Join(root, "app.json")); err != nil {
		t.Fatal(err)
	}
}

func TestAssistantEventOnAppStream(t *testing.T) {
	e, _ := asstEnv(t)
	res, err := http.Get(e.ts.URL + "/api/events")
	if err != nil {
		t.Fatal(err)
	}
	defer res.Body.Close()
	rd := bufio.NewReader(res.Body)
	if line, _ := rd.ReadString('\n'); !strings.HasPrefix(line, ": connected") {
		t.Fatalf("first line %q", line)
	}
	found := make(chan string, 1)
	go func() {
		for {
			line, err := rd.ReadString('\n')
			if err != nil {
				return
			}
			if strings.HasPrefix(line, "data: ") && strings.Contains(line, `"type":"assistant"`) {
				found <- line
				return
			}
		}
	}()
	e.do(t, "POST", "/api/assistant/messages", map[string]any{"text": "hi"})
	select {
	case <-found:
	case <-time.After(2 * time.Second):
		t.Fatal("no assistant event on /api/events")
	}
}

func TestInternalGet(t *testing.T) {
	e := setup(t)
	code, body := e.srv.InternalGet("/api/projects")
	if code != 200 || !strings.HasPrefix(strings.TrimSpace(string(body)), "[") {
		t.Fatalf("got %d %s", code, body)
	}
	if code, _ := e.srv.InternalGet("/api/nothing-here"); code != 404 && code != 200 {
		t.Fatalf("unknown = %d", code)
	}
}

// a run that cannot start: the POST answer already says not working, with the error (the page uses it as it is)
func TestAssistantPostAfterStartFailure(t *testing.T) {
	e, _, _ := asstEnvWith(t, &asstStarter{fail: runner.ErrNoClaude})
	code, raw := e.do(t, "POST", "/api/assistant/messages", map[string]any{"text": "hi"})
	var out struct {
		Message struct{ Text string } `json:"message"`
		Status  struct {
			Working bool
			Error   string
		} `json:"status"`
	}
	json.Unmarshal(raw, &out)
	if code != 200 || out.Message.Text != "hi" || out.Status.Working || !strings.Contains(out.Status.Error, "not installed") {
		t.Fatalf("post = %d %s", code, raw)
	}
}

func TestAssistantPostAfterClose(t *testing.T) {
	e, _, am := asstEnvWith(t, &asstStarter{})
	am.Close()
	if code, raw := e.do(t, "POST", "/api/assistant/messages", map[string]any{"text": "hi"}); code != 503 {
		t.Fatalf("post after close = %d %s", code, raw)
	}
}

// a settings change reaches the other open pages through the app stream
func TestAssistantSettingsEvent(t *testing.T) {
	e, _ := asstEnv(t)
	res, err := http.Get(e.ts.URL + "/api/events")
	if err != nil {
		t.Fatal(err)
	}
	defer res.Body.Close()
	rd := bufio.NewReader(res.Body)
	rd.ReadString('\n') // ": connected"
	found := make(chan string, 1)
	go func() {
		for {
			line, err := rd.ReadString('\n')
			if err != nil {
				return
			}
			if strings.Contains(line, `"kind":"settings"`) {
				found <- line
				return
			}
		}
	}()
	if code, raw := e.do(t, "PUT", "/api/assistant/settings", map[string]any{"mode": "direct", "hidden": true}); code != 200 {
		t.Fatalf("put = %d %s", code, raw)
	}
	select {
	case line := <-found:
		if !strings.Contains(line, `"mode":"direct"`) || !strings.Contains(line, `"hidden":true`) {
			t.Fatalf("event %s", line)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("no settings event on /api/events")
	}
}

func TestAssistantPersonaAPI(t *testing.T) {
	e, root := asstEnv(t)
	for _, bad := range []map[string]any{{"name": strings.Repeat("a", 41)}, {"persona": strings.Repeat("a", 4001)}} {
		if code, _ := e.do(t, "PUT", "/api/assistant/settings", bad); code != 400 {
			t.Fatalf("%v = %d", bad, code)
		}
	}
	code, raw := e.do(t, "PUT", "/api/assistant/settings", map[string]any{"name": " Ada ", "persona": "Be brief.", "avatar": "image:../../x"})
	a := appprefs.Load(root).Assistant
	if code != 200 || a.Name != "Ada" || a.Persona != "Be brief." || a.Avatar != "" {
		t.Fatalf("%d %s %+v", code, raw, a)
	}
	e.do(t, "PUT", "/api/assistant/settings", map[string]any{"mode": "mixed"})
	if a = appprefs.Load(root).Assistant; a.Name != "Ada" || a.Persona != "Be brief." {
		t.Fatalf("another setting dropped the persona: %+v", a)
	}
	// the form shows the default personality; saved as it is, it stays the default
	var got struct{ DefaultPersona string }
	_, raw = e.do(t, "GET", "/api/assistant", nil)
	if json.Unmarshal(raw, &got); got.DefaultPersona != appprefs.DefaultPersona {
		t.Fatalf("defaultPersona: %.80q", got.DefaultPersona)
	}
	e.do(t, "PUT", "/api/assistant/settings", map[string]any{"persona": got.DefaultPersona})
	if a = appprefs.Load(root).Assistant; a.Persona != "" {
		t.Fatalf("the default was saved as the user's own: %q", a.Persona)
	}
}

func TestAssistantAvatar(t *testing.T) {
	e, root := asstEnv(t)
	put := func(b []byte) (int, string) {
		code, raw := e.putImageTo(t, "/api/assistant/avatar", b)
		var out struct{ Avatar string }
		json.Unmarshal(raw, &out)
		return code, out.Avatar
	}
	if code, _ := put([]byte("not a png")); code != 400 {
		t.Fatalf("bad image = %d", code)
	}
	code, first := put(pngBytes(t, 30, 30))
	if code != 200 || !imageAvatarRe.MatchString(first) {
		t.Fatalf("%d %q", code, first)
	}
	_, second := put(pngBytes(t, 40, 40))
	files, _ := os.ReadDir(filepath.Join(root, "assistant-avatar"))
	if len(files) != 1 || "image:"+files[0].Name() != second {
		t.Fatalf("files: %v", files)
	}
	get := func(v string) int {
		code, _ := e.do(t, "GET", "/api/assistant/avatar/"+strings.TrimPrefix(v, "image:"), nil)
		return code
	}
	if get(second) != 200 || get(first) != 404 || get("app.json") != 404 {
		t.Fatal("only the current picture is served")
	}
	if code, _ := e.do(t, "DELETE", "/api/assistant/avatar", nil); code != 200 {
		t.Fatalf("delete = %d", code)
	}
	if a := appprefs.Load(root).Assistant; a.Avatar != "" || get(second) != 404 {
		t.Fatalf("after delete: %+v", a)
	}
}

// Files attached to a message to the assistant: saved, shown, served; another name is not.
func TestAssistantFiles(t *testing.T) {
	e, _ := asstEnv(t)
	send := func(page string) (int, []byte) {
		var buf bytes.Buffer
		mw := multipart.NewWriter(&buf)
		mw.WriteField("text", "")
		mw.WriteField("page", page)
		p, _ := mw.CreateFormFile("files", "../a b.txt")
		p.Write([]byte("hello"))
		mw.Close()
		req, _ := http.NewRequest("POST", e.ts.URL+"/api/assistant/messages", &buf)
		req.Header.Set("Content-Type", mw.FormDataContentType())
		req.Header.Set("X-HobStack", "1")
		res, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		defer res.Body.Close()
		raw, _ := io.ReadAll(res.Body)
		return res.StatusCode, raw
	}
	if code, _ := send("nonsense"); code != 400 {
		t.Fatalf("a bad page = %d", code)
	}
	code, raw := send(`{"route":"#/"}`)
	var got struct{ Message store.AssistantMessage }
	json.Unmarshal(raw, &got)
	if code != 200 || len(got.Message.Files) != 1 || got.Message.Files[0].Name != "a b.txt" || got.Message.Files[0].Size != 5 {
		t.Fatalf("%d %s", code, raw)
	}
	if _, raw = e.do(t, "GET", "/api/assistant", nil); !strings.Contains(string(raw), got.Message.Files[0].Stored) {
		t.Fatalf("not in the conversation: %s", raw)
	}
	if code, raw := e.do(t, "GET", "/api/assistant/files/"+url.PathEscape(got.Message.Files[0].Stored), nil); code != 200 || string(raw) != "hello" {
		t.Fatalf("%d %s", code, raw)
	}
	for _, bad := range []string{"other.txt", "..%2F..%2Fapp.json"} {
		if code, _ := e.do(t, "GET", "/api/assistant/files/"+bad, nil); code == 200 {
			t.Fatalf("%s = %d", bad, code)
		}
	}
}

// The assistant's conversation in parts: the last 20 with it, then the ones before, only of this chat.
func TestAssistantInParts(t *testing.T) {
	e, _ := asstEnv(t)
	for range 25 {
		e.st.AddAssistantMessage(&store.AssistantMessage{Role: "assistant", Text: "x"})
	}
	var got struct {
		Messages []store.AssistantMessage
		More     bool
	}
	_, raw := e.do(t, "GET", "/api/assistant", nil)
	if json.Unmarshal(raw, &got); len(got.Messages) != 20 || !got.More {
		t.Fatalf("%d, more %v", len(got.Messages), got.More)
	}
	first := got.Messages[0].ID
	got.Messages = nil
	_, raw = e.do(t, "GET", "/api/assistant/messages?before="+itoa(first), nil)
	if json.Unmarshal(raw, &got); len(got.Messages) != 5 || got.More || got.Messages[4].ID != first-1 {
		t.Fatalf("%s", raw)
	}
	if code, _ := e.do(t, "GET", "/api/assistant/messages", nil); code != 400 {
		t.Fatalf("without before = %d", code)
	}
}
