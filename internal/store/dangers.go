package store

import (
	"crypto/rand"
	"encoding/hex"
	"slices"
	"strings"
)

// Danger: something risky, described in words, and what happens when a command does it. The agent judges its commands
// against the description (prompt.DangerTurn) and asks with ask_permission; HobStack itself stops the Commands it knows.
type Danger struct {
	Key      string   `json:"key"`
	Text     string   `json:"text"`
	Mode     string   `json:"mode"`
	Own      bool     `json:"own"`      // written by the user, not built in
	Commands []string `json:"commands"` // well-known commands that do it, for any kind of project
}

// Dangers: the built-in descriptions. Their commands belong to no language or framework: those are for the agent to judge.
var Dangers = []Danger{
	{Key: "files", Mode: CmdAsk, Text: "Deletes files or folders that cannot be made again", Commands: []string{"rm -rf"}},
	{Key: "data", Mode: CmdAsk, Text: "Deletes, empties or resets a database or its data",
		Commands: []string{"dropdb", "docker compose down -v", "docker volume rm", "docker volume prune"}},
	{Key: "git", Mode: CmdAsk, Text: "Loses uncommitted work in git or rewrites the history on the server",
		Commands: []string{"git push --force", "git reset --hard", "git clean"}},
	{Key: "remote", Mode: CmdAsk, Text: "Connects to another computer or sends files to it", Commands: []string{"ssh", "scp", "sftp", "rsync"}},
	{Key: "publish", Mode: CmdAsk, Text: "Publishes a package or a release, or changes what runs in production",
		Commands: []string{"npm publish", "cargo publish", "docker push", "gh release create", "kubectl apply", "kubectl delete", "terraform apply", "terraform destroy"}},
	{Key: "install", Mode: CmdAsk, Text: "Installs programs on the computer, outside the project",
		Commands: []string{"brew install", "apt install", "apt-get install", "dnf install", "winget install", "choco install"}},
	{Key: "admin", Mode: CmdBlock, Text: "Runs as administrator", Commands: []string{"sudo"}},
}

// DefaultCommandRules: the commands of the built-in descriptions, each with its description's mode.
var DefaultCommandRules = DangerCommands(Dangers)

// DangerCommands: the known commands of the descriptions as command rules.
func DangerCommands(list []Danger) []CommandRule {
	out := []CommandRule{}
	for _, d := range list {
		for _, c := range d.Commands {
			out = append(out, CommandRule{Prefix: c, Mode: d.Mode})
		}
	}
	return out
}

