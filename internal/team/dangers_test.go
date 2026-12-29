package team

import (
	"slices"
	"strings"
	"testing"

	"hobstack/internal/prompt"
	"hobstack/internal/runner"
	"hobstack/internal/store"
)

func TestAskPermissionOnTask(t *testing.T) {
	f := setup(t)
	task := f.task(t, "Rebuild the tables", f.rook, store.StatusInProgress)
	c := f.workerCaller(f.rook, task.ID)
	if _, err := f.tm.AskPermission(c, "", "nope", "", ""); err == nil || !strings.Contains(err.Error(), "files, data, git") || !strings.Contains(err.Error(), "effect:") {
		t.Fatal(err)
	}
	const cmd = "npx prisma migrate reset"
	txt, err := f.tm.AskPermission(c, cmd, "data", "Empties the local database shop", "the schema changed")
	if err != nil || !strings.Contains(txt, "T-1 waits") {
		t.Fatalf("%q %v", txt, err)
	}
	reqs, _ := f.st.ListOpenAccessRequests(f.p.ID)
	if len(reqs) != 1 || reqs[0].Kind != store.AccessDanger || reqs[0].Detail != cmd || reqs[0].Effect != "Empties the local database shop" {
		t.Fatalf("%+v", reqs)
	}
	if ok, _ := f.st.HasOpenAccessRequest(f.rook.ID, task.ID); !ok {
		t.Fatal("the task should wait")
	}
	if err := f.tm.AllowCommandForTask(reqs[0].ID); err != nil {
		t.Fatal(err)
	}
	pending, _ := f.st.Undelivered(f.rook.ID)
	if len(pending) == 0 || !strings.Contains(pending[len(pending)-1].Text, "exactly as you sent it:\n"+cmd) {
		t.Fatalf("%+v", pending)
	}
	f.wantStatus(t, task.Number, store.StatusQueued)
	if turn := f.tm.dangerTurn(f.p.ID, f.rook.ID, task.ID); !strings.Contains(turn, "- "+cmd) || !strings.Contains(turn, "git push (not forced)") {
		t.Fatal(turn)
	}
	if txt, _ := f.tm.AskPermission(c, cmd, "data", "x", "y"); !strings.Contains(txt, "already allowed") {
		t.Fatal(txt)
	}
	// only there
	if a, _ := f.st.ApprovedCommands(f.rook.ID, 0); len(a) != 0 {
		t.Fatal(a)
	}
}

func TestAskPermissionRefusedAndInChat(t *testing.T) {
	f := setup(t)
	chat := f.workerCaller(f.rook, 0)
	if _, err := f.tm.AskPermission(chat, "sudo ls", "admin", "Lists files", "to look"); err == nil {
		t.Fatal("a blocked one accepted in chat")
	}
	if _, err := f.tm.AskPermission(chat, "ssh box uptime", "remote", "Looks at the server", "you asked"); err != nil {
		t.Fatal(err)
	}
	reqs, _ := f.st.ListOpenAccessRequests(f.p.ID)
	if err := f.tm.KeepBlocked(reqs[0].ID); err != nil {
		t.Fatal(err)
	}
	pending, _ := f.st.Undelivered(f.rook.ID)
	if len(pending) == 0 || !strings.Contains(pending[len(pending)-1].Text, "did not allow this command: ssh box uptime") {
		t.Fatalf("%+v", pending)
	}
	f.tm.AskPermission(chat, "ssh box uptime", "remote: Connects to another computer or sends files to it", "Looks at the server", "you asked")
	reqs, _ = f.st.ListOpenAccessRequests(f.p.ID)
	if err := f.tm.AllowCommandForTask(reqs[0].ID); err != nil {
		t.Fatal(err)
	}
	if a, _ := f.st.ApprovedCommands(f.rook.ID, 0); !slices.Equal(a, []string{"ssh box uptime"}) {
		t.Fatal(a)
	}
}

func TestDangerAllowedInProject(t *testing.T) {
	f := setup(t)
	one, two := f.task(t, "A", f.rook, store.StatusInProgress), f.task(t, "B", f.vera, store.StatusInProgress)
	for _, x := range []struct {
		a store.Agent
		t store.Task
		c string
	}{{f.rook, one, "ssh a ls"}, {f.vera, two, "scp x b:/y"}} {
		f.tm.work.Lock()
		f.tm.recordDenials(activeRun{projectID: f.p.ID, taskID: x.t.ID}, x.a, []runner.Denial{{Tool: "Bash", Detail: x.c, Command: x.c}})
		f.tm.work.Unlock()
	}
	reqs, _ := f.st.ListOpenAccessRequests(f.p.ID)
	if len(reqs) != 2 || reqs[0].Prefix != "remote" || reqs[1].Detail != "scp x b:/y" {
		t.Fatalf("%+v", reqs)
	}
	if err := f.tm.AllowCommandInProject(reqs[0].ID); err != nil {
		t.Fatal(err)
	}
	if open, _ := f.st.ListOpenAccessRequests(f.p.ID); len(open) != 0 {
		t.Fatalf("%+v", open)
	}
	rules, _ := f.tm.EffectiveCommandRules(f.p.ID)
	if mode, _ := prompt.MatchCommand("sftp box", rules); mode != store.CmdAllow {
		t.Fatal(mode)
	}
}

// exact commands win over the descriptions of their level and of the level above, and keep their own cards
func TestExactCommandsOverDescriptions(t *testing.T) {
	f := setup(t)
	mode := func(cmd string) string {
		rules, err := f.tm.EffectiveCommandRules(f.p.ID)
		if err != nil {
			t.Fatal(err)
		}
		m, _ := prompt.MatchCommand(cmd, rules)
		return m
	}
	f.st.SetCommandRules(0, []store.CommandRule{{Prefix: "ssh", Mode: store.CmdAllow}, {Prefix: "rsync", Mode: store.CmdAsk}})
	if mode("ssh a") != store.CmdAllow || mode("scp a b:c") != store.CmdAsk {
		t.Fatal("a global exact command")
	}
	if _, ok := f.tm.dangerOf(f.p.ID, "rsync"); ok {
		t.Fatal("an exact rule has its own card")
	}
	f.st.SetDangerMode(f.p.ID, "remote", store.CmdBlock)
	if mode("ssh a") != store.CmdBlock {
		t.Fatal("the project's description over the global command")
	}
	f.st.SetCommandRules(f.p.ID, []store.CommandRule{{Prefix: "ssh", Mode: store.CmdAllow}})
	if mode("ssh a") != store.CmdAllow || mode("scp a b:c") != store.CmdBlock {
		t.Fatal("the project's exact command over its description")
	}
	if turn := f.tm.dangerTurn(f.p.ID, f.rook.ID, 0); !strings.Contains(turn, "here: ssh") {
		t.Fatal(turn)
	}
}
