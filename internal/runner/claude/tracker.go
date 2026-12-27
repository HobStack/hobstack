package claude

import (
	"encoding/json"
	"fmt"
	"strings"
	"time"

	"hobstack/internal/runner"
)

// tracker collects from stream-json what we need at the end of the run:
// the session (for --resume), the final text, the cost and any errors.
type tracker struct {
	rateLimit *runner.RateLimit // the last rate_limit_event
	sessionID string
	result    string
	cost      float64
	tokens    int64
	ctxTokens int64 // the context of the last assistant message (input + cache), without output
	ctxWindow int64 // the main model's window, from modelUsage
	hasResult bool
	isError   bool
	errText   string
	denials   []runner.Denial

	pending  map[string]pendingCall // tool_uses without a result yet, by id
	changes  []runner.FileChange
	commands []runner.Command
	toolUses []string // names of the tool_uses, in order (with repeats)

	needsAuth []string // MCP servers whose status in the init event is "needs-auth"
}

// usage: the tokens from the "result" event (cache read counts too, as in consumption)
type usage struct {
	Input         int64 `json:"input_tokens"`
	CacheCreation int64 `json:"cache_creation_input_tokens"`
	CacheRead     int64 `json:"cache_read_input_tokens"`
	Output        int64 `json:"output_tokens"`
}

func (u usage) total() int64 { return u.Input + u.CacheCreation + u.CacheRead + u.Output }

// maxDenialCommand limits the command kept whole for classification.
const maxDenialCommand = 4000

// denialDetail picks from tool_input the field that says what the agent wanted to do.
func denialDetail(tool string, in map[string]any) string {
	key := ""
	switch tool {
	case "Bash":
		key = "command"
	case "Edit", "Write", "MultiEdit", "Read", "NotebookEdit":
		key = "file_path"
	case "WebFetch":
		key = "url"
	case "WebSearch":
		key = "query"
	}
	d := ""
	if s, ok := in[key].(string); ok && key != "" {
		d = s
	} else if len(in) > 0 {
		b, _ := json.Marshal(in)
		d = string(b)
	}
	if r := []rune(d); len(r) > 120 {
		d = string(r[:120]) + "..."
	}
	return d
}

func (t *tracker) Observe(line []byte) { t.observe(line) }

func (t *tracker) observe(line []byte) {
	var ev struct {
		Type      string  `json:"type"`
		Subtype   string  `json:"subtype"`
		SessionID string  `json:"session_id"`
		Result    string  `json:"result"`
		IsError   bool    `json:"is_error"`
		Cost      float64 `json:"total_cost_usd"`
		Usage     usage   `json:"usage"`
		Message   struct {
			Usage *usage `json:"usage"`
		} `json:"message"` // only for assistant
		ModelUsage map[string]struct {
			Output        int64 `json:"outputTokens"`
			ContextWindow int64 `json:"contextWindow"`
		} `json:"modelUsage"`
		Errors            []any `json:"errors"`
		PermissionDenials []struct {
			ToolName  string         `json:"tool_name"`
			ToolInput map[string]any `json:"tool_input"`
		} `json:"permission_denials"`
	}
	if json.Unmarshal(line, &ev) != nil {
		return
	}
	switch ev.Type {
	case "assistant":
		t.observeAssistant(line)
		// last message = how much the context holds now; an empty usage (synthetic message) says nothing
		if u := ev.Message.Usage; u != nil {
			if n := u.Input + u.CacheCreation + u.CacheRead; n > 0 {
				t.ctxTokens = n
			}
		}
	case "user":
		t.observeUser(line)
	case "rate_limit_event":
		t.observeRateLimit(line)
	case "system":
		if ev.Subtype == "init" {
			t.observeInit(line)
		}
	}
	if ev.SessionID != "" {
		t.sessionID = ev.SessionID
	}
	if ev.Type != "result" {
		return
	}
	t.hasResult = true
	t.result = ev.Result
	t.cost = ev.Cost
	t.tokens = ev.Usage.total()
	// main model = the one with the most output tokens (sub-agents may use another model)
	var best int64 = -1
	for _, m := range ev.ModelUsage {
		if m.Output > best {
			best, t.ctxWindow = m.Output, m.ContextWindow
		}
	}
	t.isError = ev.IsError
	t.denials = nil
	for _, d := range ev.PermissionDenials {
		den := runner.Denial{Tool: d.ToolName, Detail: denialDetail(d.ToolName, d.ToolInput)}
		if cmd, ok := d.ToolInput["command"].(string); ok && d.ToolName == "Bash" {
			if r := []rune(cmd); len(r) > maxDenialCommand {
				cmd = string(r[:maxDenialCommand])
			}
			den.Command = cmd
		}
		t.denials = append(t.denials, den)
	}
	var errs []string
	for _, e := range ev.Errors {
		errs = append(errs, fmt.Sprint(e))
	}
	t.errText = strings.Join(errs, "; ")
	if t.errText == "" && ev.IsError {
		// e.g. "Not logged in": claude puts the text in result, and subtype stays "success"
		t.errText = strings.TrimSpace(ev.Result)
		if t.errText == "" {
			t.errText = ev.Subtype
		}
	}
}

