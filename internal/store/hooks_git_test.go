package store

import (
	"strings"
	"testing"
)

func TestCheckHookGit(t *testing.T) {
	ok := Hook{Name: "T", Event: HookGitBeforePush, Action: HookActionCommand, Text: "make test", Branch: "release/*"}
	if err := CheckHook(ok, nil); err != nil {
		t.Fatal(err)
	}
	for _, ev := range []string{HookGitBeforeCommit, HookGitAfterCommit, HookGitAfterPush, HookGitRemoteCommits, HookGitNewVersion} {
		h := ok
		h.Event = ev
		if err := CheckHook(h, nil); err != nil {
			t.Errorf("%s: %v", ev, err)
		}
	}
	cases := []struct {
		mod  func(h *Hook)
		want string
	}{
		{func(h *Hook) { h.Event = HookPostToolUse }, "branch is only for git events"},
		{func(h *Hook) { h.Matcher = "Bash" }, "matcher is only for PreToolUse and PostToolUse"},
		{func(h *Hook) { h.Branch = "[" }, "branch"},
		{func(h *Hook) { h.Event = HookTaskCreated; h.Branch = ""; id := int64(1); h.FolderID = &id }, "folder is only for git events"},
	}
	for i, c := range cases {
		h := ok
		c.mod(&h)
		if err := CheckHook(h, nil); err == nil || !strings.Contains(err.Error(), c.want) {
			t.Errorf("case %d: %v, want %q", i, err, c.want)
		}
	}
	if !IsGitHookEvent(HookGitNewVersion) || IsGitHookEvent(HookStop) {
		t.Error("IsGitHookEvent")
	}
	if !IsGitBeforeEvent(HookGitBeforeCommit) || IsGitBeforeEvent(HookGitAfterPush) {
		t.Error("IsGitBeforeEvent")
	}
	if !IsCompiledHookEvent(HookGitBeforePush) || !IsCompiledHookEvent(HookStop) || IsCompiledHookEvent(HookGitAfterCommit) {
		t.Error("IsCompiledHookEvent")
	}
}

func TestHookGitRoundTrip(t *testing.T) {
	s := newStore(t)
	p, _ := newProject(t, s)
	folders, _ := s.ListFolders(p.ID)
	fid := folders[0].ID
	h := Hook{ProjectID: p.ID, Name: "t", Event: HookGitBeforePush, Action: HookActionCommand, Text: "x", Branch: "main", FolderID: &fid, Enabled: true}
	if err := s.CreateHook(&h); err != nil {
		t.Fatal(err)
	}
	got, err := s.GetHook(h.ID)
	if err != nil || got.Branch != "main" || got.FolderID == nil || *got.FolderID != fid {
		t.Fatalf("got %+v, %v", got, err)
	}
	got.Branch = "dev"
	got.FolderID = nil
	if err := s.UpdateHook(&got); err != nil {
		t.Fatal(err)
	}
	again, _ := s.GetHook(h.ID)
	if again.Branch != "dev" || again.FolderID != nil {
		t.Fatalf("after update %+v", again)
	}
	// a folder of another project
	p2, _ := newProject(t, s)
	f2, _ := s.ListFolders(p2.ID)
	other := f2[0].ID
	bad := Hook{ProjectID: p.ID, Name: "b", Event: HookGitAfterPush, Action: HookActionCommand, Text: "x", FolderID: &other}
	if err := s.CreateHook(&bad); err == nil || !strings.Contains(err.Error(), "folder is not a folder of this project") {
		t.Fatalf("create with another project's folder: %v", err)
	}
	again.FolderID = &other
	if err := s.UpdateHook(&again); err == nil || !strings.Contains(err.Error(), "folder is not a folder of this project") {
		t.Fatalf("update with another project's folder: %v", err)
	}
}

func TestHookFolderGone(t *testing.T) {
	s := newStore(t)
	p, _ := newProject(t, s)
	fid := int64(987654) // a folder id that is not (or no longer) in the project, as after removing the folder
	if _, err := s.db.Exec(`INSERT INTO project_hooks (project_id, name, event, action, text, enabled, position, branch, folder_id, created_at, updated_at)
		VALUES (?, 'g', ?, 'command', 'x', 1, 1, '', ?, ?, ?)`, p.ID, HookGitAfterPush, fid, now(), now()); err != nil {
		t.Fatal(err)
	}
	list, err := s.ListHooks(p.ID)
	if err != nil || len(list) == 0 {
		t.Fatalf("list: %v", err)
	}
	var g Hook
	for _, h := range list {
		if h.Name == "g" {
			g = h
		}
	}
	if g.FolderID == nil || *g.FolderID != fid {
		t.Fatalf("folder id lost: %+v", g)
	}
}

