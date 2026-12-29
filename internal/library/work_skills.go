package library

import "strings"

// WorkSkillsBy is who made the skills that come with HobStack (library_items.made_by).
const WorkSkillsBy = "HobStack"

// WorkSkill is a skill that comes with HobStack, on in every project. Its description alone does not make agents load it
// (seen on real runs: skills with only a description were almost never called), so the turn says when to.
type WorkSkill struct{ Name, When string }

// WorkSkills, in the order the turn lists them. Their files are in internal/web/seed/skills.
var WorkSkills = []WorkSkill{
	{"planning", "before you split work into tasks, or when the user asks for a plan"},
	{"debugging", "a bug, a failing test or a failing build, before you change code"},
	{"test-first", "new or changed behavior in code that has tests"},
	{"verify", "before report_done, before a commit and before you accept someone's work"},
}

// workSkillsLine: the turn's line for the ones that are on; "" for none.
func workSkillsLine(on map[string]bool) string {
	var parts []string
	for _, s := range WorkSkills {
		if on[s.Name] {
			parts = append(parts, PluginName+":"+s.Name+" ("+s.When+")")
		}
	}
	if len(parts) == 0 {
		return ""
	}
	return "Working skills: when one fits what you are about to do, load it with the Skill tool first, unless it is already loaded in this conversation. " +
		"A small question or a one-line change needs none. " + strings.Join(parts, "; ") + "."
}
