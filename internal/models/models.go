// Package models holds the list of models an agent can use: Claude's, and the ones of other engines, whose ids
// start with the engine ("grok/grok-4.7", "codex/gpt-6-luna").
// It is the single source: the server validates against it, and the UI gets it from /api/info.
package models

import (
	"regexp"
	"slices"
	"strings"
	"sync/atomic"
)

const (
	// GroupLatest: aliases that Claude Code always translates to the newest
	// version in the family (e.g. "opus" = the newest Opus).
	GroupLatest = "latest"
	// GroupPinned: exact IDs; the agent stays on the chosen version.
	GroupPinned = "pinned"
)

// The models of another provider are in a group named after it (EngineGrok, EngineCodex).

type Model struct {
	ID    string `json:"id"`    // what claude receives at --model; with a prefix for another engine
	Label string `json:"label"` // what the user sees
	Group string `json:"group"`
}

// All is the list shown in the UI, in this order: in each group the most capable model first, the lightest last
// (Fable, Opus, Sonnet, Haiku; newer versions first). Every model select (agents, the wizard, the map, the
// assistant) draws this order. When a new model appears, you add it here (the exact ID, without a date suffix).
var All = []Model{
	{ID: "fable", Label: "Fable (latest)", Group: GroupLatest},
	{ID: "opus", Label: "Opus (latest)", Group: GroupLatest},
	{ID: "sonnet", Label: "Sonnet (latest)", Group: GroupLatest},
	{ID: "haiku", Label: "Haiku (latest)", Group: GroupLatest},

	{ID: "claude-fable-5-1", Label: "Fable 5.1", Group: GroupPinned},
	{ID: "claude-fable-5", Label: "Fable 5", Group: GroupPinned},
	{ID: "claude-opus-5-5", Label: "Opus 5.5", Group: GroupPinned},
	{ID: "claude-opus-5", Label: "Opus 5", Group: GroupPinned},
	{ID: "claude-opus-4-8", Label: "Opus 4.8", Group: GroupPinned},
	{ID: "claude-opus-4-7", Label: "Opus 4.7", Group: GroupPinned},
	{ID: "claude-opus-4-6", Label: "Opus 4.6", Group: GroupPinned},
	{ID: "claude-sonnet-5-5", Label: "Sonnet 5.5", Group: GroupPinned},
	{ID: "claude-sonnet-5", Label: "Sonnet 5", Group: GroupPinned},
	{ID: "claude-sonnet-4-6", Label: "Sonnet 4.6", Group: GroupPinned},
	{ID: "claude-haiku-4-5", Label: "Haiku 4.5", Group: GroupPinned},
}

// The providers. Tools are the ones other than Claude Code: their ids are also the engine in "grok/..." and "codex/..."
// (runner.EngineGrok, runner.EngineCodex).
const (
	EngineClaude = "claude"
	EngineGrok   = "grok"
	EngineCodex  = "codex"
)

var Tools = []string{EngineGrok, EngineCodex}

// ProviderName is the name shown to the user.
func ProviderName(provider string) string {
	switch provider {
	case "", EngineClaude:
		return "Claude Code"
	case EngineGrok:
		return "Grok"
	case EngineCodex:
		return "Codex"
	}
	return provider
}

// toolID: the model's name goes on the tool's command line. Which names exist depends on the account, so the tool itself
// refuses the unknown ones.
var toolID = regexp.MustCompile(`^(?:grok|codex)/[a-z0-9][a-z0-9._-]{0,60}$`)

// Split returns the engine of a model id ("" = Claude Code) and the name that engine knows it by.
func Split(id string) (engine, name string) {
	if engine, name, ok := strings.Cut(id, "/"); ok && slices.Contains(Tools, engine) {
		return engine, name
	}
	return "", id
}

// ProviderOf: the provider that runs the model.
func ProviderOf(id string) string {
	if engine, _ := Split(id); engine != "" {
		return engine
	}
	return EngineClaude
}

// DefaultOf is the model of a provider when nobody chose one. For a tool it leaves the choice to the tool (its own default
// for the account), so it needs no list of models.
func DefaultOf(provider string) string {
	if slices.Contains(Tools, provider) {
		return provider + "/default"
	}
	return "sonnet"
}

// ReportsContext: whether the engine says how full its context is. Grok does not.
func ReportsContext(engine string) bool { return engine != EngineGrok }

// The providers the user works with (Settings → AI providers, appprefs.Prefs.Provider): the main one runs what the user
// did not choose a model for; the others only what the user puts on them. The first is the main one; nil = Claude Code.
var providers atomic.Pointer[[]string]

// SetProviders is called at startup and when the user changes them: the main one, then the others that are on.
func SetProviders(main string, others ...string) {
	list := append([]string{main}, others...)
	providers.Store(&list)
}

func on() []string {
	if p := providers.Load(); p != nil {
		return *p
	}
	return []string{EngineClaude}
}

// Default is the model of what the user did not choose one for: a new project's lead, the moderator, code notes...
func Default() string { return DefaultOf(on()[0]) }

// Adapt is for a model picked by an agent (a lead that adds one, the wizard's proposal, a draft). They know only Claude's
// names: with another main provider the pick becomes that one's default. Anything else stays as it is.
func Adapt(id string) string {
	if on()[0] != EngineClaude && ValidClaude(id) {
		return Default()
	}
	return id
}

// Usable is for a model the user picked for one of HobStack's own runs, maybe long ago: one of a provider that is off
// becomes the default.
func Usable(id string) string {
	if Valid(id) && !slices.Contains(on(), ProviderOf(id)) {
		return Default()
	}
	return id
}

// Valid tells whether an agent can use the model.
func Valid(id string) bool { return ValidClaude(id) || toolID.MatchString(id) }

// ValidClaude tells whether the id is one of Claude's.
func ValidClaude(id string) bool {
	for _, m := range All {
		if m.ID == id {
			return true
		}
	}
	return false
}

// Efforts: the values claude accepts at --effort (claude --help, 2.1.337), from the lightest.
// An agent with no effort ("") gets no flag: Claude Code's default for the model.
var Efforts = []string{"low", "medium", "high", "xhigh", "max"}

// ValidEffort tells whether e is "" (the default) or one of Efforts.
func ValidEffort(e string) bool {
	if e == "" {
		return true
	}
	for _, x := range Efforts {
		if x == e {
			return true
		}
	}
	return false
}
