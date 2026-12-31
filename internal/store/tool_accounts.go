package store

import (
	"encoding/json"
	"fmt"
	"path/filepath"
	"strconv"
	"time"

	"hobstack/internal/models"
)

// ToolAccounts: the account chosen for each provider other than Claude Code, {"grok": 3}. A missing one = Default.
type ToolAccounts map[string]int64

func (a ToolAccounts) column() string {
	if len(a) == 0 {
		return "{}"
	}
	b, _ := json.Marshal(a)
	return string(b)
}

// ToolAccount is another sign-in of a provider, for the projects that choose it. The tool itself writes it, in Dir.
type ToolAccount struct {
	ID        int64     `json:"id"`
	Provider  string    `json:"provider"`
	Name      string    `json:"name"`
	CreatedAt time.Time `json:"createdAt"`
	Projects  int       `json:"projects"` // how many projects use it
	Dir       string    `json:"-"`        // the folder its login was made in (GROK_HOME, CODEX_HOME)
}

// Env: what a run of a project on the account gets (runner takes from Spec.Env what is the engine's).
func (a ToolAccount) Env() []string {
	if a.Provider == models.EngineGrok {
		return []string{"GROK_AUTH_PATH=" + filepath.Join(a.Dir, "auth.json")}
	}
	return []string{"CODEX_HOME=" + a.Dir}
}

// provider is one of ours, never text from outside, but the path is built from the bound column all the same
const toolAccountCols = `id, provider, name, created_at,
	(SELECT COUNT(*) FROM projects WHERE json_extract(projects.tool_accounts, '$.' || tool_accounts.provider) = tool_accounts.id)`

func (s *Store) scanToolAccount(sc scanner) (ToolAccount, error) {
	var a ToolAccount
	var created string
	if err := sc.Scan(&a.ID, &a.Provider, &a.Name, &created, &a.Projects); err != nil {
		return ToolAccount{}, notFound(err)
	}
	a.CreatedAt = parseTime(created)
	a.Dir = filepath.Join(s.Root, a.Provider, "accounts", strconv.FormatInt(a.ID, 10))
	return a, nil
}

func (s *Store) ToolAccounts(provider string) ([]ToolAccount, error) {
	rows, err := s.db.Query(`SELECT `+toolAccountCols+` FROM tool_accounts WHERE provider = ? ORDER BY name COLLATE NOCASE`, provider)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []ToolAccount{}
	for rows.Next() {
		a, err := s.scanToolAccount(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, a)
	}
	return out, rows.Err()
}

func (s *Store) ToolAccount(provider string, id int64) (ToolAccount, error) {
	return s.scanToolAccount(s.db.QueryRow(`SELECT `+toolAccountCols+` FROM tool_accounts WHERE provider = ? AND id = ?`, provider, id))
}

func (s *Store) AddToolAccount(provider, name string) (ToolAccount, error) {
	res, err := s.db.Exec(`INSERT INTO tool_accounts (provider, name, created_at) VALUES (?, ?, ?)`, provider, name, now())
	if isUnique(err) {
		return ToolAccount{}, ErrConflict
	}
	if err != nil {
		return ToolAccount{}, err
	}
	id, err := res.LastInsertId()
	if err != nil {
		return ToolAccount{}, err
	}
	return s.ToolAccount(provider, id)
}

// DeleteToolAccount deletes the row; the caller deletes the sign-in (Dir).
func (s *Store) DeleteToolAccount(provider string, id int64) error {
	a, err := s.ToolAccount(provider, id)
	if err != nil {
		return err
	}
	if a.Projects > 0 {
		return ErrAccountInUse
	}
	return mustAffect(s.db.Exec(`DELETE FROM tool_accounts WHERE id = ?`, id))
}

// SetProjectToolAccounts replaces the project's choices. Its agents on those providers start a new session at their next
// run: the account is part of the session's hash (team.startRunOpts).
func (s *Store) SetProjectToolAccounts(projectID int64, accounts ToolAccounts) error {
	return mustAffect(s.db.Exec(`UPDATE projects SET tool_accounts = ? WHERE id = ?`, accounts.column(), projectID))
}

// ToolAccountsEnv: the accounts as environment for a run. One that no longer exists is an error: what was set to an
// account does not run on the default one.
func (s *Store) ToolAccountsEnv(accounts ToolAccounts) ([]string, error) {
	var env []string
	for _, provider := range models.Tools {
		if id := accounts[provider]; id != 0 {
			a, err := s.ToolAccount(provider, id)
			if err != nil {
				return nil, fmt.Errorf("%s account: %w", models.ProviderName(provider), err)
			}
			env = append(env, a.Env()...)
		}
	}
	return env, nil
}

// ProjectEnv: the project's accounts, one per provider, as environment for its runs; empty = Default for all.
func (s *Store) ProjectEnv(projectID int64) ([]string, error) {
	var env []string
	a, err := s.ProjectAccount(projectID)
	if err != nil {
		return nil, fmt.Errorf("Claude account: %w", err)
	}
	if a != nil {
		env = append(env, a.Env()...)
	}
	var column string
	if err := s.db.QueryRow(`SELECT tool_accounts FROM projects WHERE id = ?`, projectID).Scan(&column); err != nil {
		return nil, notFound(err)
	}
	var accounts ToolAccounts
	if err := json.Unmarshal([]byte(column), &accounts); err != nil {
		return nil, err
	}
	tools, err := s.ToolAccountsEnv(accounts)
	return append(env, tools...), err
}

// AgentsOn counts the agents, in all projects, whose model runs on the provider.
func (s *Store) AgentsOn(provider string) (int, error) {
	rows, err := s.db.Query(`SELECT model FROM agents WHERE deleted = 0`)
	if err != nil {
		return 0, err
	}
	defer rows.Close()
	n := 0
	for rows.Next() {
		var model string
		if err := rows.Scan(&model); err != nil {
			return 0, err
		}
		if models.ProviderOf(model) == provider {
			n++
		}
	}
	return n, rows.Err()
}
