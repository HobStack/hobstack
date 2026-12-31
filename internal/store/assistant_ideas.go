package store

import (
	"database/sql"
	"errors"
	"time"
)

// Idea: something the assistant (or a lead) suggested, or a question it asked, and what the user decided.
type Idea struct {
	ID        int64
	ProjectID int64 // 0 = not about one project
	Kind      string
	Topic     string
	Title     string
	MadeBy    string // the lead who suggested it; "" = the assistant
	Status    string
	CreatedAt time.Time
	DecidedAt time.Time // zero = not decided
}

const (
	IdeaSuggestion = "idea"
	IdeaQuestion   = "question"

	IdeaOpen     = "open"
	IdeaApplied  = "applied"
	IdeaAnswered = "answered"
	IdeaLater    = "later"
	IdeaNever    = "never"
)

func (s *Store) AddIdea(i *Idea) error {
	ts := now()
	res, err := s.db.Exec(`INSERT INTO assistant_ideas (project_id, kind, topic, title, made_by, created_at) VALUES (?, ?, ?, ?, ?, ?)`,
		nullID(i.ProjectID), i.Kind, i.Topic, i.Title, i.MadeBy, ts)
	if err != nil {
		return err
	}
	i.Status, i.CreatedAt = IdeaOpen, parseTime(ts)
	i.ID, err = res.LastInsertId()
	return err
}

