package prompt

import (
	"encoding/json"
	"fmt"
	"io"
	"strings"
)

// SkillPrefix: how claude names the skills of the plugin HobStack builds (library.Build)
const SkillPrefix = "hobstack-library:"

// CheckSkill is `hobstack skill-check`: claude runs it before every skill of the assistant (a PreToolUse hook). Only the
// skills the user turned on for it load (they are in HobStack's plugin); the user's own from Claude Code do not. 0 = goes on, 2 = refused.
func CheckSkill(stdin io.Reader, stderr io.Writer) int {
	var in struct {
		ToolInput struct {
			Skill string `json:"skill"`
		} `json:"tool_input"`
	}
	if err := json.NewDecoder(stdin).Decode(&in); err != nil {
		fmt.Fprintln(stderr, "HobStack could not read the skill's name, so it was refused.")
		return 2
	}
	if !strings.HasPrefix(in.ToolInput.Skill, SkillPrefix) {
		fmt.Fprintf(stderr, "HobStack: only the skills named %s... are yours; the user turns others on in #/kai/settings/tools.\n", SkillPrefix)
		return 2
	}
	return 0
}

// HooksJSON: the "hooks" key of claude's settings
func HooksJSON(hooks ...HookCmd) any { return hooksJSON(hooks) }
