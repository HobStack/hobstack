// Package appprefs holds the application's preferences that are not in the database: where HobStack opens
// (own window or browser) and the window's size / position / zoom. The file is <date>/app.json.
package appprefs

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"
	"unicode"
	"unicode/utf8"
)

const (
	OpenWindow  = "window"  // own window (default)
	OpenBrowser = "browser" // a tab in the default browser
)

// Frame: the window's position and size, in screen points (macOS: origin bottom-left).
type Frame struct {
	X float64 `json:"x"`
	Y float64 `json:"y"`
	W float64 `json:"w"`
	H float64 `json:"h"`
}

type Prefs struct {
	OpenIn string  `json:"openIn"`
	Frame  *Frame  `json:"window,omitempty"`
	Full   bool    `json:"fullScreen,omitempty"` // macOS: it was in full screen; Frame is then the one it comes back to
	Zoom   float64 `json:"zoom,omitempty"`       // 0 = 1.0
	// system notifications (Settings > App); nil = on
	NotifyDone  *bool `json:"notifyDone,omitempty"`
	NotifyNeeds *bool `json:"notifyNeeds,omitempty"`
	NotifyKai   *bool `json:"notifyKai,omitempty"` // the assistant reported by itself
	// the floating button on the desktop (Settings > App, macOS); nil = off
	Floating  *bool  `json:"floating,omitempty"`
	FloatPos  *Point `json:"floatPos,omitempty"`  // the button's origin, set by dragging it
	FloatChat *Size  `json:"floatChat,omitempty"` // its small window's size, set by dragging an edge

	// updates (Settings > Updates): install new versions by themselves when no agent works; nil = off
	AutoUpdate *bool `json:"autoUpdate,omitempty"`
	// SkipVersion: "Skip this version" (without "v"); neither the window nor the automatic update offers it
	SkipVersion string `json:"skipVersion,omitempty"`
	// AutoUpdated: the last automatic update, shown in Settings after the restart
	AutoUpdated *Updated `json:"autoUpdated,omitempty"`

	// the weekly feedback prompt: asked at all (nil = on) and when it shows next (nil = not set yet)
	FeedbackAsk  *bool      `json:"feedbackAsk,omitempty"`
	FeedbackNext *time.Time `json:"feedbackNext,omitempty"`

	// appearance (Settings > Appearance): the active theme's slug ("" = Default) and the user's overrides on top of it
	Theme      string      `json:"theme,omitempty"`
	Appearance *Appearance `json:"appearance,omitempty"`

	// WorkLayout: how the user works, chosen on the first start: WorkAssistant (tabs with the assistant and the projects' leads)
	// or WorkBoard; "" = not chosen yet, shown as the board
	WorkLayout string `json:"workLayout,omitempty"`

	// mods (Settings > Mods): the global "Load mods" switch; nil = on
	ModsOff *bool `json:"modsOff,omitempty"`

	// the assistant (Settings > Assistant); nil = nothing chosen yet
	Assistant *Assistant `json:"assistant,omitempty"`

	// other machines reached through an SSH tunnel (Settings > Machines; internal/remote)
	Machines []Machine `json:"machines,omitempty"`
}

// Machine: another computer whose HobStack is opened through `ssh -L`.
type Machine struct {
	ID         string `json:"id"`
	Name       string `json:"name"`
	Target     string `json:"target"`               // what goes to ssh: user@host or a Host alias from ~/.ssh/config
	RemotePort int    `json:"remotePort,omitempty"` // 0 = 7777
	LocalPort  int    `json:"localPort,omitempty"`  // chosen once, so the remote UI keeps its origin; 0 = not chosen yet
	Auto       *bool  `json:"auto,omitempty"`       // connect at startup; nil = on
	Paired     bool   `json:"paired,omitempty"`     // HobStack's own key is installed there, restricted to the tunnel
	PairedPort int    `json:"pairedPort,omitempty"` // the port that key may forward to (another port needs a new pairing)
}

// AutoOn: connect at startup (nil = on).
func (m Machine) AutoOn() bool { return m.Auto == nil || *m.Auto }

// How much the assistant does without asking.
const (
	AssistantAsk    = "ask"
	AssistantMixed  = "mixed"
	AssistantDirect = "direct"
)

