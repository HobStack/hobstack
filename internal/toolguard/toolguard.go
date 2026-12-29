// Package toolguard is the hook that Grok and Codex ask before every tool call of an agent: `hobstack grok-guard <rules
// file>` and `hobstack codex-guard <rules file>`. It applies the run's own rules (what prompt.Rules gives Claude Code) and
// refuses anything they do not name.
//
// Grok also gets the rules as --allow / --deny; the guard is there because Grok ends the whole turn when a call would need
// an approval, while a call the hook refuses only comes back to the agent as an error, and because Grok also reads rules
// from other places. The hook is registered with failClosed: when the guard cannot answer, the call does not run.
//
// Codex has no such rules, so there the guard is the only check. Its hooks fail open, except for exit code 2: see
// runner.codexHooks.
package toolguard

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"runtime"
	"slices"
	"strings"

	"hobstack/internal/prompt"
	"hobstack/internal/runner"
)

// event: what Grok sends on stdin (PreToolUse).
type event struct {
	Cwd      string         `json:"cwd"`
	Tool     string         `json:"toolName"`
	Input    map[string]any `json:"toolInput"`
	Resolved string         `json:"resolvedPath"` // the absolute path a file tool opens
}

// Run answers one call. The exit code is 2 (refused) for anything it cannot read, never a silent pass.
func Run(rulesFile string, stdin io.Reader, stdout, stderr io.Writer) int {
	var rules runner.ToolRules
	data, err := os.ReadFile(rulesFile)
	if err == nil {
		err = json.Unmarshal(data, &rules)
	}
	var ev event
	if err == nil {
		err = json.NewDecoder(stdin).Decode(&ev)
	}
	if err != nil {
		fmt.Fprintf(stderr, "%sthe permission rules could not be read: %v\n", runner.GuardPrefix, err)
		return 2
	}
	if ok, why := decide(rules, ev); !ok {
		b, _ := json.Marshal(map[string]string{"decision": "deny", "reason": runner.GuardPrefix + why})
		stdout.Write(b)
	}
	return 0
}

func decide(rules runner.ToolRules, ev event) (ok bool, why string) {
	str := func(k string) string { s, _ := ev.Input[k].(string); return s }
	tool := runner.GrokToolName(ev.Tool)
	if tool == "ToolSearch" { // only lists the MCP tools
		return true, ""
	}
	if slices.Contains(rules.Deny, tool) {
		return false, "the tool " + tool + " is not available here"
	}
	switch tool {
	case "Bash":
		return prompt.CheckBash(str("command"), rules.Allow, rules.Deny)
	case "Edit", "Write", "Delete":
		path := ev.Resolved
		for _, k := range []string{"file_path", "path", "target_file"} {
			if path == "" {
				path = str(k)
			}
		}
		return writesAllowed([]string{path}, ev.Cwd, rules.Allow)
	}
	return toolAllowed(tool, rules.Allow)
}

// codexEvent: what Codex sends on stdin (PreToolUse).
type codexEvent struct {
	Cwd   string         `json:"cwd"`
	Tool  string         `json:"tool_name"`
	Input map[string]any `json:"tool_input"`
}

// RunCodex answers one call of Codex. Anything it cannot read or do is refused, with exit code 2.
func RunCodex(rulesFile string, stdin io.Reader, stdout, stderr io.Writer) int {
	var rules runner.ToolRules
	data, err := os.ReadFile(rulesFile)
	if err == nil {
		err = json.Unmarshal(data, &rules)
	}
	var ev codexEvent
	if err == nil {
		err = json.NewDecoder(stdin).Decode(&ev)
	}
	if err != nil {
		fmt.Fprintf(stderr, "%sthe permission rules could not be read: %v\n", runner.GuardPrefix, err)
		return 2
	}
	ok, why := decideCodex(rules, ev)
	if !ok {
		why = runner.GuardPrefix + why
	}
	if !ok || ev.Tool == "apply_patch" { // what Codex's output does not show
		if ev.Input == nil {
			ev.Input = map[string]any{}
		}
		ev.Input["cwd"] = ev.Cwd
		call := runner.CodexCall{Tool: ev.Tool, Input: ev.Input}
		if !ok {
			call.Denied = why
		}
		if err := appendLine(rules.Calls, call); err != nil && ok {
			ok, why = false, runner.GuardPrefix+"the change could not be recorded: "+err.Error()
		}
	}
	if !ok {
		fmt.Fprintln(stderr, why)
		return 2
	}
	return 0
}

