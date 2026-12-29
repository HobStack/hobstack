package runner

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
)

// The engines: the command line tools that can run an agent.
const EngineClaude = "claude"

// An engine turns a run described in HobStack's words (Spec) into one tool's command line. The rest of the app
// (the tracker, the logs, the UI) knows a single event format, Claude Code's stream-json: an engine whose tool
// writes something else translates it (launch.translate).
type engine interface {
	launch(m *Manager, spec Spec) (launch, error)
}

// launch: the process to start for a run.
type launch struct {
	name      string // for messages
	bin       string
	args      []string
	env       []string                   // nil = the inherited environment
	translate func(line []byte) [][]byte // one line of the tool's output -> HobStack's events; nil = already in our format
	cleanup   func()                     // after the process ended or could not start; nil = nothing to do
}

// engineFor returns the run's engine ("" = claude).
func engineFor(name string) (engine, error) {
	switch name {
	case "", EngineClaude:
		return claudeEngine{}, nil
	case EngineGrok:
		return grokEngine{}, nil
	case EngineCodex:
		return codexEngine{}, nil
	}
	return nil, fmt.Errorf("unknown engine %q", name)
}

// findBinary looks for a command in the given folders, then in PATH (a double-clicked app does not have the terminal's).
func findBinary(name string, dirs ...string) string {
	file := name
	if runtime.GOOS == "windows" {
		file += ".exe"
	}
	for _, dir := range dirs {
		p := filepath.Join(dir, file)
		if info, err := os.Stat(p); err == nil && !info.IsDir() {
			return p
		}
	}
	if p, err := exec.LookPath(name); err == nil {
		return p
	}
	return ""
}
