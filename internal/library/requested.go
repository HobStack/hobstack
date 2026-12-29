package library

import (
	"regexp"
	"strings"
)

// skillAsk: a user message that starts with "/<name>" (the first word).
var skillAsk = regexp.MustCompile(`^/(\S+)`)

// RequestedSkills: the skills called with "/" at the start of the user's messages (asks = their
// texts), as full names ("hobstack-library:x"), in order of first appearance, without duplicates. A "/x" that is not an
// enabled skill is ignored.
func RequestedSkills(asks []string, skills []SkillInfo) []string {
	have := make(map[string]bool, len(skills))
	for _, s := range skills {
		have[s.Name] = true
	}
	var out []string
	seen := map[string]bool{}
	for _, text := range asks {
		m := skillAsk.FindStringSubmatch(text)
		if m == nil {
			continue
		}
		name := strings.TrimPrefix(m[1], PluginName+":")
		if !have[name] || seen[name] {
			continue
		}
		seen[name] = true
		out = append(out, PluginName+":"+name)
	}
	return out
}