// appendLine: one write, so the lines of calls made at the same time do not mix.
func appendLine(path string, v any) error {
	b, err := json.Marshal(v)
	if err != nil {
		return err
	}
	f, err := os.OpenFile(path, os.O_APPEND|os.O_WRONLY, 0o600)
	if err != nil {
		return err
	}
	_, err = f.Write(append(b, '\n'))
	return errors.Join(err, f.Close())
}

// shellPatch: codex runs `apply_patch <<EOF` typed in the shell (also after `cd x &&`) as a patch, whose files nothing checked.
var shellPatch = regexp.MustCompile(`(?:^|[;&|(\n])\s*apply_?patch\b`)

func decideCodex(rules runner.ToolRules, ev codexEvent) (ok bool, why string) {
	command, _ := ev.Input["command"].(string)
	switch ev.Tool {
	case "Bash":
		if shellPatch.MatchString(command) {
			return false, "use the apply_patch tool, not the shell"
		}
		return prompt.CheckBash(command, rules.Allow, rules.Deny)
	case "apply_patch":
		return writesAllowed(runner.PatchPaths(command), ev.Cwd, rules.Allow)
	case "list_mcp_resources", "list_mcp_resource_templates", "read_mcp_resource": // of the run's own servers
		return true, ""
	}
	return toolAllowed(runner.CodexToolName(ev.Tool), rules.Allow)
}

// toolAllowed: the tools that a rule allows by name.
func toolAllowed(tool string, allow []string) (bool, string) {
	if strings.HasPrefix(tool, "mcp__") && mcpAllowed(tool, allow) || !strings.HasPrefix(tool, "mcp__") && slices.Contains(allow, tool) {
		return true, ""
	}
	return false, "the tool " + tool + " is not allowed in this run"
}

// writesAllowed: every file must be covered; a call that names none is refused.
func writesAllowed(paths []string, cwd string, allow []string) (bool, string) {
	if len(paths) == 0 {
		return false, "the call names no file"
	}
	for _, path := range paths {
		if path == "" {
			return false, "the call names no file"
		}
		if !filepath.IsAbs(path) {
			path = filepath.Join(cwd, path)
		}
		if ok, why := writeAllowed(path, allow); !ok {
			return false, why
		}
	}
	return true, ""
}

// writeAllowed: whether an Edit rule covers the file: "Edit" alone covers everything, "Edit(//dir/**)" what is under dir.
func writeAllowed(path string, allow []string) (bool, string) {
	target, any := realPath(path), false
	for _, rule := range allow {
		if rule == "Edit" {
			return true, ""
		}
		pattern, ok := strings.CutPrefix(rule, "Edit(")
		if !ok {
			continue
		}
		any = true
		dir := realPath(runner.RuleDir(pattern))
		if rel, err := filepath.Rel(dir, target); err == nil && filepath.IsLocal(rel) {
			return true, ""
		}
	}
	if !any {
		return false, "this run may not change files"
	}
	return false, "files are written only in the agent's own folder"
}

// realPath follows the links of the part of the path that exists, so a link inside the folder does not lead out of it.
func realPath(path string) string {
	path = filepath.Clean(path)
	rest := ""
	for p := path; ; p = filepath.Dir(p) {
		if real, err := filepath.EvalSymlinks(p); err == nil {
			path = filepath.Join(real, rest)
			break
		}
		if p == filepath.Dir(p) {
			break
		}
		rest = filepath.Join(filepath.Base(p), rest)
	}
	if runtime.GOOS == "windows" {
		path = strings.ToLower(path)
	}
	return path
}

// mcpAllowed: "mcp__server" and "mcp__server__*" cover the whole server, "mcp__server__tool" one tool.
func mcpAllowed(tool string, allow []string) bool {
	for _, rule := range allow {
		if !strings.HasPrefix(rule, "mcp__") {
			continue
		}
		if tool == rule || strings.HasPrefix(tool, strings.TrimSuffix(rule, "__*")+"__") {
			return true
		}
	}
	return false
}
