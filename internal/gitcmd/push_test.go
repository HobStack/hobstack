package gitcmd

import (
	"reflect"
	"testing"
)

func TestPushDests(t *testing.T) {
	info := BranchInfo{Current: "feature-x", Upstream: "origin/feature-x", Local: []string{"main", "feature-x"}}
	cases := []struct {
		args []string
		want []PushTarget
	}{
		{nil, []PushTarget{{"origin", "feature-x"}}},
		{[]string{"origin", "HEAD:main"}, []PushTarget{{"origin", "main"}}},
		{[]string{"origin", "+dev:refs/heads/release/1"}, []PushTarget{{"origin", "release/1"}}},
		{[]string{"origin", "main"}, []PushTarget{{"origin", "main"}}},
		{[]string{"-u", "origin", "feature-x"}, []PushTarget{{"origin", "feature-x"}}},
		{[]string{"origin", ":old"}, nil},
		{[]string{"--delete", "origin", "old"}, nil},
		{[]string{"--tags"}, nil},
		{[]string{"origin", "v1.0"}, []PushTarget{{"origin", "v1.0"}}},
		{[]string{"origin", "refs/tags/v1"}, nil},
		{[]string{"--all", "origin"}, []PushTarget{{"origin", "main"}, {"origin", "feature-x"}}},
		{[]string{"-o", "ci.skip", "origin", "main"}, []PushTarget{{"origin", "main"}}},
		{[]string{"--repo=up"}, []PushTarget{{"up", "feature-x"}}},
		{[]string{"--follow-tags"}, []PushTarget{{"origin", "feature-x"}}},
		{[]string{"origin", "HEAD"}, []PushTarget{{"origin", "feature-x"}}},
		{[]string{"origin", "refs/heads/*:refs/heads/*"}, nil},
	}
	for _, c := range cases {
		if got := PushDests(c.args, info); !reflect.DeepEqual(got, c.want) {
			t.Errorf("%v: got %v, want %v", c.args, got, c.want)
		}
	}
}

func TestPushDestsNoUpstream(t *testing.T) {
	got := PushDests(nil, BranchInfo{Current: "dev"})
	if !reflect.DeepEqual(got, []PushTarget{{"origin", "dev"}}) {
		t.Fatalf("got %v", got)
	}
}

func TestPushDestsUpstreamOtherName(t *testing.T) {
	got := PushDests(nil, BranchInfo{Current: "dev", Upstream: "up/develop"})
	if !reflect.DeepEqual(got, []PushTarget{{"up", "develop"}}) {
		t.Fatalf("got %v", got)
	}
}

func TestPushDestsDetached(t *testing.T) {
	if got := PushDests(nil, BranchInfo{Detached: true}); got != nil {
		t.Fatalf("got %v", got)
	}
}
