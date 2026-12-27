package gitwatch

import (
	"reflect"
	"testing"
)

func yes(a, b string) bool { return true }

func TestRemoteFastForward(t *testing.T) {
	got := RemoteChanges(map[string]string{"origin/main": "a"}, map[string]string{"origin/main": "b"}, yes, func(f, to string) int { return 2 })
	want := []Change{{Event: EventRemoteCommits, Branch: "main", Remote: "origin", From: "a", To: "b", Commits: 2}}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("got %+v", got)
	}
}

func TestRemoteOwnPush(t *testing.T) {
	if got := RemoteChanges(map[string]string{"origin/main": "a"}, map[string]string{"origin/main": "b"}, yes, func(f, to string) int { return 0 }); len(got) != 0 {
		t.Fatalf("got %+v", got)
	}
}

func TestRemoteForcePush(t *testing.T) {
	got := RemoteChanges(map[string]string{"origin/main": "a"}, map[string]string{"origin/main": "c"},
		func(a, b string) bool { return false }, func(f, to string) int { return 1 })
	if len(got) != 1 || got[0].Commits != 1 || got[0].From != "a" {
		t.Fatalf("got %+v", got)
	}
}

func TestRemoteDeleted(t *testing.T) {
	if got := RemoteChanges(map[string]string{"origin/old": "a"}, map[string]string{}, yes, func(f, to string) int { return 1 }); len(got) != 0 {
		t.Fatalf("got %+v", got)
	}
}

func TestRemoteNewBranch(t *testing.T) {
	got := RemoteChanges(map[string]string{}, map[string]string{"origin/feat": "z"}, yes, func(f, to string) int { return 4 })
	if len(got) != 1 || got[0].Branch != "feat" || got[0].From != "" || got[0].Commits != 4 {
		t.Fatalf("got %+v", got)
	}
}