// DangerRows: what is saved on a level (0 = all projects): changed modes (Text "") and the user's own descriptions.
func (s *Store) DangerRows(projectID int64) ([]Danger, error) {
	rows, err := s.db.Query(`SELECT key, text, mode FROM danger_rules WHERE project_id = ? ORDER BY rowid`, projectID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Danger{}
	for rows.Next() {
		d := Danger{Commands: []string{}}
		if err := rows.Scan(&d.Key, &d.Text, &d.Mode); err != nil {
			return nil, err
		}
		d.Own = d.Text != ""
		out = append(out, d)
	}
	return out, rows.Err()
}

// overlay puts a level's rows over a list: a changed mode, or one more description. A mode for one that is gone is skipped.
func overlay(list, rows []Danger) []Danger {
	out := slices.Clone(list)
	for _, r := range rows {
		if i := slices.IndexFunc(out, func(d Danger) bool { return d.Key == r.Key }); i >= 0 {
			out[i].Mode = r.Mode
		} else if r.Own {
			out = append(out, r)
		}
	}
	return out
}

// GlobalDangers: the descriptions for all projects.
func (s *Store) GlobalDangers() ([]Danger, error) {
	rows, err := s.DangerRows(0)
	return overlay(Dangers, rows), err
}

// ProjectDangers: the descriptions as they hold in a project.
func (s *Store) ProjectDangers(projectID int64) ([]Danger, error) {
	global, err := s.GlobalDangers()
	if err != nil {
		return nil, err
	}
	rows, err := s.DangerRows(projectID)
	return overlay(global, rows), err
}

// SetDangers replaces what is saved on a level. A new description of the user's (Key "") gets its key here. On level 0
// a built-in one that keeps its own mode is not saved.
func (s *Store) SetDangers(projectID int64, list []Danger) error {
	tx, err := s.db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if _, err := tx.Exec(`DELETE FROM danger_rules WHERE project_id = ?`, projectID); err != nil {
		return err
	}
	for _, d := range list {
		text := d.Text
		if i := slices.IndexFunc(Dangers, func(b Danger) bool { return b.Key == d.Key }); i >= 0 {
			if text = ""; projectID == 0 && Dangers[i].Mode == d.Mode {
				continue
			}
		} else if d.Key == "" {
			raw := make([]byte, 4)
			rand.Read(raw)
			d.Key = OwnDangerPrefix + hex.EncodeToString(raw)
		}
		if _, err := tx.Exec(`INSERT INTO danger_rules (project_id, key, text, mode, updated_at) VALUES (?, ?, ?, ?, ?)`,
			projectID, d.Key, text, d.Mode, now()); err != nil {
			return err
		}
	}
	return tx.Commit()
}

// SetDangerMode changes one description's mode in a project.
func (s *Store) SetDangerMode(projectID int64, key, mode string) error {
	_, err := s.db.Exec(`INSERT INTO danger_rules (project_id, key, mode, updated_at) VALUES (?, ?, ?, ?)
		ON CONFLICT (project_id, key) DO UPDATE SET mode = excluded.mode, updated_at = excluded.updated_at`, projectID, key, mode, now())
	return err
}

// OwnDangerPrefix starts the key of a description the user wrote.
const OwnDangerPrefix = "own-"

// approvedPrefix marks a command_grants row that allows one exact command, not a prefix.
const approvedPrefix = "cmd:"

// ApproveCommand lets the agent run exactly this command on a task (taskID nil = in chat, until New chat).
func (s *Store) ApproveCommand(projectID, agentID int64, taskID *int64, command string) error {
	return s.AddCommandGrant(projectID, agentID, taskID, approvedPrefix+command)
}

// ApprovedCommands: the exact commands the user allowed the agent on a task (taskID 0 = in chat).
func (s *Store) ApprovedCommands(agentID, taskID int64) ([]string, error) {
	var tid any
	if taskID != 0 {
		tid = taskID
	}
	rows, err := s.db.Query(`SELECT prefix FROM command_grants WHERE agent_id = ? AND task_id IS ? AND prefix LIKE 'cmd:%' ORDER BY id`, agentID, tid)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []string{}
	for rows.Next() {
		var c string
		if err := rows.Scan(&c); err != nil {
			return nil, err
		}
		out = append(out, strings.TrimPrefix(c, approvedPrefix))
	}
	return out, rows.Err()
}

// RecordDanger opens a request for one exact command that does something described as risky (key). The same command
// again on the same task (or in chat) is the same request; effect and reason are kept when the new ones are empty.
func (s *Store) RecordDanger(projectID, agentID int64, taskID *int64, command, key, effect, reason string) error {
	ts := now()
	res, err := s.db.Exec(`UPDATE access_requests SET count = count + 1, prefix = ?, updated_at = ?,
		effect = CASE WHEN ? = '' THEN effect ELSE ? END, reason = CASE WHEN ? = '' THEN reason ELSE ? END
		WHERE agent_id = ? AND task_id IS ? AND kind = ? AND detail = ? AND dismissed = 0`,
		key, ts, effect, effect, reason, reason, agentID, nullPtr(taskID), AccessDanger, command)
	if err != nil {
		return err
	}
	if n, err := res.RowsAffected(); err != nil || n > 0 {
		return err
	}
	_, err = s.db.Exec(`INSERT INTO access_requests (project_id, agent_id, task_id, tool, detail, prefix, kind, effect, reason, created_at, updated_at)
		VALUES (?, ?, ?, 'Bash', ?, ?, ?, ?, ?, ?, ?)`, projectID, agentID, nullPtr(taskID), command, key, AccessDanger, effect, reason, ts, ts)
	return err
}
