package opencode

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"time"
)

// AuthTimeout is how long an auth list / import / logout may run.
const AuthTimeout = 20 * time.Second

// CatalogProvider is a built-in OpenCode integration the Settings page can connect.
type CatalogProvider struct {
	ID       string `json:"id"`
	Name     string `json:"name"`
	NeedsKey bool   `json:"needsKey"`
	NeedsURL bool   `json:"needsUrl"`
	Hint     string `json:"hint,omitempty"`
}

// Catalog is the providers HobStack offers without a terminal.
func Catalog() []CatalogProvider {
	return []CatalogProvider{
		{ID: "xai", Name: "xAI / Grok", NeedsKey: true, Hint: "API key from console.x.ai"},
		{ID: "openai", Name: "OpenAI", NeedsKey: true, Hint: "API key from platform.openai.com"},
		{ID: "anthropic", Name: "Anthropic", NeedsKey: true, Hint: "API key from console.anthropic.com"},
		{ID: "google", Name: "Google / Gemini", NeedsKey: true, Hint: "Gemini API key from Google AI Studio"},
		{ID: "openrouter", Name: "OpenRouter", NeedsKey: true, Hint: "API key from openrouter.ai"},
		{ID: "deepseek", Name: "DeepSeek", NeedsKey: true, Hint: "API key from platform.deepseek.com"},
		{ID: "ollama", Name: "Ollama", NeedsURL: true, Hint: "Local Ollama is often http://127.0.0.1:11434/v1"},
		{ID: "custom", Name: "Custom / OpenAI-compatible", NeedsURL: true, Hint: "Any OpenAI-compatible endpoint"},
	}
}

func catalogByID(id string) (CatalogProvider, bool) {
	for _, p := range Catalog() {
		if p.ID == id {
			return p, true
		}
	}
	return CatalogProvider{}, false
}

// Connection is one saved OpenCode credential, without the secret.
type Connection struct {
	ID     string `json:"id"`
	Label  string `json:"label"`
	Method string `json:"method"`
}

// Integration is one provider from `opencode auth list --format json`.
type Integration struct {
	ID          string       `json:"id"`
	Name        string       `json:"name"`
	Connections []Connection `json:"connections"`
}

// ProviderStatus is what the Settings page shows: catalog + connected state, never a key.
type ProviderStatus struct {
	ID        string `json:"id"`
	Name      string `json:"name"`
	Connected bool   `json:"connected"`
	Label     string `json:"label,omitempty"`
	Method    string `json:"method,omitempty"`
	NeedsKey  bool   `json:"needsKey"`
	NeedsURL  bool   `json:"needsUrl"`
	Hint      string `json:"hint,omitempty"`
	BaseURL   string `json:"baseUrl,omitempty"`
	Custom    bool   `json:"custom,omitempty"`
}

// ConnectInput is the Settings form. Key is used only on the server and is never returned.
type ConnectInput struct {
	Key     string `json:"key"`
	BaseURL string `json:"baseUrl"`
	Name    string `json:"name"`
	Model   string `json:"model"`
	ID      string `json:"id"` // custom provider id
}

var providerID = regexp.MustCompile(`^[a-z][a-z0-9-]{0,39}$`)

// ConfigPath is the user OpenCode config HobStack edits for Ollama and custom providers.
func ConfigPath(home string) string {
	return filepath.Join(home, ".config", "opencode", "opencode.json")
}

// ListAuth runs `opencode auth list --format json`.
func ListAuth(ctx context.Context, bin string) ([]Integration, error) {
	out, err := runAuth(ctx, bin, nil, "auth", "list", "--standalone", "--format", "json")
	if err != nil {
		return nil, err
	}
	return ParseAuthList(out)
}

// ParseAuthList reads `opencode auth list --format json`. Secrets are not in this output.
func ParseAuthList(out string) ([]Integration, error) {
	out = strings.TrimSpace(out)
	if out == "" || out == "No authenticated integrations" {
		return []Integration{}, nil
	}
	var list []Integration
	if err := json.Unmarshal([]byte(out), &list); err != nil {
		return nil, fmt.Errorf("opencode auth list: %w", err)
	}
	if list == nil {
		list = []Integration{}
	}
	return list, nil
}

// ImportKey stores an API key with `opencode auth import` and the JSON on stdin, so the key is not on argv.
func ImportKey(ctx context.Context, bin, integrationID, key string) error {
	if strings.TrimSpace(key) == "" {
		return fmt.Errorf("API key is required")
	}
	id, err := newCredID()
	if err != nil {
		return err
	}
	entry := []map[string]any{{
		"id":            id,
		"integrationID": integrationID,
		"label":         "API key",
		"active":        true,
		"value":         map[string]any{"type": "key", "key": key},
	}}
	raw, err := json.Marshal(entry)
	if err != nil {
		return err
	}
	_, err = runAuth(ctx, bin, raw, "auth", "import", "--standalone")
	return err
}

