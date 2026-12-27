// Package opencode is the OpenCode CLI runner: `opencode run --format json`.
package opencode

import (
	"os"

	"hobstack/internal/runner"
)

// ID is the registry name of this runner.
const ID = "opencode"

// Runner implements runner.Runner for the OpenCode CLI.
type Runner struct {
	bin       func() string
	configDir string
}

// New returns an OpenCode runner. configDir holds the per-run 0600 configs.
func New(bin func() string, configDir string) *Runner {
	if bin == nil {
		bin = func() string { return "" }
	}
	return &Runner{bin: bin, configDir: configDir}
}

// Attach registers OpenCode on the Manager (does not change the default).
func Attach(m *runner.Manager, configDir string) {
	m.Register(New(m.OpenCode, configDir))
}

func (r *Runner) ID() string { return ID }

func (r *Runner) Kind() runner.Kind { return runner.KindCLI }

func (r *Runner) Caps() runner.Caps {
	return runner.Caps{
		WriteFiles:    true,
		Shell:         true,
		MCP:           true,
		Resume:        true,
		NativeBudget:  false,
		NativeCost:    true,
		Hooks:         false,
		PermissionAsk: true,
		StreamTools:   true,
	}
}

func (r *Runner) Binary() string { return r.bin() }

func (r *Runner) NewTracker() runner.Tracker { return &tracker{} }

// Env inherits the process environment (provider API keys) and appends extra / hook.
func (r *Runner) Env(extra, hook []string) []string {
	if len(extra) == 0 && len(hook) == 0 {
		return nil
	}
	env := os.Environ()
	env = append(env, extra...)
	return append(env, hook...)
}

// Compile turns req into `opencode run` arguments. The prompt is the last argument
// (PromptArg); the MCP servers and permissions go into a 0600 config file.
func (r *Runner) Compile(req runner.Request) (runner.Spec, error) {
	if req.ID == "" {
		req.ID = runner.NewID()
	}
	cfgPath, err := writeConfig(r.configDir, req)
	if err != nil {
		return runner.Spec{}, err
	}
	args := []string{"run", "--format", "json", "--auto", "--agent", "hobstack"}
	if req.Dir != "" {
		args = append(args, "--dir", req.Dir)
	}
	if req.Model != "" {
		args = append(args, "--model", req.Model)
	}
	if req.Effort != "" {
		args = append(args, "--variant", req.Effort)
	}
	if req.Resume != "" {
		args = append(args, "--session", req.Resume)
		if req.Fork {
			args = append(args, "--fork")
		}
	}
	env := append([]string{}, req.Env...)
	env = append(env, "OPENCODE_CONFIG="+cfgPath)
	return runner.Spec{
		ID:        req.ID,
		Key:       req.Key,
		Dir:       req.Dir,
		Args:      args,
		Prompt:    req.Prompt,
		Env:       env,
		HookEnv:   req.HookEnv,
		PromptArg: true,
		Cleanup:   func() { os.Remove(cfgPath) },
	}, nil
}
