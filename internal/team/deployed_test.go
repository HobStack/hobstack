package team

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"hobstack/internal/store"
)

func (f *fixture) hook(t *testing.T, h store.Hook) store.Hook {
	t.Helper()
	h.ProjectID = f.p.ID
	if h.Action == "" {
		h.Action = store.HookActionCommand
	}
	if err := f.st.CreateHook(&h); err != nil {
		t.Fatal(err)
	}
	return h
}

func TestAddressIn(t *testing.T) {
	for text, want := range map[string]string{
		"https://shop.example.com/app.":        "https://shop.example.com/app",
		"e la shop.example.com, cred":          "https://shop.example.com",
		"[site](http://10.0.0.1:8080/x)":       "http://10.0.0.1:8080/x",
		"write to ana@example.com":             "",
		"ana.pop@example.com":                  "",
		"no address yet":                       "",
		"staging: shop.example.com:8443/login": "https://shop.example.com:8443/login",
	} {
		if got := addressIn(text); got != want {
			t.Errorf("%q: %q, want %q", text, got, want)
		}
	}
}

// the first deploy asks the user, once, also with Full autonomy; the answer is kept and the lead tests there
func TestDeployAsksForTheAddressOnce(t *testing.T) {
	f := setup(t)
	p, _ := f.st.GetProject(f.p.ID)
	p.Autonomy = true
	if err := f.st.UpdateProject(p); err != nil {
		t.Fatal(err)
	}
	n := f.tm.HookNotifier()
	for range 2 {
		if err := f.tm.afterDeploy(n, f.p.ID, "Deploy shop"); err != nil {
			t.Fatal(err)
		}
	}
	qs, _ := f.st.ListOpenQuestions(f.p.ID)
	if len(qs) != 1 || qs[0].AgentID != f.lead.ID || !strings.Contains(qs[0].Text, "Deploy shop") {
		t.Fatalf("%+v", qs)
	}
	if err := f.tm.AnswerQuestion(qs[0].ID, "shop.example.com"); err != nil {
		t.Fatal(err)
	}
	if got := f.tm.deployAddress(f.p.ID); got != "https://shop.example.com" {
		t.Fatalf("address %q", got)
	}
	mustReconcile(t, f)
	if run := f.fs.last(t, f.lead); !strings.Contains(run.Prompt, "test there what the last deploy changed") {
		t.Fatalf("%s", run.Prompt)
	}
}

func TestDeployQuestionDismissed(t *testing.T) {
	f := setup(t)
	n := f.tm.HookNotifier()
	f.tm.afterDeploy(n, f.p.ID, "Deploy shop")
	qs, _ := f.st.ListOpenQuestions(f.p.ID)
	if err := f.tm.DismissQuestion(qs[0].ID); err != nil {
		t.Fatal(err)
	}
	f.tm.afterDeploy(n, f.p.ID, "Deploy shop")
	if qs, _ := f.st.ListOpenQuestions(f.p.ID); len(qs) != 0 {
		t.Fatalf("asked again: %+v", qs)
	}
	if mustReconcile(t, f); f.fs.count() != 0 {
		t.Fatal("a dismissed address starts no run")
	}
}

// a known address is opened after each deploy; the lead hears only when it does not work
func TestDeployOpensTheAddress(t *testing.T) {
	old := deployWaits
	deployWaits = []time.Duration{0, 0}
	t.Cleanup(func() { deployWaits = old })
	f := setup(t)
	codes := []int{502, 200, 502, 502}
	site := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(codes[0])
		codes = codes[1:]
	}))
	defer site.Close()
	if _, _, _, err := f.st.SetMemory(f.p.ID, store.MemoryWrite{Key: deployAddressKey, Summary: "Production: " + site.URL, AuthorName: "You"}, true); err != nil {
		t.Fatal(err)
	}
	n := f.tm.HookNotifier()
	if err := f.tm.afterDeploy(n, f.p.ID, "Deploy shop"); err != nil || f.hasMessage(f.lead.ID, "Deploy shop") {
		t.Fatalf("it came up at the second try: nothing to tell (%v)", err)
	}
	if err := f.tm.afterDeploy(n, f.p.ID, "Deploy shop"); err != nil || !f.hasMessage(f.lead.ID, "it answers 502") {
		t.Fatalf("the lead should hear of it (%v)", err)
	}
	if qs, _ := f.st.ListOpenQuestions(f.p.ID); len(qs) != 0 {
		t.Fatalf("%+v", qs)
	}
}

// the agents know what runs by itself: the enabled hooks on tasks and git, the deploy named as such
func TestHooksInTheTurn(t *testing.T) {
	f := setup(t)
	f.task(t, "Checkout", f.rook, store.StatusQueued)
	f.hook(t, store.Hook{Name: "Ship it", Event: store.HookGitAfterPush, Branch: "main", Enabled: true, Text: "ssh root@10.0.0.1 'cd shop && git pull && docker compose up -d'"})
	f.hook(t, store.Hook{Name: "Docs", Event: store.HookEnteredColumn, Column: "done", Enabled: true, Action: store.HookActionInstruction, Text: "write the docs"})
	f.hook(t, store.Hook{Name: "Off one", Event: store.HookGitAfterCommit, Text: "true"})
	f.hook(t, store.Hook{Name: "Format", Event: store.HookPostToolUse, Enabled: true, Text: "gofmt"})
	mustReconcile(t, f)
	turn := f.fs.last(t, f.rook).Prompt
	for _, want := range []string{`After a push (main): "Ship it", this is the deploy, runs ssh root@10.0.0.1`, `When a task enters Done: "Docs"`, "Never ask the user to do by hand"} {
		if !strings.Contains(turn, want) {
			t.Errorf("missing %q in\n%s", want, turn)
		}
	}
	if strings.Contains(turn, "Off one") || strings.Contains(turn, `"Format"`) {
		t.Errorf("%s", turn)
	}
}
