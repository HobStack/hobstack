package gitcmd

import (
	"strings"
	"testing"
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