// observeInit keeps the MCP servers that need the user to sign in (OAuth), from the init event.
func (t *tracker) observeInit(line []byte) {
	var ev struct {
		MCPServers []struct {
			Name   string `json:"name"`
			Status string `json:"status"`
		} `json:"mcp_servers"`
	}
	if json.Unmarshal(line, &ev) != nil {
		return
	}
	for _, s := range ev.MCPServers {
		if s.Status == "needs-auth" {
			t.needsAuth = append(t.needsAuth, s.Name)
		}
	}
}

// observeRateLimit keeps the account's limits (the 5-hour window and the weekly one) from rate_limit_event.
func (t *tracker) observeRateLimit(line []byte) {
	type window struct {
		Utilization float64 `json:"utilization"`
		ResetsAt    int64   `json:"resetsAt"`
	}
	var ev struct {
		Info struct {
			Status  string `json:"status"`
			Windows struct {
				FiveHour *window `json:"five_hour"`
				SevenDay *window `json:"seven_day"`
			} `json:"unifiedWindows"`
		} `json:"rate_limit_info"`
	}
	if json.Unmarshal(line, &ev) != nil || ev.Info.Status == "" {
		return
	}
	rl := &runner.RateLimit{Status: ev.Info.Status}
	if w := ev.Info.Windows.FiveHour; w != nil {
		rl.FiveHourUsed, rl.FiveHourResets = w.Utilization, unixTime(w.ResetsAt)
	}
	if w := ev.Info.Windows.SevenDay; w != nil {
		rl.SevenDayUsed, rl.SevenDayResets = w.Utilization, unixTime(w.ResetsAt)
	}
	t.rateLimit = rl
}

// unixTime: Unix seconds -> time.Time; 0 = unknown (zero time.Time)
func unixTime(sec int64) time.Time {
	if sec <= 0 {
		return time.Time{}
	}
	return time.Unix(sec, 0)
}

func (t *tracker) Outcome(runID string, waitErr error, stopped bool) runner.Outcome {
	return t.outcome(runID, waitErr, stopped)
}

// outcome decides the final state. Order matters: the manual stop wins,
// then the error reported by claude (e.g. budget exceeded), then the exit code.
func (t *tracker) outcome(runID string, waitErr error, stopped bool) runner.Outcome {
	o := runner.Outcome{RunID: runID, Status: "done", SessionID: t.sessionID, Result: t.result, CostUSD: t.cost, Tokens: t.tokens, ContextTokens: t.ctxTokens, ContextWindow: t.ctxWindow, Denials: t.denials, Changes: t.changes, Commands: t.commands, ToolUses: t.toolUses, RateLimit: t.rateLimit, NeedsAuth: t.needsAuth}
	switch {
	case stopped:
		o.Status, o.Error = "stopped", "stopped"
	case t.isError:
		o.Status, o.Error = "failed", t.errText
	case waitErr != nil:
		o.Status, o.Error = "failed", waitErr.Error()
	case !t.hasResult:
		o.Status, o.Error = "failed", "claude exited without a result"
	}
	return o
}

func (t *tracker) Activity() (int, int) {
	return len(t.changes), len(t.commands)
}

func (t *tracker) ChangedPaths() []string {
	out := make([]string, len(t.changes))
	for i, c := range t.changes {
		out[i] = c.Path
	}
	return out
}

// EventKind: "result" for a result event, "turn" for what only a turn in progress writes (system init, an assistant
// message), "" for the rest (hooks, notifications, rate limits...), which do not change the grace.
func (t *tracker) EventKind(line []byte) string {
	var ev struct {
		Type    string `json:"type"`
		Subtype string `json:"subtype"`
	}
	if json.Unmarshal(line, &ev) != nil {
		return ""
	}
	switch {
	case ev.Type == "result":
		return "result"
	case ev.Type == "assistant", ev.Type == "system" && ev.Subtype == "init":
		return "turn"
	}
	return ""
}