// Assistant: the preferences of HobStack's assistant.
type Assistant struct {
	Mode      string `json:"mode,omitempty"`  // "" = not chosen yet (first-use card); else one of the three
	Model     string `json:"model,omitempty"` // "" = sonnet
	Effort    string `json:"effort,omitempty"`
	AccountID int64  `json:"accountId,omitempty"` // 0 = Default
	FollowOff bool   `json:"followOff,omitempty"` // true = it does not follow work (what it follows is kept, paused)
	IdeasOff  bool   `json:"ideasOff,omitempty"`  // true = it does not look for something to suggest, nor do the leads
	IdeasMax  int    `json:"ideasMax,omitempty"`  // suggestions a day; 0 = DefaultIdeas
	Hidden    bool   `json:"hidden,omitempty"`    // true = no floating button (Cmd+K still opens it)
	// past this many context tokens the next message starts a fresh Claude session; 0 = the default, -1 = never
	ContextLimit int64 `json:"contextLimit,omitempty"`
	// the persona: how the user shaped it. Text for the UI and the prompt only, it never changes what it may do
	Name    string `json:"name,omitempty"`    // "" = DefaultAssistantName
	Persona string `json:"persona,omitempty"` // personality and instructions, in the user's words
	Bubble  string `json:"bubble,omitempty"`  // the bubble beside its desktop icon: "" = ready-made phrases, "ai" = it writes them, "off"
	Avatar  string `json:"avatar,omitempty"`  // "" = the default (persona-logic.js), "image:<16 hex>.png" or "bot:<shape>:<body>:<eyes>" (web/api_assistant_avatar.go)
}

// Bubble: what the bubble beside the desktop icon says ("" = ready-made phrases).
const (
	BubbleAI  = "ai" // the assistant writes them with its answer
	BubbleOff = "off"
)

// DefaultAssistantName: its name until the user gives another.
const DefaultAssistantName = "Kai"

const (
	maxAssistantName    = 40   // characters
	maxAssistantPersona = 4000 // characters
)

// DisplayName: how the UI and the assistant itself say its name.
func (a Assistant) DisplayName() string {
	if a.Name == "" {
		return DefaultAssistantName
	}
	return a.Name
}

// DefaultAssistantContext: the context limit when Settings → Assistant has none.
const DefaultAssistantContext = 150_000

// DefaultIdeas: how many suggestions a day when Settings → Assistant has no number.
const DefaultIdeas = 5

func (a Assistant) IdeasADay() int {
	if a.IdeasMax == 0 {
		return DefaultIdeas
	}
	return a.IdeasMax
}

// ContextCap: the context limit in effect (0 = never start a fresh session by itself).
func (a Assistant) ContextCap() int64 {
	switch {
	case a.ContextLimit < 0:
		return 0
	case a.ContextLimit == 0:
		return DefaultAssistantContext
	}
	return a.ContextLimit
}

// Clean checks the mode and the context limit; the model is checked by the caller (models.Valid).
func (a *Assistant) Clean() error {
	switch a.Mode {
	case "", AssistantAsk, AssistantMixed, AssistantDirect:
	default:
		return errors.New("mode must be ask, mixed or direct")
	}
	switch a.Bubble {
	case "", BubbleAI, BubbleOff:
	default:
		return errors.New("bubble must be empty (ready-made phrases), ai or off")
	}
	if a.IdeasMax < 0 || a.IdeasMax > 20 {
		return errors.New("ideasMax must be 1 to 20 suggestions a day, or 0 (the default)")
	}
	if a.ContextLimit != 0 && a.ContextLimit != -1 && (a.ContextLimit < 10_000 || a.ContextLimit > 1_000_000) {
		return errors.New("contextLimit must be -1 (never), 0 (the default) or 10000 to 1000000 tokens")
	}
	a.Name = strings.Join(strings.Fields(a.Name), " ") // one line
	if a.Name == DefaultAssistantName {
		a.Name = ""
	}
	a.Persona = strings.TrimSpace(strings.ReplaceAll(a.Persona, "\r\n", "\n"))
	switch {
	case utf8.RuneCountInString(a.Name) > maxAssistantName:
		return errors.New("the name is too long (40 characters at most)")
	case strings.ContainsFunc(a.Name, unicode.IsControl), a.Name != "" && !strings.ContainsFunc(a.Name, unicode.IsGraphic):
		return errors.New("the name has characters that cannot be shown")
	case utf8.RuneCountInString(a.Persona) > maxAssistantPersona:
		return errors.New("the personality is too long (4000 characters at most)")
	case strings.ContainsRune(a.Persona, 0): // it travels as a program argument
		return errors.New("the personality has characters that cannot be used")
	}
	return nil
}

