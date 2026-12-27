package opencode

import (
	"context"
	"fmt"
	"os/exec"
	"strings"
	"sync"
	"time"
)

// ModelsTimeout is how long `opencode models` may run. A slow CLI must not stall the UI.
const ModelsTimeout = 15 * time.Second

// ModelsTTL is how long a successful list stays in memory.
const ModelsTTL = 30 * time.Second

// Model is one id from `opencode models` (`provider/model`).
type Model struct {
	ID       string `json:"id"`
	Provider string `json:"provider"`
	Name     string `json:"name"`
}

// ModelGroup is the models of one provider, in the order they first appeared.
type ModelGroup struct {
	Provider string   `json:"provider"`
	Models   []string `json:"models"`
}

// ParseModels reads `opencode models` output: one provider/model per line.
// Blank lines, comments, duplicates and lines without a slash are dropped.
func ParseModels(out string) []Model {
	seen := map[string]bool{}
	var models []Model
	for _, line := range strings.Split(out, "\n") {
		line = strings.TrimSpace(stripANSI(line))
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		// skip status lines such as "Models cache refreshed"
		if !strings.Contains(line, "/") || strings.ContainsAny(line, " \t") {
			continue
		}
		provider, name, ok := strings.Cut(line, "/")
		if !ok || provider == "" || name == "" {
			continue
		}
		if seen[line] {
			continue
		}
		seen[line] = true
		models = append(models, Model{ID: line, Provider: provider, Name: name})
	}
	return models
}

// GroupModels groups ids by the prefix before the first slash, keeping first-seen order.
func GroupModels(models []Model) []ModelGroup {
	index := map[string]int{}
	var groups []ModelGroup
	for _, m := range models {
		i, ok := index[m.Provider]
		if !ok {
			index[m.Provider] = len(groups)
			groups = append(groups, ModelGroup{Provider: m.Provider})
			i = len(groups) - 1
		}
		groups[i].Models = append(groups[i].Models, m.ID)
	}
	return groups
}

// ListModels runs `opencode models` and parses the ids. The timeout is ModelsTimeout
// unless ctx already ends sooner.
// --standalone starts a private server: without it, a fresh install with no background
// OpenCode service can hang until the timeout (verified with opencode 2.6.7).
func ListModels(ctx context.Context, bin string) ([]Model, error) {
	if bin == "" {
		return nil, errNoBin
	}
	if _, ok := ctx.Deadline(); !ok {
		var cancel context.CancelFunc
		ctx, cancel = context.WithTimeout(ctx, ModelsTimeout)
		defer cancel()
	}
	models, err := runModels(ctx, bin, "models", "--standalone")
	if err != nil && unknownFlag(err) {
		return runModels(ctx, bin, "models")
	}
	return models, err
}

func runModels(ctx context.Context, bin string, args ...string) ([]Model, error) {
	cmd := exec.CommandContext(ctx, bin, args...)
	out, err := cmd.CombinedOutput()
	if err != nil {
		if ctx.Err() != nil {
			return nil, fmt.Errorf("opencode models timed out")
		}
		msg := strings.TrimSpace(string(out))
		if msg == "" {
			return nil, err
		}
		return nil, fmt.Errorf("%s", msg)
	}
	return ParseModels(string(out)), nil
}

func unknownFlag(err error) bool {
	s := strings.ToLower(err.Error())
	return strings.Contains(s, "unknown") || strings.Contains(s, "unexpected") || strings.Contains(s, "unrecognized")
}

// ModelCache keeps the last successful `opencode models` list in memory.
type ModelCache struct {
	mu     sync.Mutex
	at     time.Time
	models []Model
	ttl    time.Duration
	now    func() time.Time
	list   func(ctx context.Context, bin string) ([]Model, error)
}

func NewModelCache() *ModelCache {
	return &ModelCache{ttl: ModelsTTL, now: time.Now, list: ListModels}
}

// Invalidate drops the cached list so the next Get runs `opencode models` again.
func (c *ModelCache) Invalidate() {
	if c == nil {
		return
	}
	c.mu.Lock()
	c.models, c.at = nil, time.Time{}
	c.mu.Unlock()
}

// Peek returns the cached list without running the CLI. Empty if nothing is cached yet.
func (c *ModelCache) Peek() []Model {
	if c == nil {
		return nil
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	return append([]Model{}, c.models...)
}

// Get returns the model list. refresh skips the TTL. A failed refresh keeps the last good list.
func (c *ModelCache) Get(ctx context.Context, bin string, refresh bool) (models []Model, cached bool, err error) {
	if c == nil {
		models, err = ListModels(ctx, bin)
		return models, false, err
	}
	c.mu.Lock()
	fresh := !refresh && len(c.models) > 0 && c.now().Sub(c.at) < c.ttl
	if fresh {
		out := append([]Model{}, c.models...)
		c.mu.Unlock()
		return out, true, nil
	}
	prev := append([]Model{}, c.models...)
	list := c.list
	c.mu.Unlock()

	got, err := list(ctx, bin)
	if err != nil {
		if len(prev) > 0 {
			return prev, true, err
		}
		return nil, false, err
	}
	c.mu.Lock()
	c.models = append([]Model{}, got...)
	c.at = c.now()
	c.mu.Unlock()
	return append([]Model{}, got...), false, nil
}
