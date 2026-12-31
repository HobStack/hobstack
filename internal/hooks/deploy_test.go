package hooks

import (
	"testing"
	"time"

	"hobstack/internal/store"
)

func TestDeploys(t *testing.T) {
	for _, c := range []struct {
		name, command string
		want          bool
	}{
		{"Deploy bot on git push", "./up.sh", true},
		{"On push", "make deploy", true},
		{"On push", "ssh -o BatchMode=yes root@10.0.0.1 'cd shop && git pull && docker compose up -d --build'", true},
		{"On push", "npm run build && vercel --prod", true},
		{"On push", "kubectl rollout restart deployment/shop", true},
		{"Lint", "npm run lint", false},
		{"Uptime", "ssh root@10.0.0.1 uptime", false},
		{"Local services", "git pull && docker compose up -d", false},
		{"Pods", "kubectl get pods", false},
	} {
		if got := Deploys(c.name, c.command); got != c.want {
			t.Errorf("Deploys(%q, %q) = %v", c.name, c.command, got)
		}
	}
}

// only a deploy that went through is told, on a task or not
func TestDeployedIsTold(t *testing.T) {
	e := setup(t)
	e.rule(t, store.Hook{Name: "Deploy shop", Event: store.HookGitAfterPush, Text: "./up.sh"})
	e.rule(t, store.Hook{Name: "Lint", Event: store.HookGitAfterCommit, Text: "npm run lint"})
	run := func(event string, code int) {
		t.Helper()
		e.m.Git(e.gitEvent(event, "main"))
		e.next(t).done <- code
		e.waitFinished(t)
	}
	run(store.HookGitAfterPush, 1)
	run(store.HookGitAfterCommit, 0)
	select {
	case n := <-e.n.deploys:
		t.Fatalf("told: %+v", n)
	default:
	}
	run(store.HookGitAfterPush, 0)
	select {
	case n := <-e.n.deploys:
		if n.taskID != e.project.ID || n.text != "Deploy shop" {
			t.Fatalf("%+v", n)
		}
	case <-time.After(wait):
		t.Fatal("the deploy was not told")
	}
}
