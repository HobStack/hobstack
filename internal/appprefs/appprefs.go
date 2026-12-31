// Package appprefs holds the application's preferences that are not in the database: where HobStack opens
// (own window or browser) and the window's size / position / zoom. The file is <date>/app.json.
package appprefs

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"sync"
	"time"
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

// The AI providers: the command line tools that can run agents.
const (
	Claude = "claude"
	Grok   = "grok"
	Codex  = "codex"
)

type Prefs struct {
	// Provider: the main AI provider, chosen on the start page; "" = not chosen yet
	Provider string `json:"provider,omitempty"`
	// Providers: the others that are on (Settings > AI providers)
	Providers []string `json:"providers,omitempty"`

	OpenIn string  `json:"openIn"`
	Frame  *Frame  `json:"window,omitempty"`
	Zoom   float64 `json:"zoom,omitempty"` // 0 = 1.0
	// system notifications (Settings > App); nil = on
	NotifyDone  *bool `json:"notifyDone,omitempty"`
	NotifyNeeds *bool `json:"notifyNeeds,omitempty"`
	// the floating button on the desktop (Settings > App, macOS); nil = off
	Floating *bool  `json:"floating,omitempty"`
	FloatPos *Point `json:"floatPos,omitempty"` // the button's origin, set by dragging it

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
	Model     string `json:"model,omitempty"` // "" = the main provider's default
	Effort    string `json:"effort,omitempty"`
	AccountID int64  `json:"accountId,omitempty"` // the Claude account; 0 = Default
	// Accounts: the account of each other provider, for when it runs on it, {"grok": 3}; a missing one = Default
	Accounts map[string]int64 `json:"accounts,omitempty"`
	Hidden   bool             `json:"hidden,omitempty"` // true = no floating button (Cmd+K still opens it)
	// past this many context tokens the next message starts a fresh Claude session; 0 = the default, -1 = never
	ContextLimit int64 `json:"contextLimit,omitempty"`
}

// DefaultAssistantContext: the context limit when Settings → Assistant has none.
const DefaultAssistantContext = 150_000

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
	if a.ContextLimit != 0 && a.ContextLimit != -1 && (a.ContextLimit < 10_000 || a.ContextLimit > 1_000_000) {
		return errors.New("contextLimit must be -1 (never), 0 (the default) or 10000 to 1000000 tokens")
	}
	return nil
}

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

// FloatingOn: the floating button is shown; missing = off.
func (p Prefs) FloatingOn() bool { return p.Floating != nil && *p.Floating }

// Notify: "a project finished" and "something needs you"; missing = on.
func (p Prefs) Notify() (done, needs bool) {
	return p.NotifyDone == nil || *p.NotifyDone, p.NotifyNeeds == nil || *p.NotifyNeeds
}

// Main is the provider of new agents and of HobStack's own runs. Before a choice it is Claude Code, the only one there was.
func (p Prefs) Main() string {
	if p.Provider == "" {
		return Claude
	}
	return p.Provider
}

// On says whether agents may run on the provider.
func (p Prefs) On(provider string) bool {
	return p.Main() == provider || slices.Contains(p.Providers, provider)
}

// Turn turns a provider that is not the main one on or off.
func (p *Prefs) Turn(provider string, on bool) {
	p.Providers = slices.DeleteFunc(p.Providers, func(x string) bool { return x == provider })
	if on && provider != p.Main() {
		p.Providers = append(p.Providers, provider)
	}
}

// ProviderReady: at least one provider that is on is installed, so runs can start.
func (p Prefs) ProviderReady(installed func(provider string) bool) bool {
	return installed(p.Main()) || slices.ContainsFunc(p.Providers, installed)
}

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