// Logout removes every saved credential of one integration.
func Logout(ctx context.Context, bin, integrationID string) error {
	list, err := ListAuth(ctx, bin)
	if err != nil {
		return err
	}
	for _, integ := range list {
		if integ.ID != integrationID {
			continue
		}
		for _, c := range integ.Connections {
			if c.ID == "" {
				continue
			}
			if _, err := runAuth(ctx, bin, nil, "auth", "logout", "--standalone", integrationID, c.ID); err != nil {
				return err
			}
		}
	}
	return nil
}

func newCredID() (string, error) {
	var b [8]byte
	if _, err := rand.Read(b[:]); err != nil {
		return "", err
	}
	return "cred_hobstack_" + hex.EncodeToString(b[:]), nil
}

func runAuth(ctx context.Context, bin string, stdin []byte, args ...string) (string, error) {
	if bin == "" {
		return "", errNoBin
	}
	if _, ok := ctx.Deadline(); !ok {
		var cancel context.CancelFunc
		ctx, cancel = context.WithTimeout(ctx, AuthTimeout)
		defer cancel()
	}
	cmd := exec.CommandContext(ctx, bin, args...)
	if stdin != nil {
		cmd.Stdin = bytes.NewReader(stdin)
	}
	out, err := cmd.CombinedOutput()
	text := stripANSI(string(out))
	if err != nil {
		if ctx.Err() != nil {
			return "", fmt.Errorf("opencode auth timed out")
		}
		msg := strings.TrimSpace(text)
		if msg == "" {
			return "", err
		}
		return "", fmt.Errorf("%s", lastLine(msg))
	}
	return text, nil
}

func lastLine(s string) string {
	lines := strings.Split(s, "\n")
	for i := len(lines) - 1; i >= 0; i-- {
		line := strings.TrimSpace(strings.TrimLeft(lines[i], "│■┌└◇◒◐◓◑ "))
		if line != "" && line != "Failed" && line != "Done" {
			return line
		}
	}
	return strings.TrimSpace(s)
}

type ocConfig struct {
	Schema    string                    `json:"$schema,omitempty"`
	Providers map[string]map[string]any `json:"providers,omitempty"`
	rest      map[string]json.RawMessage
}

func readConfig(home string) (ocConfig, error) {
	cfg := ocConfig{Schema: "https://opencode.ai/config.json", Providers: map[string]map[string]any{}, rest: map[string]json.RawMessage{}}
	raw, err := os.ReadFile(ConfigPath(home))
	if err != nil {
		if os.IsNotExist(err) {
			return cfg, nil
		}
		return cfg, err
	}
	var all map[string]json.RawMessage
	if err := json.Unmarshal(raw, &all); err != nil {
		return cfg, fmt.Errorf("opencode config: %w", err)
	}
	if p, ok := all["providers"]; ok {
		_ = json.Unmarshal(p, &cfg.Providers)
		delete(all, "providers")
	}
	if s, ok := all["$schema"]; ok {
		_ = json.Unmarshal(s, &cfg.Schema)
		delete(all, "$schema")
	}
	if cfg.Providers == nil {
		cfg.Providers = map[string]map[string]any{}
	}
	cfg.rest = all
	return cfg, nil
}

func writeConfigFile(home string, cfg ocConfig) error {
	path := ConfigPath(home)
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return err
	}
	all := map[string]any{}
	for k, v := range cfg.rest {
		var decoded any
		if json.Unmarshal(v, &decoded) == nil {
			all[k] = decoded
		}
	}
	if cfg.Schema != "" {
		all["$schema"] = cfg.Schema
	}
	if len(cfg.Providers) > 0 {
		all["providers"] = cfg.Providers
	}
	raw, err := json.MarshalIndent(all, "", "  ")
	if err != nil {
		return err
	}
	tmp := path + ".tmp"
	if err := os.WriteFile(tmp, append(raw, '\n'), 0o600); err != nil {
		return err
	}
	return os.Rename(tmp, path)
}

func providerBaseURL(cfg ocConfig, id string) string {
	p := cfg.Providers[id]
	if p == nil {
		return ""
	}
	settings, _ := p["settings"].(map[string]any)
	if settings == nil {
		return ""
	}
	u, _ := settings["baseURL"].(string)
	return u
}

func setProviderURL(cfg *ocConfig, id, name, baseURL, model string, custom bool) {
	p := cfg.Providers[id]
	if p == nil {
		p = map[string]any{}
	}
	if name != "" {
		p["name"] = name
	}
	if custom {
		p["package"] = "@opencode/ai/providers/openai-compatible"
	}
	settings, _ := p["settings"].(map[string]any)
	if settings == nil {
		settings = map[string]any{}
	}
	settings["baseURL"] = baseURL
	p["settings"] = settings
	if model != "" {
		models, _ := p["models"].(map[string]any)
		if models == nil {
			models = map[string]any{}
		}
		models[model] = map[string]any{"name": model}
		p["models"] = models
	}
	cfg.Providers[id] = p
}

