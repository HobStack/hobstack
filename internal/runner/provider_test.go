package runner

import "testing"

type stubRunner struct {
	id   string
	kind Kind
	caps Caps
}

func (s stubRunner) ID() string                    { return s.id }
func (s stubRunner) Kind() Kind                    { return s.kind }
func (s stubRunner) Caps() Caps                    { return s.caps }
func (s stubRunner) Binary() string                { return "stub" }
func (s stubRunner) Compile(Request) (Spec, error) { return Spec{}, nil }
func (s stubRunner) NewTracker() Tracker           { return nil }
func (s stubRunner) Env(extra, hook []string) []string {
	return append(append([]string{}, extra...), hook...)
}

func TestRegistryLookupAndDefault(t *testing.T) {
	m := NewManager("claude", t.TempDir())
	if m.Default() != nil {
		t.Fatal("a new Manager has no runner until one is registered")
	}
	a := stubRunner{id: "claude", kind: KindCLI, caps: Caps{MCP: true, Resume: true}}
	b := stubRunner{id: "opencode", kind: KindCLI, caps: Caps{Shell: true}}
	m.Register(a)
	m.Register(b)
	if m.Default().ID() != "claude" {
		t.Fatalf("first registered is the default, got %s", m.Default().ID())
	}
	got, ok := m.Lookup("opencode")
	if !ok || got.Caps().Shell != true || got.Caps().MCP {
		t.Fatalf("lookup opencode: ok=%v caps=%+v", ok, got.Caps())
	}
	m.Use(b)
	if m.Default().ID() != "opencode" {
		t.Fatalf("Use: default = %s", m.Default().ID())
	}
}

func TestStartWithoutRunner(t *testing.T) {
	m := NewManager("claude", t.TempDir())
	if _, err := m.Start(Request{Key: "k", Dir: t.TempDir()}, nil); err != ErrNoRunner {
		t.Fatalf("err = %v", err)
	}
}

func TestStartAPIRunnerRefused(t *testing.T) {
	m := NewManager("claude", t.TempDir())
	m.Use(stubRunner{id: "api", kind: KindAPI})
	if _, err := m.Start(Request{Key: "k", Dir: t.TempDir()}, nil); err != ErrAPIRunner {
		t.Fatalf("err = %v", err)
	}
}

func TestCodingCaps(t *testing.T) {
	ok := stubRunner{id: "ok", kind: KindCLI, caps: Caps{WriteFiles: true, MCP: true}}
	if !CodingCaps(ok) {
		t.Fatal("cli+write+mcp")
	}
	noWrite := stubRunner{id: "ro", kind: KindCLI, caps: Caps{MCP: true}}
	if CodingCaps(noWrite) {
		t.Fatal("read-only runner must not pass coding caps")
	}
	api := stubRunner{id: "api", kind: KindAPI, caps: Caps{WriteFiles: true, MCP: true}}
	if CodingCaps(api) {
		t.Fatal("API runner is not a coding CLI")
	}
}

func TestStartNeedCodingRefused(t *testing.T) {
	m := NewManager("claude", t.TempDir())
	m.Use(stubRunner{id: "ro", kind: KindCLI, caps: Caps{MCP: true}})
	if _, err := m.Start(Request{Key: "k", Dir: t.TempDir(), NeedCoding: true}, nil); err != ErrCaps {
		t.Fatalf("err = %v", err)
	}
}

func TestRequestZeroValue(t *testing.T) {
	var req Request
	if req.Fork || req.BudgetUSD != 0 || req.AllowTools != nil || req.Resume != "" {
		t.Fatalf("%+v", req)
	}
	if KindCLI != "cli" || KindAPI != "api" {
		t.Fatalf("kinds %q %q", KindCLI, KindAPI)
	}
}
