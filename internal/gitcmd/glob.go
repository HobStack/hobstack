package gitcmd

import (
	"errors"
	"path"
	"strings"
)

// MaxPattern is the longest branch / tag pattern a rule takes.
const MaxPattern = 200

// MatchBranch: whether a branch (or tag) name matches a rule's pattern. "" matches anything; "*" matches
// within one path segment ("release/*" takes release/1, not release/1/a); "**" matches any number of segments.
func MatchBranch(pattern, branch string) bool {
	if pattern == "" {
		return true
	}
	return matchSegs(strings.Split(pattern, "/"), strings.Split(branch, "/"))
}

func matchSegs(p, b []string) bool {
	if len(p) == 0 {
		return len(b) == 0
	}
	if p[0] == "**" {
		for i := 0; i <= len(b); i++ {
			if matchSegs(p[1:], b[i:]) {
				return true
			}
		}
		return false
	}
	if len(b) == 0 {
		return false
	}
	ok, err := path.Match(p[0], b[0])
	return err == nil && ok && matchSegs(p[1:], b[1:])
}

// ValidPattern checks a rule's branch / tag pattern.
func ValidPattern(pattern string) error {
	if len(pattern) > MaxPattern {
		return errors.New("branch must be at most 200 characters")
	}
	for _, seg := range strings.Split(pattern, "/") {
		if seg == "**" {
			continue
		}
		if _, err := path.Match(seg, ""); err != nil {
			return errors.New("branch is not a valid pattern (use names, * and **)")
		}
	}
	return nil
}
