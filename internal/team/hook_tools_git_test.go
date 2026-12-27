package team

import (
	"strings"
	"testing"

	"hobstack/internal/mcp"
	"hobstack/internal/store"
)

// twoFolders: the fixture's project with folders "web" and "api".
func twoFolders(t *testing.T, f *fixture) {
	t.Helper()
	p, _ := f.st.GetProject(f.p.ID)
	p.Folders[0].Name = "web"
	p.Folders = append(p.Folders, store.Folder{Name: "api", Path: t.TempDir()})
	if err := f.st.UpdateProject(p); err != nil {
		t.Fatal(err)
	}
	f.p, _ = f.st.GetProject(f.p.ID)
}

func TestCreateHookGit(t *testing.T) {
	f := setup(t)
	twoFolders(t, f)
	in := hookFields("Check", store.HookGitBeforePush, "instruction", "run the tests first")
	in.Branch, in.Folder = sp("main"), sp("api")
	text, err := f.tm.CreateHookFor(chatCaller(f, f.rook), in)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(text, "branch main") || !strings.Contains(text, "folder api") {
		t.Fatalf("answer %q", text)
	}
	list, _ := f.st.ListHooks(f.p.ID)
	if len(list) != 1 || list[0].Branch != "main" || list[0].FolderID == nil || *list[0].FolderID != f.p.Folders[1].ID {
		t.Fatalf("%+v", list)
	}
	// "" clears the folder
	if _, err := f.tm.UpdateHookFor(chatCaller(f, f.rook), "H-"+itoa(list[0].ID), mcp.HookFields{Folder: sp("")}); err != nil {
		t.Fatal(err)
	}
	if h, _ := f.st.GetHook(list[0].ID); h.FolderID != nil {
		t.Fatalf("folder not cleared: %v", *h.FolderID)
	}
}

func TestCreateHookGitUnknownFolder(t *testing.T) {
	f := setup(t)
	twoFolders(t, f)
	in := hookFields("Check", store.HookGitBeforePush, "instruction", "x")
	in.Folder = sp("nope")
	_, err := f.tm.CreateHookFor(chatCaller(f, f.rook), in)
	if err == nil || !strings.Contains(err.Error(), "web") || !strings.Contains(err.Error(), "api") {
		t.Fatalf("err %v", err)
	}
}

func TestCreateHookBranchNotGit(t *testing.T) {
	f := setup(t)
	in := hookFields("Check", store.HookTaskCreated, "instruction", "x")
	in.Branch = sp("main")
	if _, err := f.tm.CreateHookFor(chatCaller(f, f.rook), in); err == nil {
		t.Fatal("branch on a board event was accepted")
	}
}

func TestNeedsApprovalBranch(t *testing.T) {
	old := store.Hook{Event: store.HookGitBeforePush, Action: store.HookActionCommand, Text: "make test", Enabled: true}
	h := old
	h.Branch = "main"
	if !needsApproval(&old, h) {
		t.Fatal("a branch change of a command rule needs approval")
	}
	h = old
	id := int64(4)
	h.FolderID = &id
	if !needsApproval(&old, h) {
		t.Fatal("a folder change of a command rule needs approval")
	}
	if needsApproval(&old, old) {
		t.Fatal("no change")
	}
}

// changing the event away from git drops branch and folder
func TestHookEventChangeDropsGitFilters(t *testing.T) {
	f := setup(t)
	twoFolders(t, f)
	in := hookFields("Check", store.HookGitAfterCommit, "instruction", "x")
	in.Branch, in.Folder = sp("main"), sp("web")
	if _, err := f.tm.CreateHookFor(chatCaller(f, f.rook), in); err != nil {
		t.Fatal(err)
	}
	list, _ := f.st.ListHooks(f.p.ID)
	if _, err := f.tm.UpdateHookFor(chatCaller(f, f.rook), "H-"+itoa(list[0].ID), mcp.HookFields{Event: sp(store.HookTaskCreated)}); err != nil {
		t.Fatal(err)
	}
	if h, _ := f.st.GetHook(list[0].ID); h.Branch != "" || h.FolderID != nil {
		t.Fatalf("%+v", h)
	}
}

// an agent's command git rule goes to Needs you and, approved, keeps its branch and folder
func TestCreateHookGitCommandApproved(t *testing.T) {
	f := setup(t)
	twoFolders(t, f)
	in := hookFields("Tests", store.HookGitBeforePush, "command", "make test")
	in.Branch, in.Folder = sp("release/*"), sp("api")
	text, err := f.tm.CreateHookFor(chatCaller(f, f.rook), in)
	if err != nil || !strings.Contains(text, "approval") || !strings.Contains(text, "branch release/*") {
		t.Fatalf("%q %v", text, err)
	}
	reqs, _ := f.st.ListOpenHookRequests(f.p.ID)
	if len(reqs) != 1 {
		t.Fatalf("requests %+v", reqs)
	}
	h, err := f.tm.ApproveHookRequest(reqs[0].ID)
	if err != nil || h.Branch != "release/*" || h.FolderID == nil || *h.FolderID != f.p.Folders[1].ID {
		t.Fatalf("%+v %v", h, err)
	}
}
