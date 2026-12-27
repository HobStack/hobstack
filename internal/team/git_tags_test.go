package team

import (
	"testing"

	"hobstack/internal/store"
)

func TestCheckTagsEndToEnd(t *testing.T) {
	f, s, repo, other := remoteFixture(t)
	h := store.Hook{ProjectID: f.p.ID, Name: "release", Event: store.HookGitNewVersion, Branch: "v*", Action: store.HookActionCommand, Text: "true", Enabled: true}
	if err := f.st.CreateHook(&h); err != nil {
		t.Fatal(err)
	}
	f.tm.checkTags(f.p.ID, repo) // records
	if len(s.gitEvents()) != 0 {
		t.Fatalf("events on the first look: %+v", s.gitEvents())
	}
	gitT(t, other, "tag", "v1.2")
	gitT(t, other, "push", "-q", "origin", "v1.2")
	f.tm.checkTags(f.p.ID, repo)
	evs := s.gitEvents()
	if len(evs) != 1 || evs[0].Event != store.HookGitNewVersion || evs[0].Branch != "v1.2" || evs[0].To == "" || evs[0].Remote != "origin" {
		t.Fatalf("events %+v", evs)
	}
	f.tm.checkTags(f.p.ID, repo)
	if len(s.gitEvents()) != 1 {
		t.Fatalf("fired twice: %+v", s.gitEvents())
	}
	// the pattern filter is applied by the hooks manager; the event itself still comes
	gitT(t, other, "tag", "nightly")
	gitT(t, other, "push", "-q", "origin", "nightly")
	f.tm.checkTags(f.p.ID, repo)
	if len(s.gitEvents()) != 2 {
		t.Fatalf("events %+v", s.gitEvents())
	}
}

func TestCheckTagsWithoutRule(t *testing.T) {
	f, s, repo, other := remoteFixture(t) // only a remote-commits rule
	gitT(t, other, "tag", "v9")
	gitT(t, other, "push", "-q", "origin", "v9")
	f.tm.checkTags(f.p.ID, repo)
	if len(s.gitEvents()) != 0 {
		t.Fatalf("events %+v", s.gitEvents())
	}
	if _, ok, _ := f.st.GitSeen(repo + "#tags"); ok {
		t.Fatal("ls-remote ran without a New version rule")
	}
}