func TestHookRunWithoutTask(t *testing.T) {
	s := newStore(t)
	p, lead := newProject(t, s)
	task := &Task{ProjectID: p.ID, Title: "t", AssigneeID: lead.ID}
	if err := s.CreateTask(task); err != nil {
		t.Fatal(err)
	}
	r := HookRun{ProjectID: p.ID, HookID: 42, HookName: "h", Event: HookGitAfterPush, Folder: "/r", Branch: "main", Status: HookStatusRunning}
	if err := s.CreateHookRun(&r); err != nil {
		t.Fatal(err)
	}
	runs, err := s.ListHookRunsByHook(42, 5)
	if err != nil || len(runs) != 1 || runs[0].TaskID != 0 || runs[0].Folder != "/r" || runs[0].Branch != "main" {
		t.Fatalf("by hook: %+v %v", runs, err)
	}
	if tr, _ := s.ListHookRuns(task.ID); len(tr) != 0 {
		t.Fatalf("task runs: %+v", tr)
	}
	for i := 0; i < 6; i++ {
		x := HookRun{ProjectID: p.ID, HookID: 42, HookName: "h", Event: HookGitAfterPush, Status: HookStatusDone}
		s.CreateHookRun(&x)
	}
	runs, _ = s.ListHookRunsByHook(42, 5)
	if len(runs) != 5 || runs[0].ID < runs[4].ID {
		t.Fatalf("limit / order: %d", len(runs))
	}
	got, err := s.InterruptHookRuns()
	if err != nil || len(got) != 1 || got[0].ID != r.ID {
		t.Fatalf("interrupt: %+v %v", got, err)
	}
}

func TestGitSeen(t *testing.T) {
	s := newStore(t)
	if _, ok, err := s.GitSeen("/r"); ok || err != nil {
		t.Fatalf("fresh: %v %v", ok, err)
	}
	if err := s.SetGitSeen("/r", map[string]string{"origin/main": "a"}); err != nil {
		t.Fatal(err)
	}
	m, ok, err := s.GitSeen("/r")
	if !ok || err != nil || m["origin/main"] != "a" || len(m) != 1 {
		t.Fatalf("got %v %v %v", m, ok, err)
	}
	if err := s.SetGitSeen("/r", map[string]string{}); err != nil {
		t.Fatal(err)
	}
	m, ok, _ = s.GitSeen("/r")
	if !ok || len(m) != 0 {
		t.Fatalf("empty: %v %v", m, ok)
	}
	if _, ok, _ := s.GitSeen("/other"); ok {
		t.Fatal("other checkout recorded")
	}
}

// an agent's command git rule keeps its branch and folder through the request and the approval (create and update)
func TestHookRequestKeepsBranchFolder(t *testing.T) {
	s := newStore(t)
	p, lead := newProject(t, s)
	fid := p.Folders[0].ID
	req := HookRequest{ProjectID: p.ID, AgentID: lead.ID, Hook: Hook{ProjectID: p.ID, Name: "Tests", Event: HookGitBeforePush,
		Action: HookActionCommand, Text: "make test", Enabled: true, Branch: "release/*", FolderID: &fid}}
	if err := s.AddHookRequest(&req); err != nil {
		t.Fatal(err)
	}
	got, err := s.GetHookRequest(req.ID)
	if err != nil || got.Hook.Branch != "release/*" || got.Hook.FolderID == nil || *got.Hook.FolderID != fid {
		t.Fatalf("request %+v %v", got.Hook, err)
	}
	h, err := s.ApplyHookRequest(req.ID)
	if err != nil || h.Branch != "release/*" || h.FolderID == nil {
		t.Fatalf("applied %+v %v", h, err)
	}
	// an update request of the text keeps the rule's filters
	h.Text = "make test-all"
	up := HookRequest{ProjectID: p.ID, AgentID: lead.ID, Hook: h}
	if err := s.AddHookRequest(&up); err != nil {
		t.Fatal(err)
	}
	h2, err := s.ApplyHookRequest(up.ID)
	if err != nil || h2.Branch != "release/*" || h2.FolderID == nil || *h2.FolderID != fid || h2.Text != "make test-all" {
		t.Fatalf("updated %+v %v", h2, err)
	}
}
