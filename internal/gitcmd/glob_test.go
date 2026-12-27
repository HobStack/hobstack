package gitcmd

import (
	"strings"
	"testing"
	"time"
)

func TestMatchBranch(t *testing.T) {
	cases := []struct {
		p, b string
		want bool
	}{
		{"", "x", true},
		{"main", "main", true},
		{"main", "mainx", false},
		{"release/*", "release/1", true},
		{"release/*", "release/1/a", false},
		{"release/**", "release/1/a", true},
		{"*", "feature/x", false},
		{"v*", "v1.2.0", true},
		{"**", "a/b", true},
	}
	for _, c := range cases {
		if got := MatchBranch(c.p, c.b); got != c.want {
			t.Errorf("MatchBranch(%q, %q) = %v", c.p, c.b, got)
		}
	}
}

func TestValidPattern(t *testing.T) {
	if ValidPattern("[") == nil {
		t.Error("[ accepted")
	}
	if err := ValidPattern("release/**"); err != nil {
		t.Error(err)
	}
	if ValidPattern(strings.Repeat("a", 201)) == nil {
		t.Error("201 chars accepted")
	}
}

// many ** segments must not backtrack exponentially (an agent can save any pattern of 200 characters)
func TestMatchBranchManyStars(t *testing.T) {
	p := strings.Repeat("**/", 60) + "zz"
	if ValidPattern(p) != nil {
		t.Skip("pattern refused")
	}
	b := strings.Repeat("a/", 40) + "b"
	done := make(chan bool)
	go func() { done <- MatchBranch(p, b) }()
	select {
	case got := <-done:
		if got {
			t.Fatal("matched")
		}
	case <-time.After(time.Second):
		t.Fatal("MatchBranch took over a second")
	}
	if !MatchBranch("**/**/release/**/x", "release/1/x") || MatchBranch("**/**/release/*", "a/release/1/x") {
		t.Fatal("** semantics changed")
	}
}
