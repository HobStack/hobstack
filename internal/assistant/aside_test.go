package assistant

import (
	"fmt"
	"strings"
	"testing"

	"hobstack/internal/runner"
	"hobstack/internal/store"
)

const (
	saysLine = `{"type":"assistant","message":{"role":"assistant","content":[{"type":"text","text":"Let me look at Probe's board."}]}}`
	callLine = `{"type":"assistant","message":{"role":"assistant","content":[{"type":"tool_use","id":"t1","name":"mcp__team__get_project","input":{}}]}}`
)

func (e *env) asides(t *testing.T) []string {
	t.Helper()
	rows, err := e.st.AssistantMessages(0, 100)
	if err != nil {
		t.Fatal(err)
	}
	var out []string
	for _, r := range rows {
		if r.Role == "aside" {
			out = append(out, r.Text)
		}
	}
	return out
}

func (e *env) hear(lines ...string) {
	for _, l := range lines {
		e.m.heard(e.m.cur, []byte(l))
	}
}

// What he writes before he looks something up shows at once; the answer itself comes only once, at the end.
func TestAsideBeforeATool(t *testing.T) {
	e := newEnv(t)
	if _, err := e.m.Send("how is Probe?", Page{}); err != nil {
		t.Fatal(err)
	}
	e.hear(`not json`, `{"type":"user","message":{"content":"x"}}`, saysLine)
	if got := e.asides(t); len(got) != 0 {
		t.Fatalf("not known yet to be an aside: %q", got)
	}
	e.hear(callLine, callLine)
	if got := e.asides(t); len(got) != 1 || got[0] != "Let me look at Probe's board." {
		t.Fatalf("%q", got)
	}
	e.hear(strings.Replace(saysLine, "Let me look at Probe's board.", "All is well.", 1), `{"type":"result","result":"All is well."}`)
	e.f.finish(0, runner.Outcome{Status: "done", Result: "All is well.", SessionID: "s1"})
	if got := e.asides(t); len(got) != 1 {
		t.Fatalf("the answer is not an aside: %q", got)
	}
	// a late line of a run that ended changes nothing
	e.m.heard(&run{id: "old", said: "late"}, []byte(callLine))
	if got := e.asides(t); len(got) != 1 {
		t.Fatalf("%q", got)
	}
}

func TestAsidesAreFew(t *testing.T) {
	e := newEnv(t)
	if _, err := e.m.Send("hi", Page{}); err != nil {
		t.Fatal(err)
	}
	for range 9 {
		e.hear(saysLine, callLine)
	}
	if got := e.asides(t); len(got) != maxAsides {
		t.Fatalf("%d", len(got))
	}
}

// Nobody waits for a run that started by itself: only its report shows.
func TestNoAsideWhenWoken(t *testing.T) {
	e := newFollowEnv(t)
	e.set(t, e.followed(t, "Search"), "done")
	e.pass(gatherNews)
	e.wantRuns(t, 1)
	e.hear(saysLine, callLine)
	if got := e.asides(t); len(got) != 0 {
		t.Fatalf("%q", got)
	}
}

// While it works, its status says which tool it uses; only the address and the file of the call go to the pages.
func TestStatusSaysWhatItDoes(t *testing.T) {
	e := newEnv(t)
	if _, err := e.m.Send("how is Probe?", Page{}); err != nil {
		t.Fatal(err)
	}
	if d := e.m.Status().Doing; d != nil {
		t.Fatalf("%+v", d)
	}
	e.hear(strings.Replace(callLine, `"input":{}`, `"input":{"project":"Probe"}`, 1))
	if d := e.m.Status().Doing; d == nil || d.Name != "mcp__team__get_project" || d.About != "" {
		t.Fatalf("no such project: %+v", d)
	}
	p := store.Project{Name: "Payment Service", Workdir: t.TempDir(), MaxParallel: 1}
	if _, err := e.st.CreateProject(&p); err != nil {
		t.Fatal(err)
	}
	for _, in := range []string{`{"project":"payment service"}`, fmt.Sprintf(`{"project":%d}`, p.ID), fmt.Sprintf(`{"path":"/api/projects/%d/links"}`, p.ID)} {
		e.hear(strings.Replace(callLine, `"input":{}`, `"input":`+in, 1))
		if d := e.m.Status().Doing; d == nil || d.About != "Payment Service" {
			t.Fatalf("%s: %+v", in, d)
		}
	}
	e.hear(strings.Replace(callLine, `"input":{}`, `"input":{"project":"Payment Service","agent":"Mara"}`, 1))
	if d := e.m.Status().Doing; d == nil || d.About != "Mara" {
		t.Fatalf("%+v", d)
	}
	e.hear(`{"type":"assistant","message":{"content":[{"type":"tool_use","name":"WebFetch","input":{"url":"https://go.dev"}}]}}`)
	if d := e.m.Status().Doing; d == nil || d.Input.URL != "https://go.dev" {
		t.Fatalf("%+v", d)
	}
	e.f.finish(0, runner.Outcome{Status: "done", Result: "Well.", SessionID: "s1"})
	if d := e.m.Status().Doing; d != nil {
		t.Fatalf("after the run: %+v", d)
	}
}