// Ideas returns every suggestion and question, the newest first.
func (s *Store) Ideas() ([]Idea, error) {
	rows, err := s.db.Query(`SELECT id, COALESCE(project_id, 0), kind, topic, title, made_by, status, created_at, decided_at
		FROM assistant_ideas ORDER BY id DESC`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []Idea
	for rows.Next() {
		var i Idea
		var created, decided string
		if err := rows.Scan(&i.ID, &i.ProjectID, &i.Kind, &i.Topic, &i.Title, &i.MadeBy, &i.Status, &created, &decided); err != nil {
			return nil, err
		}
		i.CreatedAt = parseTime(created)
		if decided != "" {
			i.DecidedAt = parseTime(decided)
		}
		out = append(out, i)
	}
	return out, rows.Err()
}

func (s *Store) DecideIdea(id int64, status string) error {
	_, err := s.db.Exec(`UPDATE assistant_ideas SET status = ?, decided_at = ? WHERE id = ?`, status, now(), id)
	return err
}

// Fact: something the assistant knows about the user or how a project works. The user sees and edits the list.
type Fact struct {
	ID        int64     `json:"id"`
	ProjectID int64     `json:"projectId,omitempty"`
	Project   string    `json:"project,omitempty"`
	Text      string    `json:"text"`
	Question  string    `json:"question,omitempty"`
	UpdatedAt time.Time `json:"updatedAt"`
}

// Facts: the ones that hold everywhere first, then by project.
func (s *Store) Facts() ([]Fact, error) {
	rows, err := s.db.Query(`SELECT f.id, COALESCE(f.project_id, 0), COALESCE(p.name, ''), f.text, f.question, f.updated_at
		FROM assistant_facts f LEFT JOIN projects p ON p.id = f.project_id
		ORDER BY f.project_id IS NOT NULL, p.name COLLATE NOCASE, f.id`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Fact{}
	for rows.Next() {
		var f Fact
		var at string
		if err := rows.Scan(&f.ID, &f.ProjectID, &f.Project, &f.Text, &f.Question, &at); err != nil {
			return nil, err
		}
		f.UpdatedAt = parseTime(at)
		out = append(out, f)
	}
	return out, rows.Err()
}

// SaveFact adds a fact (ID 0) or changes one's text (ErrNotFound when it is gone).
func (s *Store) SaveFact(f *Fact) error {
	if f.ID == 0 {
		res, err := s.db.Exec(`INSERT INTO assistant_facts (project_id, text, question, updated_at) VALUES (?, ?, ?, ?)`,
			nullID(f.ProjectID), f.Text, f.Question, now())
		if err != nil {
			return err
		}
		f.ID, err = res.LastInsertId()
		return err
	}
	res, err := s.db.Exec(`UPDATE assistant_facts SET text = ?, updated_at = ? WHERE id = ?`, f.Text, now(), f.ID)
	return oneRow(res, err)
}

func (s *Store) DeleteFact(id int64) error {
	res, err := s.db.Exec(`DELETE FROM assistant_facts WHERE id = ?`, id)
	return oneRow(res, err)
}

func oneRow(res sql.Result, err error) error {
	if err != nil {
		return err
	}
	if n, err := res.RowsAffected(); err != nil {
		return err
	} else if n == 0 {
		return ErrNotFound
	}
	return nil
}

// IdeasLookedAt: when the assistant last looked for something to suggest; zero = never.
func (s *Store) IdeasLookedAt() (time.Time, error) {
	var at string
	err := s.db.QueryRow(`SELECT ideas_at FROM assistant_state WHERE id = 1`).Scan(&at)
	if err != nil || at == "" {
		return time.Time{}, err
	}
	return parseTime(at), nil
}

func (s *Store) SetIdeasLookedAt(at time.Time) error {
	_, err := s.db.Exec(`UPDATE assistant_state SET ideas_at = ? WHERE id = 1`, at.UTC().Format(time.RFC3339Nano))
	return err
}

// AssistantUsed: the user has written to the assistant at least once.
func (s *Store) AssistantUsed() (bool, error) {
	var used bool
	err := s.db.QueryRow(`SELECT EXISTS (SELECT 1 FROM assistant_messages WHERE role = 'user')`).Scan(&used)
	return used, err
}

// ActiveProjects: the projects the user wrote in or gave tasks to since then, the busiest first.
func (s *Store) ActiveProjects(since time.Time) ([]int64, error) {
	at := since.UTC().Format(time.RFC3339Nano)
	rows, err := s.db.Query(`SELECT project_id FROM (
			SELECT project_id FROM messages WHERE kind = 'msg' AND author = ? AND via = '' AND created_at > ?
			UNION ALL SELECT project_id FROM tasks WHERE by_user = 1 AND created_at > ?)
		GROUP BY project_id ORDER BY COUNT(*) DESC, project_id`, AuthorUser, at, at)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []int64
	for rows.Next() {
		var id int64
		if err := rows.Scan(&id); err != nil {
			return nil, err
		}
		out = append(out, id)
	}
	return out, rows.Err()
}

// Counted: a text and how many times it came up.
type Counted struct {
	Text  string
	Count int
}

// Habits: what the user and the agents did in a project since a moment, as it was written.
type Habits struct {
	Messages  []string  // the user's, in the agents' chats, the newest first
	SentBack  []string  // why the user sent work back
	Tasks     []string  // titles of the tasks that are not part of another
	Commands  []Counted // the exact commands the agents ran
	Approvals []Counted // what the agents asked approval for
	Failures  []Counted // why runs failed
}

// UserMessages: what the user wrote in a project's chats since then, the newest first, without what the assistant sent for them.
func (s *Store) UserMessages(projectID int64, since time.Time, limit int) ([]string, error) {
	rows, err := s.db.Query(`SELECT text FROM messages WHERE project_id = ? AND kind = 'msg' AND author = ? AND via = '' AND created_at > ?
		ORDER BY id DESC LIMIT ?`, projectID, AuthorUser, since.UTC().Format(time.RFC3339Nano), limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []string
	for rows.Next() {
		var t string
		if err := rows.Scan(&t); err != nil {
			return nil, err
		}
		out = append(out, t)
	}
	return out, rows.Err()
}

// Habits reads them; at most limit messages and tasks.
func (s *Store) Habits(projectID int64, since time.Time, limit int) (Habits, error) {
	var h Habits
	at := since.UTC().Format(time.RFC3339Nano)
	texts := func(dst *[]string, q string, args ...any) error {
		rows, err := s.db.Query(q, args...)
		if err != nil {
			return err
		}
		defer rows.Close()
		for rows.Next() {
			var t string
			if err := rows.Scan(&t); err != nil {
				return err
			}
			*dst = append(*dst, t)
		}
		return rows.Err()
	}
	counted := func(dst *[]Counted, q string, args ...any) error {
		rows, err := s.db.Query(q, args...)
		if err != nil {
			return err
		}
		defer rows.Close()
		for rows.Next() {
			var c Counted
			if err := rows.Scan(&c.Text, &c.Count); err != nil {
				return err
			}
			*dst = append(*dst, c)
		}
		return rows.Err()
	}
	messages, err := s.UserMessages(projectID, since, limit)
	h.Messages = messages
	err = errors.Join(err,
		texts(&h.SentBack, `SELECT CASE WHEN e.body != '' THEN e.body ELSE e.text END FROM task_events e JOIN tasks t ON t.id = e.task_id
			WHERE t.project_id = ? AND e.kind = 'sent_back' AND e.actor = 'You' AND e.created_at > ? ORDER BY e.id DESC LIMIT 15`, projectID, at),
		texts(&h.Tasks, `SELECT title FROM tasks WHERE project_id = ? AND parent_task_id IS NULL AND created_at > ? ORDER BY id DESC LIMIT ?`,
			projectID, at, limit),
		counted(&h.Commands, `SELECT c.command, COUNT(*) FROM task_changes c JOIN tasks t ON t.id = c.task_id
			WHERE t.project_id = ? AND c.kind = 'command' AND c.created_at > ? GROUP BY c.command`, projectID, at),
		counted(&h.Approvals, `SELECT CASE WHEN prefix != '' THEN prefix ELSE tool END, SUM(count) FROM access_requests
			WHERE project_id = ? AND created_at > ? GROUP BY 1 ORDER BY 2 DESC LIMIT 12`, projectID, at),
		counted(&h.Failures, `SELECT r.error, COUNT(*) FROM runs r JOIN agents a ON a.id = r.agent_id
			WHERE a.project_id = ? AND r.status = 'failed' AND r.error != '' AND r.started_at > ? GROUP BY r.error ORDER BY 2 DESC LIMIT 6`, projectID, at),
	)
	return h, err
}
