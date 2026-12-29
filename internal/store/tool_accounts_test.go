package store

import (
	"errors"
	"path/filepath"
	"testing"
)

func TestToolAccounts(t *testing.T) {
	st := newStore(t)
	st.Root = "/data"
	a, err := st.AddToolAccount("grok", "Work")
	if err != nil || a.Env()[0] != "GROK_AUTH_PATH="+filepath.Join("/data", "grok", "accounts", "1", "auth.json") {
		t.Fatalf("%+v, %v", a, err)
	}
	if _, err := st.AddToolAccount("grok", "work"); !errors.Is(err, ErrConflict) {
		t.Fatalf("same name: %v", err)
	}
	// another provider: its own names, and an id is only its own
	c, err := st.AddToolAccount("codex", "Work")
	if err != nil || c.Env()[0] != "CODEX_HOME="+filepath.Join("/data", "codex", "accounts", "2") {
		t.Fatalf("%+v, %v", c, err)
	}
	if _, err := st.ToolAccount("grok", c.ID); !errors.Is(err, ErrNotFound) {
		t.Fatalf("a Codex account as a Grok one: %v", err)
	}
	p := Project{Name: "P", Workdir: "/w", ToolAccounts: ToolAccounts{"grok": a.ID}}
	if _, err := st.CreateProject(&p); err != nil {
		t.Fatal(err)
	}
	env, err := st.ProjectEnv(p.ID)
	if err != nil || len(env) != 1 || env[0] != a.Env()[0] {
		t.Fatalf("env = %v, %v", env, err)
	}
	if err := st.DeleteToolAccount("grok", a.ID); !errors.Is(err, ErrAccountInUse) {
		t.Fatalf("deleted while a project uses it: %v", err)
	}
	if err := st.SetProjectToolAccounts(p.ID, nil); err != nil {
		t.Fatal(err)
	}
	if env, _ := st.ProjectEnv(p.ID); len(env) != 0 {
		t.Fatalf("Default: env = %v", env)
	}
	if err := st.DeleteToolAccount("grok", a.ID); err != nil {
		t.Fatal(err)
	}
}
