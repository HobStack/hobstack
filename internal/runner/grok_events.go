package runner

import (
	"encoding/json"
	"strings"
)

// Grok's streaming-messages-json already has the shape of Claude Code's stream-json (system init, assistant, user,
// result). What differs, and is translated here: the names and inputs of the tools, the tool results (JSON objects of
// grok's own, as text) and the refused calls, which grok does not list in the result.

// grokTools: grok's tool -> ours. In hooks some names differ from the ones in the output; both are here.
var grokTools = map[string]string{
	"run_terminal_command": "Bash",
	"read_file":            "Read",
	"search_replace":       "Edit",
	"write":                "Write",
	"Delete":               "Delete",
	"grep":                 "Grep",
	"glob":                 "Glob",
	"list_dir":             "Glob",
	"web_search":           "WebSearch",
	"web_fetch":            "WebFetch",
	"todo_write":           "TodoWrite",
	"search_tool":          "ToolSearch",
	"GetDynamicTools":      "ToolSearch",
}

// GrokToolName: a tool of grok in our words; an MCP tool (server__tool) as mcp__server__tool, an unknown one as it is.
func GrokToolName(name string) string {
	if ours, ok := grokTools[name]; ok {
		return ours
	}
	if server, tool, ok := strings.Cut(name, "__"); ok && server != "" && tool != "" && server != "mcp" {
		return "mcp__" + name
	}
	return name
}

type grokCall struct {
	name  string
	input map[string]any
}

// grokTranslator follows one run: the calls waiting for a result and the refused ones.
type grokTranslator struct {
	calls   map[string]grokCall
	denials []map[string]any
	ended   bool // the last result was a refusal that ends grok's turn
}

// grokRefusals: how grok says that a call did not run because of the permissions. The first ends the turn.
var grokRefusals = []string{
	"No one can approve this action",
	"No user is available to approve this command",
	"Denied by permission policy",
	GuardPrefix,
}

// line translates one line of output. A line that is not what we expect passes unchanged.
func (t *grokTranslator) line(raw []byte) [][]byte {
	same := [][]byte{raw}
	var ev map[string]any
	if json.Unmarshal(raw, &ev) != nil {
		return same
	}
	switch ev["type"] {
	case "system":
		if tools, ok := ev["tools"].([]any); ok {
			for i, n := range tools {
				if s, ok := n.(string); ok {
					tools[i] = GrokToolName(s)
				}
			}
		}
	case "assistant":
		for _, b := range contentBlocks(ev) {
			if b["type"] == "tool_use" {
				t.call(b)
			}
		}
	case "user":
		return t.results(ev)
	case "result":
		t.result(ev)
	default:
		return same
	}
	return [][]byte{mustJSON(ev)}
}

func contentBlocks(ev map[string]any) []map[string]any {
	msg, _ := ev["message"].(map[string]any)
	list, _ := msg["content"].([]any)
	var out []map[string]any
	for _, b := range list {
		if m, ok := b.(map[string]any); ok {
			out = append(out, m)
		}
	}
	return out
}

// call renames a tool_use and remembers it until its result.
func (t *grokTranslator) call(b map[string]any) {
	name, _ := b["name"].(string)
	in, _ := b["input"].(map[string]any)
	if in == nil {
		in = map[string]any{}
	}
	if name == "use_tool" { // the wrapper of every MCP call
		name, _ = in["tool_name"].(string)
		in, _ = in["tool_input"].(map[string]any)
		if in == nil {
			in = map[string]any{}
		}
	}
	name = GrokToolName(name)
	if path, ok := in["target_file"]; ok && name == "Read" {
		in["file_path"] = path
		delete(in, "target_file")
	}
	b["name"], b["input"] = name, in
	b["id"] = grokID(b["id"])
	if id, _ := b["id"].(string); id != "" {
		t.calls[id] = grokCall{name: name, input: in}
	}
}

// grokID: grok's call ids hold a line break.
func grokID(v any) string {
	s, _ := v.(string)
	return strings.ReplaceAll(s, "\n", "_")
}

// results: an event for each tool result, because tool_use_result (the exact change of a file) is one per event.
func (t *grokTranslator) results(ev map[string]any) [][]byte {
	blocks := contentBlocks(ev)
	if len(blocks) == 0 {
		return [][]byte{mustJSON(ev)}
	}
	var out [][]byte
	for _, b := range blocks {
		one := map[string]any{}
		for k, v := range ev {
			one[k] = v
		}
		if b["type"] == "tool_result" {
			id := grokID(b["tool_use_id"])
			b["tool_use_id"] = id
			call := t.calls[id]
			delete(t.calls, id)
			if text, ok := b["content"].(string); ok {
				failed, _ := b["is_error"].(bool)
				res := readGrokResult(call, text)
				b["content"], b["is_error"] = res.text, failed || res.failed
				if res.change != nil {
					one["tool_use_result"] = res.change
				}
				t.ended = false
				if failed && refused(res.text) {
					t.denials = append(t.denials, map[string]any{"tool_name": call.name, "tool_input": call.input})
					t.ended = strings.HasPrefix(res.text, grokRefusals[0])
				}
			}
		}
		one["message"] = map[string]any{"role": "user", "content": []any{b}}
		out = append(out, mustJSON(one))
	}
	return out
}

