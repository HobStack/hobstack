package models

import "testing"

func TestEngineIDs(t *testing.T) {
	for id, want := range map[string]bool{"opus": true, "claude-opus-5": true, "grok/grok-4.7": true, "grok/gpt-6.2-sol": true,
		"codex/gpt-6-luna": true, "codex/default": true, "codex/-c": false, "grok/": false, "grok/--yolo": false, "grok/a b": false, "grok-4.7": false, "other/x": false, "": false} {
		if Valid(id) != want {
			t.Errorf("Valid(%q) = %v", id, !want)
		}
	}
	if ValidClaude("grok/grok-4.7") || !ValidClaude("opus") {
		t.Error("ValidClaude")
	}
	if e, n := Split("grok/grok-4.7"); e != EngineGrok || n != "grok-4.7" {
		t.Error(e, n)
	}
	if ProviderOf("codex/default") != EngineCodex || ProviderOf("opus") != EngineClaude || ProviderOf("other/x") != EngineClaude {
		t.Error("ProviderOf")
	}
	if e, n := Split("opus"); e != "" || n != "opus" {
		t.Error(e, n)
	}
}

func TestProviders(t *testing.T) {
	defer SetProviders(EngineClaude)
	SetProviders(EngineClaude, EngineGrok)
	if Default() != "sonnet" || Adapt("opus") != "opus" || Usable("grok/grok-4.7") != "grok/grok-4.7" {
		t.Error("Claude is the main one: nothing changes")
	}
	SetProviders(EngineClaude)
	if Usable("grok/grok-4.7") != "sonnet" || Usable("opus") != "opus" {
		t.Error("Grok turned off: what was set to it goes back to the default")
	}
	SetProviders(EngineGrok)
	if Default() != DefaultOf(EngineGrok) || Adapt("opus") != DefaultOf(EngineGrok) || Adapt("grok/grok-4.7") != "grok/grok-4.7" || Adapt("bad") != "bad" || Usable("opus") != DefaultOf(EngineGrok) {
		t.Error("only Grok: Claude's models become Grok's default, the rest stays")
	}
	SetProviders(EngineGrok, EngineClaude)
	if Adapt("opus") != DefaultOf(EngineGrok) || Usable("opus") != "opus" {
		t.Error("Grok main, Claude on: agents' picks follow the main one, the user's stay")
	}
}
