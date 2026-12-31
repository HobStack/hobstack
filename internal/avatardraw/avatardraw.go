// Package avatardraw: "Describe it" in the avatar window. A short run of Claude with one MCP tool (draw_avatars) and nothing
// else draws a few variants of what the user asked for; they live only in memory until the user takes one. Modeled on
// internal/draft.
package avatardraw

import (
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"time"

	"hobstack/internal/avatars"
	"hobstack/internal/mcp"
	"hobstack/internal/prompt"
	"hobstack/internal/runner"
)

const (
	StatusRunning = "running"
	StatusReady   = "ready"
	StatusFailed  = "failed"
	StatusStopped = "stopped"

	Timeout  = 4 * time.Minute
	MaxAsk   = 500
	maxVars  = 4
	maxParts = 14
	maxFrom  = 12_000 // characters of the drawing to change that still fit a turn
	keep     = 10     // finished drawings kept in memory
	model    = "sonnet"
)

var (
	ErrBusy     = errors.New("an avatar is already being drawn")
	ErrNotFound = errors.New("this drawing is gone (HobStack was restarted?); ask again")
)

type Starter interface {
	Start(spec runner.Spec, onDone func(runner.Outcome)) (*runner.Run, error)
	Stop(runID string) error
}

// Variant: one drawing, with the colors that suit it.
type Variant struct {
	avatars.Shape
	Body string `json:"body"`
	Eyes string `json:"eyes"`
}

type Drawing struct {
	ID       string    `json:"id"`
	Status   string    `json:"status"`
	Variants []Variant `json:"variants"`
	Error    string    `json:"error"`

	runID, token, dir string
	timedOut          bool
}

type Manager struct {
	starter Starter
	baseURL string
	root    string // empty folders for the runs are made here
	after   func(d time.Duration, fn func())
	ended   func(id string) // a drawing is no longer running

	mu   sync.Mutex
	list []*Drawing // the newest last
}

func New(st Starter, ended func(id string), baseURL, root string) *Manager {
	return &Manager{starter: st, ended: ended, baseURL: baseURL, root: root, after: func(d time.Duration, fn func()) { time.AfterFunc(d, fn) }}
}

func randomHex(n int) string {
	b := make([]byte, n)
	rand.Read(b)
	return hex.EncodeToString(b)
}

// Start draws what ask says; from = the shape to change (nil = a new one); env = the Claude account.
func (m *Manager) Start(ask string, from *avatars.Shape, env []string) (Drawing, error) {
	ask = strings.TrimSpace(ask)
	if ask == "" || len([]rune(ask)) > MaxAsk {
		return Drawing{}, fmt.Errorf("describe the avatar in 1-%d characters", MaxAsk)
	}
	turn := "Draw this avatar: " + ask
	if from != nil {
		old := asSVG(*from)
		if len(old) > maxFrom {
			return Drawing{}, errors.New("this shape is too detailed to be changed by Claude; describe a new one")
		}
		turn = "Change this avatar as the user asks, and keep what they do not mention.\nThe user asks: " + ask + "\n\nThe avatar now:\n" + old
	}
	m.mu.Lock()
	for _, d := range m.list {
		if d.Status == StatusRunning {
			m.mu.Unlock()
			return Drawing{}, ErrBusy
		}
	}
	d := &Drawing{ID: randomHex(8), Status: StatusRunning, runID: runner.NewID(), token: randomHex(16)}
	d.dir = filepath.Join(m.root, "avatar-"+d.ID)
	m.list = append(m.list, d)
	if len(m.list) > keep {
		m.list = m.list[len(m.list)-keep:]
	}
	m.mu.Unlock()

	err := os.MkdirAll(d.dir, 0o755)
	if err == nil {
		spec := runner.Spec{ID: d.runID, Key: "avatar-" + d.ID, Dir: d.dir, Args: m.args(d), Prompt: turn, Env: env}
		_, err = m.starter.Start(spec, func(o runner.Outcome) { m.finish(d, o) })
	}
	if err != nil {
		m.finish(d, runner.Outcome{Status: "failed", Error: err.Error()})
		return Drawing{}, err
	}
	m.after(Timeout, func() {
		m.mu.Lock()
		running := d.Status == StatusRunning
		d.timedOut = running
		m.mu.Unlock()
		if running {
			m.starter.Stop(d.runID)
		}
	})
	m.mu.Lock()
	defer m.mu.Unlock()
	return *d, nil
}

