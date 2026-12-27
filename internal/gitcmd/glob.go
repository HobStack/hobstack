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
	return matchSegs(collapseStars(strings.Split(pattern, "/")), strings.Split(branch, "/"))
}

// collapseStars: consecutive "**" segments mean the same as one.
func collapseStars(p []string) []string {
	out := p[:0:0]
	for _, s := range p {
		if s == "**" && len(out) > 0 && out[len(out)-1] == "**" {
			continue
		}
		out = append(out, s)
	}
	return out
}

// matchSegs matches the segments with a table (dp[i][j]: p[i:] matches b[j:]), so many "**" cannot
// backtrack exponentially: at most len(p) x len(b) segment comparisons.
func matchSegs(p, b []string) bool {
	dp := make([][]bool, len(p)+1)
	for i := range dp {
		dp[i] = make([]bool, len(b)+1)
	}
	dp[len(p)][len(b)] = true
	for i := len(p) - 1; i >= 0; i-- {
		for j := len(b); j >= 0; j-- {
			if p[i] == "**" {
				dp[i][j] = dp[i+1][j] || (j < len(b) && dp[i][j+1])
				continue
			}
			if j < len(b) {
				ok, err := path.Match(p[i], b[j])
				dp[i][j] = err == nil && ok && dp[i+1][j+1]
			}
		}
	}
	return dp[0][0]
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