func refused(text string) bool {
	for _, p := range grokRefusals {
		if strings.HasPrefix(text, p) {
			return true
		}
	}
	return false
}

// result adds the refused calls. A turn that grok ended only because a call needed an approval is not a failure of the
// run: it ends like a run of claude that stopped after a refusal, and the refused call says why.
func (t *grokTranslator) result(ev map[string]any) {
	if t.ended && ev["stop_reason"] == "cancelled" {
		ev["is_error"], ev["subtype"] = false, "success"
		delete(ev, "errors")
	}
	if len(t.denials) > 0 {
		ev["permission_denials"] = t.denials
	}
	if errs, ok := ev["errors"].([]any); ok {
		for i, e := range errs {
			// "Cannot use this model" lists every model of the account
			if s, ok := e.(string); ok {
				if r := []rune(s); len(r) > 400 {
					errs[i] = string(r[:400]) + "..."
				}
			}
		}
	}
	t.calls, t.denials, t.ended = map[string]grokCall{}, nil, false
}

// grokResult: a tool result in our words.
type grokResult struct {
	text   string
	failed bool
	change map[string]any // as Claude Code's tool_use_result for Edit / Write; nil = none
}

func readGrokResult(call grokCall, content string) grokResult {
	// a refusal or a failure: [{"type":"content","content":{"type":"text","text":"..."}}]
	var parts []struct {
		Content struct {
			Text string `json:"text"`
		} `json:"content"`
	}
	if json.Unmarshal([]byte(content), &parts) == nil && len(parts) > 0 && parts[0].Content.Text != "" {
		var texts []string
		for _, p := range parts {
			texts = append(texts, p.Content.Text)
		}
		return grokResult{text: strings.Join(texts, "\n")}
	}
	var fields map[string]json.RawMessage
	if json.Unmarshal([]byte(content), &fields) != nil {
		return grokResult{text: content}
	}
	switch rawText(fields["type"]) {
	case "Bash":
		var exit int
		var timedOut bool
		json.Unmarshal(fields["exit_code"], &exit)
		json.Unmarshal(fields["timed_out"], &timedOut)
		return grokResult{text: rawText(fields["output_for_prompt"]), failed: exit != 0 || timedOut}
	case "ReadFile":
		var f struct{ Content string }
		if json.Unmarshal(fields["FileContent"], &f) == nil {
			return grokResult{text: f.Content}
		}
	case "ListDir":
		var l struct{ Content string }
		if json.Unmarshal(fields["Content"], &l) == nil {
			return grokResult{text: l.Content}
		}
	case "SearchTool":
		return grokResult{text: rawText(fields["content"])}
	case "SearchReplace":
		if fields["EditsApplied"] == nil {
			return grokResult{text: content, failed: true} // nothing was applied
		}
		return grokEdit(call, fields["EditsApplied"])
	case "MCP":
		var out map[string]json.RawMessage // {"OkayOutput": ...}
		json.Unmarshal(fields["output"], &out)
		for key, v := range out {
			return grokResult{text: rawText(v), failed: key != "OkayOutput"}
		}
	}
	return grokResult{text: content}
}

// rawText: a JSON string's text, or any other value as it is written.
func rawText(raw json.RawMessage) string {
	var s string
	if json.Unmarshal(raw, &s) != nil {
		return string(raw)
	}
	return s
}

// grokEdit reads the lines changed by search_replace and write.
func grokEdit(call grokCall, raw json.RawMessage) grokResult {
	var applied struct {
		Text  string `json:"tool_output_for_prompt"`
		Edits struct {
			Details []struct {
				Old     string `json:"old_string"`
				OldLine int    `json:"old_line"`
				New     string `json:"new_string"`
				NewLine int    `json:"new_line"`
			} `json:"details"`
		} `json:"edits"`
	}
	json.Unmarshal(raw, &applied)
	res := grokResult{text: applied.Text}
	if call.name == "Write" && strings.Contains(applied.Text, "has been created") {
		res.change = map[string]any{"type": "create", "content": call.input["content"]}
		return res
	}
	hunks := []Hunk{}
	for _, d := range applied.Edits.Details {
		old, nw := prefixed("-", d.Old), prefixed("+", d.New)
		hunks = append(hunks, Hunk{OldStart: d.OldLine, OldLines: len(old), NewStart: d.NewLine, NewLines: len(nw), Lines: append(old, nw...)})
	}
	res.change = map[string]any{"type": "update", "structuredPatch": hunks}
	return res
}