const (
	WorkAssistant = "assistant"
	WorkBoard     = "board"
)

// Appearance: the user's layout choices; an empty value = what the theme says.
type Appearance struct {
	Nav      string `json:"nav,omitempty"`
	Board    string `json:"board,omitempty"`
	Chat     string `json:"chat,omitempty"`
	Card     string `json:"card,omitempty"`
	Density  string `json:"density,omitempty"`
	Projects string `json:"projects,omitempty"`
	Brand    string `json:"brand,omitempty"`
	Menu     string `json:"menu,omitempty"`
}

// Empty: no override at all.
func (a Appearance) Empty() bool {
	return a.Nav == "" && a.Board == "" && a.Chat == "" && a.Card == "" && a.Density == "" && a.Projects == "" && a.Brand == "" && a.Menu == ""
}

// Updated: an automatic update from one version to another.
type Updated struct {
	From string    `json:"from"`
	To   string    `json:"to"`
	At   time.Time `json:"at"`
}

// AutoUpdateOn: new versions install by themselves; missing = off.
func (p Prefs) AutoUpdateOn() bool { return p.AutoUpdate != nil && *p.AutoUpdate }

// Point: a position in screen points (macOS: origin bottom-left).
type Point struct {
	X float64 `json:"x"`
	Y float64 `json:"y"`
}

// Size: a width and height in screen points.
type Size struct {
	W float64 `json:"w"`
	H float64 `json:"h"`
}

// FloatingOn: the floating button is shown; missing = off.
func (p Prefs) FloatingOn() bool { return p.Floating != nil && *p.Floating }

// Notify: "a project finished" and "something needs you"; missing = on.
func (p Prefs) Notify() (done, needs bool) {
	return p.NotifyDone == nil || *p.NotifyDone, p.NotifyNeeds == nil || *p.NotifyNeeds
}

// KaiReports: a notification when the assistant reports by itself; missing = on.
func (p Prefs) KaiReports() bool { return p.NotifyKai == nil || *p.NotifyKai }

var mu sync.Mutex // Update: read + write without two changes overwriting each other

func file(root string) string { return filepath.Join(root, "app.json") }

// Load does not fail: missing, corrupt file or with unknown values = the default values (window).
// A corrupt preference must not stop the startup.
func Load(root string) Prefs {
	var p Prefs
	if raw, err := os.ReadFile(file(root)); err == nil {
		if json.Unmarshal(raw, &p) != nil {
			p = Prefs{}
		}
	}
	if p.OpenIn != OpenBrowser {
		p.OpenIn = OpenWindow
	}
	return p
}

// Save writes atomically: temporary file in the same folder + rename.
func Save(root string, p Prefs) error {
	raw, err := json.MarshalIndent(p, "", "  ")
	if err != nil {
		return err
	}
	tmp, err := os.CreateTemp(root, "app.json.tmp-*")
	if err != nil {
		return err
	}
	if _, err := tmp.Write(raw); err != nil {
		tmp.Close()
		os.Remove(tmp.Name())
		return err
	}
	if err := tmp.Close(); err != nil {
		os.Remove(tmp.Name())
		return err
	}
	os.Chmod(tmp.Name(), 0o644)
	if err := os.Rename(tmp.Name(), file(root)); err != nil {
		os.Remove(tmp.Name())
		return err
	}
	return nil
}

// Update reads, changes through fn and saves, under a common lock.
func Update(root string, fn func(*Prefs)) error {
	mu.Lock()
	defer mu.Unlock()
	p := Load(root)
	fn(&p)
	return Save(root, p)
}
