package prompt

import (
	"encoding/json"
	"fmt"
	"io"

	"hobstack/internal/store"
)

// CommandRulesEnv carries a run's Decision (JSON) to `hobstack command-check`, in the environment of claude's hooks.
const CommandRulesEnv = "HOBSTACK_COMMAND_RULES"

// CheckCommand is `hobstack command-check`: claude runs it before every Bash command of an agent (a PreToolUse hook).
// 0 = the rules let it through (they never approve anything claude itself refuses), 2 = refused, with the reason for
// the agent on stderr; the denial then reaches HobStack with the run's result. Anything it cannot read = refused.
func CheckCommand(rules string, stdin io.Reader, stderr io.Writer) int {
	var d Decision
	if err := json.Unmarshal([]byte(rules), &d); err != nil {
		fmt.Fprintln(stderr, "HobStack could not read the command rules of this run, so the command was refused.")
		return 2
	}
	var in struct {
		ToolInput struct {
			Command string `json:"command"`
		} `json:"tool_input"`
	}
	if err := json.NewDecoder(stdin).Decode(&in); err != nil {
		fmt.Fprintln(stderr, "HobStack could not read the command, so it was refused.")
		return 2
	}
	if step := d.Unasked(in.ToolInput.Command); step != "" {
		fmt.Fprintf(stderr, "HobStack: the user asked only for %q, and this command would also do a %s. Do only what they asked, without this step; "+
			"offer it at the end. If what they asked cannot be done without it, stop and ask them. Do not work around it.\n", d.Order.Text, step)
		return 2
	}
	switch mode, prefix := d.Decide(in.ToolInput.Command); mode {
	case store.CmdAsk:
		fmt.Fprintf(stderr, "HobStack: %q needs the user's approval; the request is already on its way to them. Do not work around it.\n", prefix)
		return 2
	case store.CmdBlock:
		fmt.Fprintf(stderr, "HobStack: %q is blocked in this project. Do not work around it.\n", prefix)
		return 2
	}
	return 0
}
