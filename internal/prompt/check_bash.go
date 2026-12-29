package prompt

import (
	"regexp"
	"slices"
	"strings"
)

// fileRedirect: an output redirect that writes a file (not 2>&1, not to /dev/null).
var fileRedirect = regexp.MustCompile(`>{1,2}\|?\s*([^\s&>|;]+)`)

// fdCopy: 2>&1 and the like, whose & does not chain commands.
var fdCopy = regexp.MustCompile(`[0-9]*[<>]&[0-9-]+`)

// CheckBash decides a shell command by a run's rules (Rules), for the tools that do not know them the way Claude
// Code does: every piece of a chained command must be allowed and none refused. why says what stopped it, for the agent.
func CheckBash(command string, allow, deny []string) (ok bool, why string) {
	command = fdCopy.ReplaceAllString(command, " ")
	pieces := splitCommand(command)
	if len(pieces) == 0 {
		return false, "the command is empty"
	}
	if slices.Contains(deny, "Bash") {
		return false, "this run has no shell"
	}
	for _, piece := range pieces {
		if rule := matchingRule(piece, deny); rule != "" {
			return false, "commands starting with \"" + rule + "\" are not allowed"
		}
	}
	if slices.Contains(allow, "Bash") {
		return true, ""
	}
	for _, piece := range pieces {
		if matchingRule(piece, allow) != "" {
			continue
		}
		first, _, _ := strings.Cut(piece, " ")
		if !readOnlyCommands[first] {
			return false, "\"" + first + "\" is not among the commands this run may use"
		}
	}
	// without the whole shell, a command that only reads must not write through a redirect
	for _, m := range fileRedirect.FindAllStringSubmatch(command, -1) {
		if m[1] != "/dev/null" {
			return false, "this run may not write files with a redirect"
		}
	}
	return true, ""
}

// matchingRule returns the prefix of the first Bash(prefix:*) rule the piece matches ("" = none).
func matchingRule(piece string, rules []string) string {
	for _, rule := range rules {
		prefix, ok := strings.CutPrefix(rule, "Bash(")
		if !ok {
			continue
		}
		prefix = strings.TrimSuffix(prefix, ":*)")
		if piece == prefix || strings.HasPrefix(piece, prefix+" ") {
			return prefix
		}
	}
	return ""
}
