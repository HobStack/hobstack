package opencode

import (
	"encoding/json"
	"strings"

	"hobstack/internal/runner"
)

// tracker reads OpenCode `--format json` lines (type, sessionID, part).
type tracker struct {
	sessionID string
	result    string
	cost      float64
	tokens    int64
	ctxTokens int64
	hasText   bool
	errText   string
	changes   []runner.FileChange
	commands  []runner.Command
	toolUses  []string
	changed   []string
}

func (t *tracker) Observe(line []byte) { t.observe(line) }

func (t *tracker) observe(line []byte) {
	var ev struct {
		Type      string          `json:"type"`
		SessionID string          `json:"sessionID"`
		Part      json.RawMessage `json:"part"`
		Error     json.RawMessage `json:"error"`
	}
	if json.Unmarshal(line, &ev) != nil {
		return
	}
	if ev.SessionID != "" {
		t.sessionID = ev.SessionID
	}
	switch ev.Type {
	case "text":
		var part struct {
			Text string `json:"text"`
		}
		if json.Unmarshal(ev.Part, &part) == nil && strings.TrimSpace(part.Text) != "" {
			t.result = part.Text
			t.hasText = true
		}
	case "tool_use":
		t.observeTool(ev.Part)
	case "step_finish":
		t.observeStep(ev.Part)
	case "error":
		t.errText = errorText(ev.Error)
	}
}

func (t *tracker) observeTool(raw json.RawMessage) {
	var part struct {
		ID    string `json:"id"`
		Tool  string `json:"tool"`
		State struct {
			Status string         `json:"status"`
			Input  map[string]any `json:"input"`
			Output string         `json:"output"`
			Error  string         `json:"error"`
		} `json:"state"`
	}
	if json.Unmarshal(raw, &part) != nil || part.Tool == "" {
		return
	}
	t.toolUses = append(t.toolUses, part.Tool)
	ok := part.State.Status != "error"
	switch part.Tool {
	case "bash", "shell":
		cmd, _ := part.State.Input["command"].(string)
		if cmd != "" {
			t.commands = append(t.commands, runner.Command{Text: cmd, OK: ok})
		}
	case "edit", "write", "patch":
		if !ok {
			return
		}
		path, _ := part.State.Input["filePath"].(string)
		if path == "" {
			path, _ = part.State.Input["path"].(string)
		}
		if path == "" {
			return
		}
		kind := "edit"
		if part.Tool == "write" {
			kind = "create"
		}
		t.changes = append(t.changes, runner.FileChange{Tool: part.Tool, Path: path, Kind: kind})
		t.changed = append(t.changed, path)
	}
}

func (t *tracker) observeStep(raw json.RawMessage) {
	var part struct {
		Cost   float64 `json:"cost"`
		Tokens struct {
			Input     int64 `json:"input"`
			Output    int64 `json:"output"`
			Reasoning int64 `json:"reasoning"`
			Cache     struct {
				Read  int64 `json:"read"`
				Write int64 `json:"write"`
			} `json:"cache"`
		} `json:"tokens"`
	}
	if json.Unmarshal(raw, &part) != nil {
		return
	}
	t.cost += part.Cost
	n := part.Tokens.Input + part.Tokens.Output + part.Tokens.Reasoning + part.Tokens.Cache.Read + part.Tokens.Cache.Write
	t.tokens += n
	if c := part.Tokens.Input + part.Tokens.Cache.Read + part.Tokens.Cache.Write; c > 0 {
		t.ctxTokens = c
	}
}

func errorText(raw json.RawMessage) string {
	if len(raw) == 0 {
		return "opencode error"
	}
	var s string
	if json.Unmarshal(raw, &s) == nil && s != "" {
		return s
	}
	var obj struct {
		Name string `json:"name"`
		Data struct {
			Message string `json:"message"`
		} `json:"data"`
		Message string `json:"message"`
	}
	if json.Unmarshal(raw, &obj) == nil {
		if obj.Data.Message != "" {
			return obj.Data.Message
		}
		if obj.Message != "" {
			return obj.Message
		}
		if obj.Name != "" {
			return obj.Name
		}
	}
	return strings.TrimSpace(string(raw))
}

func (t *tracker) EventKind(line []byte) string {
	var ev struct {
		Type string `json:"type"`
	}
	if json.Unmarshal(line, &ev) != nil {
		return ""
	}
	switch ev.Type {
	case "text", "error":
		return "result"
	case "step_start", "tool_use", "reasoning":
		return "turn"
	}
	return ""
}

func (t *tracker) Activity() (int, int) { return len(t.changes), len(t.commands) }

func (t *tracker) ChangedPaths() []string { return append([]string{}, t.changed...) }

func (t *tracker) Outcome(runID string, waitErr error, stopped bool) runner.Outcome {
	o := runner.Outcome{
		RunID: runID, Status: "done", SessionID: t.sessionID, Result: t.result,
		CostUSD: t.cost, Tokens: t.tokens, ContextTokens: t.ctxTokens,
		Changes: t.changes, Commands: t.commands, ToolUses: t.toolUses,
	}
	switch {
	case stopped:
		o.Status, o.Error = "stopped", "stopped"
	case t.errText != "":
		o.Status, o.Error = "failed", t.errText
	case waitErr != nil:
		o.Status, o.Error = "failed", waitErr.Error()
	case !t.hasText && t.result == "":
		o.Status, o.Error = "failed", "opencode exited without a result"
	}
	return o
}
