package library

import (
	"os"
	"path/filepath"
	"strings"
)

// Some skills say "disable-model-invocation: true": only a person starts them, with /name. Claude then refuses the Skill
// tool for them, but in HobStack that tool is the only way in: "/name" in a chat and Always load are requests in the turn
// (RequestedLine, AlwaysLoadLine). So the plugin's copy goes without that line, and the turn keeps the author's wish for
// the ones not always loaded (OnlyAskedLine). The Library's own files stay as they are.
const userOnlyKey = "disable-model-invocation"

// userOnly: SKILL.md without the key in its front matter; ok = the key was there and on.
func userOnly(text string) (out string, ok bool) {
	lines := strings.SplitAfter(text, "\n")
	if strings.TrimSpace(strings.TrimPrefix(lines[0], "\ufeff")) != "---" {
		return text, false
	}
	for i, l := range lines[1:] {
		if strings.TrimSpace(l) == "---" {
			break
		}
		value, found := strings.CutPrefix(l, userOnlyKey+":")
		if !found {
			continue
		}
		value, _, _ = strings.Cut(value, "#")
		if strings.ToLower(strings.Trim(strings.TrimSpace(value), `"'`)) != "true" {
			return text, false
		}
		return strings.Join(lines[:i+1], "") + strings.Join(lines[i+2:], ""), true
	}
	return text, false
}

// isUserOnly: whether the skill in dir asks to be started only by a person.
func isUserOnly(dir string) bool {
	text, err := os.ReadFile(filepath.Join(dir, "SKILL.md"))
	if err != nil {
		return false
	}
	_, ok := userOnly(string(text))
	return ok
}

// openToModel takes the key out of the plugin's copy of a skill.
func openToModel(dir string) error {
	path := filepath.Join(dir, "SKILL.md")
	text, err := os.ReadFile(path)
	if err != nil {
		return err
	}
	out, ok := userOnly(string(text))
	if !ok {
		return nil
	}
	return os.WriteFile(path, []byte(out), 0o644)
}

// OnlyAskedLine: the skills whose author wants them started only by the user.
func OnlyAskedLine(skills []string) string {
	return "Load these skills only when the user asks for them by name: " + strings.Join(skills, ", ") + "."
}