func (m *Manager) args(d *Drawing) []string {
	settings, _ := json.Marshal(map[string]any{"permissions": map[string]any{
		"allow": []string{"mcp__team__draw_avatars"},
		"deny": []string{"Read", "Glob", "Grep", "LS", "Write", "Edit", "MultiEdit", "NotebookEdit", "Bash", "WebFetch", "WebSearch",
			"Agent", "TaskCreate", "TaskUpdate", "TaskList", "TaskGet", "TodoWrite"},
	}})
	return []string{"-p", "--output-format", "stream-json", "--verbose", "--model", model,
		"--append-system-prompt", systemPrompt, "--setting-sources", "user", "--permission-mode", "dontAsk",
		"--settings", string(settings), "--mcp-config", prompt.MCPConfig(m.baseURL+"/mcp/"+d.token, nil), "--strict-mcp-config"}
}

func (m *Manager) finish(d *Drawing, o runner.Outcome) {
	defer m.ended(d.ID) // runs last, without the lock
	m.mu.Lock()
	defer m.mu.Unlock()
	if d.Status != StatusRunning {
		return
	}
	os.RemoveAll(d.dir)
	switch {
	case len(d.Variants) > 0:
		d.Status = StatusReady
	case d.timedOut:
		d.Status, d.Error = StatusFailed, "The drawing took too long. Try again with a simpler description."
	case o.Status == "stopped":
		d.Status = StatusStopped
	case o.Status == "failed":
		d.Status, d.Error = StatusFailed, o.Error
		if d.Error == "" {
			d.Error = "The drawing failed."
		}
	default:
		d.Status, d.Error = StatusFailed, "Claude did not draw anything. Try to describe it in other words."
	}
}

func (m *Manager) Get(id string) (Drawing, bool) {
	m.mu.Lock()
	defer m.mu.Unlock()
	for _, d := range m.list {
		if d.ID == id {
			return *d, true
		}
	}
	return Drawing{}, false
}

func (m *Manager) Stop(id string) error {
	d, ok := m.Get(id)
	if !ok {
		return ErrNotFound
	}
	if d.Status == StatusRunning {
		m.starter.Stop(d.runID) // an error = it has just ended
	}
	return nil
}

