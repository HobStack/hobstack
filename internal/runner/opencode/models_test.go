package opencode

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"
)

func TestParseModels(t *testing.T) {
	out := strings.Join([]string{
		"opencode/big-pickle",
		"opencode/deepseek-v4.1-flash-free",
		"",
		"# comment",
		"Models cache refreshed",
		"\x1b[32mxai/grok-4\x1b[0m",
		"openai/gpt-6.1-sol",
		"opencode/big-pickle", // duplicate
		"ollama/llama3.2",
		"openrouter/anthropic/claude-sonnet-5.5",
		"not-a-model",
		"  anthropic/claude-sonnet-5-5  ",
	}, "\n")
	got := ParseModels(out)
	want := []string{
		"opencode/big-pickle",
		"opencode/deepseek-v4.1-flash-free",
		"xai/grok-4",
		"openai/gpt-6.1-sol",
		"ollama/llama3.2",
		"openrouter/anthropic/claude-sonnet-5.5",
		"anthropic/claude-sonnet-5-5",
	}
	if len(got) != len(want) {
		t.Fatalf("got %d models, want %d: %+v", len(got), len(want), got)
	}
	for i, id := range want {
		if got[i].ID != id {
			t.Errorf("model %d = %q, want %q", i, got[i].ID, id)
		}
	}
	if got[5].Provider != "openrouter" || got[5].Name != "anthropic/claude-sonnet-5.5" {
		t.Fatalf("slash in model name: %+v", got[5])
	}
}

func TestGroupModels(t *testing.T) {
	groups := GroupModels(ParseModels("opencode/a\nxai/grok\nopencode/b\nopenai/gpt\n"))
	if len(groups) != 3 || groups[0].Provider != "opencode" || groups[1].Provider != "xai" || groups[2].Provider != "openai" {
		t.Fatalf("groups: %+v", groups)
	}
	if strings.Join(groups[0].Models, ",") != "opencode/a,opencode/b" {
		t.Fatalf("opencode group: %v", groups[0].Models)
	}
}

func TestListModelsFakeBin(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("sh")
	}
	bin := filepath.Join(t.TempDir(), "opencode")
	script := "#!/bin/sh\nif [ \"$1\" = models ]; then echo opencode/big-pickle; echo xai/grok-4; echo opencode/big-pickle; exit 0; fi\nexit 1\n"
	if err := os.WriteFile(bin, []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}
	got, err := ListModels(context.Background(), bin)
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 2 || got[0].ID != "opencode/big-pickle" || got[1].ID != "xai/grok-4" {
		t.Fatalf("%+v", got)
	}
}

func TestListModelsFallsBackWithoutStandalone(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("sh")
	}
	bin := filepath.Join(t.TempDir(), "opencode")
	script := "#!/bin/sh\nif [ \"$2\" = --standalone ]; then echo 'unknown flag: --standalone' >&2; exit 1; fi\nif [ \"$1\" = models ]; then echo ollama/llama3.2; exit 0; fi\nexit 1\n"
	if err := os.WriteFile(bin, []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}
	got, err := ListModels(context.Background(), bin)
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 1 || got[0].ID != "ollama/llama3.2" {
		t.Fatalf("%+v", got)
	}
}

func TestListModelsTimeout(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("sh")
	}
	bin := filepath.Join(t.TempDir(), "opencode")
	if err := os.WriteFile(bin, []byte("#!/bin/sh\nsleep 5\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 200*time.Millisecond)
	defer cancel()
	_, err := ListModels(ctx, bin)
	if err == nil || !strings.Contains(err.Error(), "timed out") {
		t.Fatalf("timeout: %v", err)
	}
}

func TestListModelsError(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("sh")
	}
	bin := filepath.Join(t.TempDir(), "opencode")
	if err := os.WriteFile(bin, []byte("#!/bin/sh\necho boom >&2\nexit 2\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	_, err := ListModels(context.Background(), bin)
	if err == nil || !strings.Contains(err.Error(), "boom") {
		t.Fatalf("error: %v", err)
	}
}

func TestModelCacheTTLAndRefresh(t *testing.T) {
	calls := 0
	now := time.Unix(1000, 0)
	c := NewModelCache()
	c.now = func() time.Time { return now }
	c.list = func(context.Context, string) ([]Model, error) {
		calls++
		return []Model{{ID: "opencode/a", Provider: "opencode", Name: "a"}}, nil
	}
	got, cached, err := c.Get(context.Background(), "bin", false)
	if err != nil || cached || calls != 1 || len(got) != 1 {
		t.Fatalf("first: cached=%v calls=%d err=%v got=%v", cached, calls, err, got)
	}
	got, cached, err = c.Get(context.Background(), "bin", false)
	if err != nil || !cached || calls != 1 {
		t.Fatalf("cached: cached=%v calls=%d err=%v", cached, calls, err)
	}
	got, cached, err = c.Get(context.Background(), "bin", true)
	if err != nil || cached || calls != 2 {
		t.Fatalf("refresh: cached=%v calls=%d err=%v", cached, calls, err)
	}
	now = now.Add(ModelsTTL + time.Second)
	_, cached, err = c.Get(context.Background(), "bin", false)
	if err != nil || cached || calls != 3 {
		t.Fatalf("expired: cached=%v calls=%d err=%v", cached, calls, err)
	}
}

func TestModelCacheKeepsLastGoodOnError(t *testing.T) {
	c := NewModelCache()
	c.list = func(context.Context, string) ([]Model, error) {
		return []Model{{ID: "opencode/a", Provider: "opencode", Name: "a"}}, nil
	}
	if _, _, err := c.Get(context.Background(), "bin", false); err != nil {
		t.Fatal(err)
	}
	c.list = func(context.Context, string) ([]Model, error) {
		return nil, errors.New("offline")
	}
	got, cached, err := c.Get(context.Background(), "bin", true)
	if err == nil || !cached || len(got) != 1 || got[0].ID != "opencode/a" {
		t.Fatalf("fallback: cached=%v err=%v got=%v", cached, err, got)
	}
}