// Status builds the Settings list from auth list + config. Keys never leave this function.
func Status(home string, list []Integration) []ProviderStatus {
	cfg, _ := readConfig(home)
	connected := map[string]Integration{}
	for _, integ := range list {
		connected[integ.ID] = integ
	}
	var out []ProviderStatus
	seen := map[string]bool{}
	for _, p := range Catalog() {
		if p.ID == "custom" {
			continue
		}
		st := ProviderStatus{ID: p.ID, Name: p.Name, NeedsKey: p.NeedsKey, NeedsURL: p.NeedsURL, Hint: p.Hint,
			BaseURL: providerBaseURL(cfg, p.ID)}
		if integ, ok := connected[p.ID]; ok && len(integ.Connections) > 0 {
			st.Connected = true
			st.Label = integ.Connections[0].Label
			st.Method = integ.Connections[0].Method
		} else if p.ID == "ollama" && st.BaseURL != "" {
			st.Connected = true
			st.Label = "Base URL"
		}
		out = append(out, st)
		seen[p.ID] = true
	}
	for id, p := range cfg.Providers {
		if seen[id] || id == "ollama" {
			continue
		}
		name, _ := p["name"].(string)
		if name == "" {
			name = id
		}
		st := ProviderStatus{ID: id, Name: name, Connected: true, Custom: true, NeedsKey: true, NeedsURL: true,
			BaseURL: providerBaseURL(cfg, id), Label: "Custom"}
		if integ, ok := connected[id]; ok && len(integ.Connections) > 0 {
			st.Label = integ.Connections[0].Label
			st.Method = integ.Connections[0].Method
		}
		out = append(out, st)
	}
	return out
}

// Connect saves a provider. The API key goes to `opencode auth import` on stdin.
func Connect(ctx context.Context, bin, home, id string, in ConnectInput) error {
	id = strings.TrimSpace(strings.ToLower(id))
	in.Key = strings.TrimSpace(in.Key)
	in.BaseURL = strings.TrimSpace(in.BaseURL)
	in.Name = strings.TrimSpace(in.Name)
	in.Model = strings.TrimSpace(in.Model)
	in.ID = strings.TrimSpace(strings.ToLower(in.ID))

	if id == "custom" {
		if !providerID.MatchString(in.ID) {
			return fmt.Errorf("provider id must be a short lowercase name")
		}
		id = in.ID
	} else if _, ok := catalogByID(id); !ok {
		if !providerID.MatchString(id) {
			return fmt.Errorf("unknown provider")
		}
	}

	switch id {
	case "ollama":
		if in.BaseURL == "" {
			in.BaseURL = "http://127.0.0.1:11434/v1"
		}
		cfg, err := readConfig(home)
		if err != nil {
			return err
		}
		setProviderURL(&cfg, "ollama", "Ollama", in.BaseURL, "", false)
		if err := writeConfigFile(home, cfg); err != nil {
			return err
		}
		if in.Key != "" {
			_ = Logout(ctx, bin, "ollama")
			return ImportKey(ctx, bin, "ollama", in.Key)
		}
		return nil
	}

	if id != "ollama" && (catalogByIDMust(id) || in.BaseURL != "") {
		if in.BaseURL != "" || id != "" && !isCatalogKey(id) {
			if in.BaseURL == "" {
				return fmt.Errorf("base URL is required")
			}
			if in.Model == "" && !isCatalogKey(id) {
				return fmt.Errorf("model id is required")
			}
			cfg, err := readConfig(home)
			if err != nil {
				return err
			}
			name := in.Name
			if name == "" {
				name = id
			}
			setProviderURL(&cfg, id, name, in.BaseURL, in.Model, true)
			if err := writeConfigFile(home, cfg); err != nil {
				return err
			}
		}
	}

	if isCatalogKey(id) || in.Key != "" {
		if in.Key == "" {
			return fmt.Errorf("API key is required")
		}
		if err := Logout(ctx, bin, id); err != nil {
			return err
		}
		return ImportKey(ctx, bin, id, in.Key)
	}
	return nil
}

func isCatalogKey(id string) bool {
	p, ok := catalogByID(id)
	return ok && p.NeedsKey && !p.NeedsURL
}

func catalogByIDMust(id string) bool {
	_, ok := catalogByID(id)
	return ok
}

// Disconnect removes the saved credential and, for Ollama / custom, the config entry.
func Disconnect(ctx context.Context, bin, home, id string) error {
	id = strings.TrimSpace(strings.ToLower(id))
	if id == "" {
		return fmt.Errorf("unknown provider")
	}
	if err := Logout(ctx, bin, id); err != nil {
		return err
	}
	if id == "ollama" || !isCatalogKey(id) {
		cfg, err := readConfig(home)
		if err != nil {
			return err
		}
		delete(cfg.Providers, id)
		return writeConfigFile(home, cfg)
	}
	return nil
}