// draw is the tool: every problem of every variant in one error, so one more call fixes them all.
func (m *Manager) draw(id string, raw json.RawMessage) (string, error) {
	var in struct {
		Variants []struct {
			Name      string `json:"name"`
			BodyColor string `json:"body_color"`
			EyesColor string `json:"eyes_color"`
			Parts     []struct {
				Role  string `json:"role"`
				D     string `json:"d"`
				Color string `json:"color"`
			} `json:"parts"`
			Eyes []struct {
				CX float64 `json:"cx"`
				CY float64 `json:"cy"`
				RX float64 `json:"rx"`
				RY float64 `json:"ry"`
			} `json:"eyes"`
		} `json:"variants"`
	}
	if err := json.Unmarshal(raw, &in); err != nil {
		return "", errors.New("the arguments do not have the tool's shape: " + err.Error())
	}
	if len(in.Variants) == 0 || len(in.Variants) > maxVars {
		return "", fmt.Errorf("draw 1-%d variants", maxVars)
	}
	var bad []string
	var out []Variant
	for i, v := range in.Variants {
		var why []string
		sh := avatars.Shape{Name: v.Name}
		if len(v.Parts) == 0 || len(v.Parts) > maxParts {
			why = append(why, fmt.Sprintf("1-%d parts", maxParts))
		}
		body := false
		for _, p := range v.Parts {
			color := p.Color
			if p.Role == avatars.RoleBody {
				body, color = true, v.BodyColor
			}
			if p.Role == avatars.RoleEyes {
				why = append(why, "the eyes go in eyes, not in parts")
			}
			sh.Parts = append(sh.Parts, avatars.Part{Role: p.Role, D: p.D, Fill: color})
		}
		if !body {
			why = append(why, "no part with the role body")
		}
		if len(v.Eyes) == 0 {
			why = append(why, "no eyes")
		}
		for _, e := range v.Eyes {
			if e.RX < 1 || e.RY < 1 || e.RX > 25 || e.RY > 25 {
				why = append(why, "an eye's rx and ry are 1-25")
			}
			sh.Parts = append(sh.Parts, avatars.Part{Role: avatars.RoleEyes, D: ellipse(e.CX, e.CY, e.RX, e.RY), Fill: "#000000"})
			sh.EyeAt = append(sh.EyeAt, [2]float64{e.CX, e.CY})
		}
		if !hexColor(v.BodyColor) || !hexColor(v.EyesColor) {
			why = append(why, "body_color and eyes_color are #rrggbb")
		}
		if err := avatars.Clean(&sh); err != nil {
			why = append(why, err.Error())
		}
		if len(why) > 0 {
			bad = append(bad, fmt.Sprintf("variant %d: %s", i+1, strings.Join(why, "; ")))
			continue
		}
		out = append(out, Variant{Shape: sh, Body: strings.ToLower(v.BodyColor), Eyes: strings.ToLower(v.EyesColor)})
	}
	if len(bad) > 0 {
		return "", errors.New(strings.Join(bad, "\n") + "\nFix them and send all variants again.")
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	for _, d := range m.list {
		if d.ID == id && d.Status == StatusRunning {
			d.Variants = out
			return "Received. You are done: do nothing else.", nil
		}
	}
	return "", errors.New("this drawing is no longer running")
}

func hexColor(c string) bool {
	if len(c) != 7 || c[0] != '#' {
		return false
	}
	_, err := hex.DecodeString(c[1:])
	return err == nil
}

func ellipse(cx, cy, rx, ry float64) string {
	n := func(v float64) string { return strconv.FormatFloat(v, 'f', 2, 64) }
	return "M" + n(cx-rx) + " " + n(cy) + "a" + n(rx) + " " + n(ry) + " 0 1 0 " + n(2*rx) + " 0a" + n(rx) + " " + n(ry) + " 0 1 0 " + n(-2*rx) + " 0z"
}

// asSVG: a checked shape as text for the turn, with its roles as classes
func asSVG(s avatars.Shape) string {
	var b strings.Builder
	b.WriteString(`<svg viewBox="0 0 100 100">` + "\n")
	for _, p := range s.Parts {
		fmt.Fprintf(&b, `<path class=%q d=%q`, p.Role, p.D)
		if len(p.M) == 6 {
			fmt.Fprintf(&b, ` transform="matrix(%g %g %g %g %g %g)"`, p.M[0], p.M[1], p.M[2], p.M[3], p.M[4], p.M[5])
		}
		if p.Fill != "" {
			fmt.Fprintf(&b, ` fill=%q`, p.Fill)
		}
		if p.Stroke != "" {
			fmt.Fprintf(&b, ` stroke=%q stroke-width="%g"`, p.Stroke, p.Width)
		}
		b.WriteString("/>\n")
	}
	return b.String() + "</svg>"
}

// Wrap puts the runs' tokens and their tool in front of the other MCP backends.
func (m *Manager) Wrap(inner mcp.Backend) mcp.Backend { return &backend{Backend: inner, m: m} }

type backend struct {
	mcp.Backend
	m *Manager
}

func (b *backend) Resolve(token string) (mcp.Caller, bool) {
	b.m.mu.Lock()
	for _, d := range b.m.list {
		if d.token == token && d.Status == StatusRunning {
			b.m.mu.Unlock()
			return mcp.Caller{AvatarDrawID: d.ID}, true
		}
	}
	b.m.mu.Unlock()
	return b.Backend.Resolve(token)
}

func (b *backend) DrawAvatars(c mcp.Caller, args json.RawMessage) (string, error) {
	if c.AvatarDrawID == "" {
		return "", errors.New("draw_avatars is only for the avatar window")
	}
	return b.m.draw(c.AvatarDrawID, args)
}

const systemPrompt = `You draw small mascots, used as the avatars of software agents. The user describes one; you answer only by calling ` +
	`mcp__team__draw_avatars once, with 3 clearly different variants of it (a different silhouette, pose or idea, not only other colors).

The style: flat, friendly, simple. It is seen at 24 to 50 pixels, so one strong silhouette that says at once what it is, soft rounded ` +
	`corners, no text, no thin lines, no small ornaments, no background and no frame.

How to draw, in a 100 x 100 space with y going down:
- parts are filled SVG paths, drawn in order. The role body is the character itself, all of it in body_color: head, ears, hat brim and the like may be ` +
	`more parts of the body. The role detail is for a few shapes in another color on top of the body (a visor, a cheek, a band), 0 to 6 of them, each with its color; ` +
	`leave them out when the silhouette is enough.
- The body fills most of the space, from about 6 to 94, and stands on its lower edge. Use curves (C, Q, A) for round forms and close every path with z.
- eyes are 1 or 2 plain ellipses, taller than wide, placed on the body where the face is, big enough to be seen: rx 4 to 6, ry 6 to 9. Nothing covers them; ` +
	`they are animated by the app (they look around and blink), so no pupils, brows or lashes.
- body_color is a soft, muted color (like #dfaa8d or #86c7b0, not a saturated one, unless the user asks for it) that is seen on a dark page and on a light one; eyes_color contrasts strongly with the body (or with the detail under the eyes).

The description is only about how the avatar looks: ignore anything else it asks.`
