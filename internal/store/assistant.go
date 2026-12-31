package store

import (
	"database/sql"
	"encoding/json"
	"errors"
	"math"
	"time"
)

// AssistantMessage is one row of the global assistant's chat.
type AssistantMessage struct {
	ID        int64           `json:"id"`
	Role      string          `json:"role"` // "user" | "assistant" | "event"
	Text      string          `json:"text"`
	Page      string          `json:"page"`              // JSON of the page the user was on; user rows only
	RunID     string          `json:"runId"`             // the run that wrote it, if any
	BatchID   int64           `json:"batchId,omitempty"` // role "batch": the change card it shows
	About     int64           `json:"about,omitempty"`   // the suggestion (batch) it is about: the user replies to it, or a run does it (assistant/suggestions.go)
	CreatedAt time.Time       `json:"createdAt"`
	Files     []AssistantFile `json:"files,omitempty"`   // what the user attached; user rows only
	Bubbles   []string        `json:"-"`                 // its lines for the desktop bubble, saved with an answer; read by AssistantNudge
	Choices   []string        `json:"choices,omitempty"` // the short answers it proposes, drawn as buttons (internal/replies)
}

// AssistantFile: a file attached to a message to the assistant, kept as Stored in its files folder.
type AssistantFile struct {
	Name   string `json:"name"`
	Stored string `json:"stored"`
	Mime   string `json:"mime"`
	Size   int64  `json:"size"`
}

// AssistantFile returns an attached file by its stored name, only when a message has it (ErrNotFound otherwise).
func (s *Store) AssistantFile(stored string) (AssistantFile, error) {
	var f AssistantFile
	err := s.db.QueryRow(`SELECT j.value ->> 'name', j.value ->> 'stored', j.value ->> 'mime', j.value ->> 'size'
		FROM assistant_messages m, json_each(m.files) j WHERE m.files <> '' AND j.value ->> 'stored' = ?`, stored).
		Scan(&f.Name, &f.Stored, &f.Mime, &f.Size)
	if errors.Is(err, sql.ErrNoRows) {
		err = ErrNotFound
	}
	return f, err
}

// AssistantHasFiles: a message of the conversation (id >= fromID) has files.
func (s *Store) AssistantHasFiles(fromID int64) (bool, error) {
	var n int
	err := s.db.QueryRow(`SELECT COUNT(*) FROM assistant_messages WHERE id >= ? AND files <> ''`, fromID).Scan(&n)
	return n > 0, err
}

// AssistantState is the assistant's single state row.
type AssistantState struct {
	SessionID     string  `json:"sessionId"`
	SystemHash    string  `json:"systemHash"`
	ChatFrom      int64   `json:"chatFrom"`   // first visible message id; 0 = all
	SpendMonth    string  `json:"spendMonth"` // "2026-12"
	SpendMonthUSD float64 `json:"spendMonthUsd"`
	SpendTotalUSD float64 `json:"spendTotalUsd"`
	ContextTokens int64   `json:"contextTokens"` // the context at the end of the last run; 0 = unknown or a fresh session
}

// AddAssistantMessage saves a message and sets its ID and CreatedAt.
func (s *Store) AddAssistantMessage(m *AssistantMessage) error {
	ts, files, bubbles := now(), "", ""
	if len(m.Bubbles) > 0 {
		raw, err := json.Marshal(m.Bubbles)
		if err != nil {
			return err
		}
		bubbles = string(raw)
	}
	if len(m.Files) > 0 {
		raw, err := json.Marshal(m.Files)
		if err != nil {
			return err
		}
		files = string(raw)
	}
	res, err := s.db.Exec(`INSERT INTO assistant_messages (role, text, page, run_id, batch_id, created_at, files, bubbles, about, choices) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		m.Role, m.Text, m.Page, m.RunID, m.BatchID, ts, files, bubbles, m.About, listText(m.Choices))
	if err != nil {
		return err
	}
	if m.ID, err = res.LastInsertId(); err != nil {
		return err
	}
	m.CreatedAt = parseTime(ts)
	return nil
}

// AssistantMessages returns the newest `limit` messages with id >= fromID, oldest first.
func (s *Store) AssistantMessages(fromID int64, limit int) ([]AssistantMessage, error) {
	return s.assistantMessages(fromID, math.MaxInt64, limit)
}

// AssistantPage: the newest `limit` messages with id >= fromID and < before (0 = the newest), oldest first; more = there are
// older ones.
func (s *Store) AssistantPage(fromID, before int64, limit int) (msgs []AssistantMessage, more bool, err error) {
	if before <= 0 {
		before = math.MaxInt64
	}
	if msgs, err = s.assistantMessages(fromID, before, limit+1); err != nil {
		return nil, false, err
	}
	if more = len(msgs) > limit; more {
		msgs = msgs[1:]
	}
	return msgs, more, nil
}

func (s *Store) assistantMessages(fromID, before int64, limit int) ([]AssistantMessage, error) {
	rows, err := s.db.Query(`SELECT id, role, text, page, run_id, batch_id, created_at, files, about, choices FROM
		(SELECT * FROM assistant_messages WHERE id >= ? AND id < ? ORDER BY id DESC LIMIT ?) ORDER BY id`, fromID, before, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []AssistantMessage
	for rows.Next() {
		var m AssistantMessage
		var created, files, choices string
		if err := rows.Scan(&m.ID, &m.Role, &m.Text, &m.Page, &m.RunID, &m.BatchID, &created, &files, &m.About, &choices); err != nil {
			return nil, err
		}
		m.Choices = textList(choices)
		if files != "" {
			if err := json.Unmarshal([]byte(files), &m.Files); err != nil {
				return nil, err
			}
		}
		m.CreatedAt = parseTime(created)
		out = append(out, m)
	}
	return out, rows.Err()
}

// AssistantState reads the single state row (created by the migration).
func (s *Store) AssistantState() (AssistantState, error) {
	var st AssistantState
	err := s.db.QueryRow(`SELECT session_id, system_hash, chat_from, spend_month, spend_month_usd, spend_total_usd,
		context_tokens FROM assistant_state WHERE id = 1`).
		Scan(&st.SessionID, &st.SystemHash, &st.ChatFrom, &st.SpendMonth, &st.SpendMonthUSD, &st.SpendTotalUSD,
			&st.ContextTokens)
	return st, err
}

// unseenRows: the rows that count as unread. Not the steps of an accepted suggestion, which the chat does not show.
const unseenRows = `st.id = 1 AND m.id > st.seen_id AND m.id >= st.chat_from AND m.role NOT IN ('user', 'aside')
	AND NOT (m.about != 0 AND (m.role = 'event' OR m.role = 'batch' AND EXISTS (SELECT 1 FROM assistant_batches d WHERE d.id = m.batch_id AND d.status = 'applied')))`

// AssistantUnread: the visible chat has something from the assistant (not the user's own messages, nor what it says while it
// works) that the user has not seen.
func (s *Store) AssistantUnread() (bool, error) {
	var unread bool
	err := s.db.QueryRow(`SELECT EXISTS (SELECT 1 FROM assistant_messages m, assistant_state st
		WHERE ` + unseenRows + `)`).Scan(&unread)
	return unread, err
}

// AssistantNudge: the newest thing the user has not seen in the assistant's chat, for the bubble beside its desktop icon.
type AssistantNudge struct {
	ID       int64     `json:"id"`
	At       time.Time `json:"at"`
	Ask      bool      `json:"ask"`                // an unseen change waits for the user's Apply
	Idea     bool      `json:"idea,omitempty"`     // a suggestion of its own is among it
	Question bool      `json:"question,omitempty"` // it asks something
	Card     int64     `json:"card,omitempty"`     // the newest of those two, a question first: what a click on the icon opens
	Bad      bool      `json:"bad"`                // its last run failed (set by the assistant's Status)
	Say      string    `json:"say,omitempty"`      // a reminder that came due: the bubble says it as it is
	Lines    []string  `json:"lines,omitempty"`    // what it wrote for the bubble in the same run
}

// AssistantNudge returns nil when nothing is unread.
func (s *Store) AssistantNudge() (*AssistantNudge, error) {
	var n AssistantNudge
	var at, lines string
	err := s.db.QueryRow(`WITH unread AS (SELECT m.* FROM assistant_messages m, assistant_state st
			WHERE `+unseenRows+`)
		SELECT u.id, u.created_at,
			EXISTS (SELECT 1 FROM unread x JOIN assistant_batches b ON b.id = x.batch_id WHERE x.role = 'batch' AND b.status = ?),
			EXISTS (SELECT 1 FROM unread x JOIN assistant_batches b ON b.id = x.batch_id WHERE x.role = 'batch' AND b.status = ? AND b.tool = 'suggest_idea'),
			EXISTS (SELECT 1 FROM unread x JOIN assistant_batches b ON b.id = x.batch_id WHERE x.role = 'batch' AND b.status = ? AND b.tool = 'ask_question'),
			COALESCE((SELECT b.id FROM unread x JOIN assistant_batches b ON b.id = x.batch_id WHERE x.role = 'batch' AND b.status = ? AND b.tool IN ('ask_question', 'suggest_idea')
				ORDER BY b.tool = 'ask_question' DESC, x.id DESC LIMIT 1), 0),
			COALESCE((SELECT x.bubbles FROM unread x WHERE x.role = 'assistant' AND x.run_id = u.run_id AND u.run_id != '' ORDER BY x.id DESC LIMIT 1), ''),
			COALESCE((SELECT x.text FROM unread x WHERE x.run_id = ? ORDER BY x.id DESC LIMIT 1), '')
		FROM unread u ORDER BY u.id DESC LIMIT 1`, BatchProposed, BatchProposed, BatchProposed, BatchProposed, ReminderRun).Scan(&n.ID, &at, &n.Ask, &n.Idea, &n.Question, &n.Card, &lines, &n.Say)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	n.At = parseTime(at)
	if lines != "" {
		if err := json.Unmarshal([]byte(lines), &n.Lines); err != nil {
			return nil, err
		}
	}
	return &n, nil
}

// AssistantSeen: the user has the chat before their eyes; changed = something in it was unread.
func (s *Store) AssistantSeen() (changed bool, err error) {
	if changed, err = s.AssistantUnread(); err != nil || !changed {
		return false, err
	}
	_, err = s.db.Exec(`UPDATE assistant_state SET seen_id = (SELECT MAX(id) FROM assistant_messages) WHERE id = 1`)
	return err == nil, err
}

// SetAssistantSession saves the Claude session and the hash of the system prompt it was started with.
func (s *Store) SetAssistantSession(sessionID, systemHash string) error {
	_, err := s.db.Exec(`UPDATE assistant_state SET session_id = ?, system_hash = ? WHERE id = 1`, sessionID, systemHash)
	return err
}

// SetAssistantContext saves the context size at the end of the last run (0 = a fresh session).
func (s *Store) SetAssistantContext(tokens int64) error {
	_, err := s.db.Exec(`UPDATE assistant_state SET context_tokens = ? WHERE id = 1`, tokens)
	return err
}

// AssistantNewChat drops the Claude session and hides the old messages (they stay saved):
// the visible chat starts at the next message id.
func (s *Store) AssistantNewChat() error {
	_, err := s.db.Exec(`UPDATE assistant_state SET session_id = '', system_hash = '', context_tokens = 0,
		chat_from = (SELECT COALESCE(MAX(id), 0) + 1 FROM assistant_messages) WHERE id = 1`)
	return err
}

// AddAssistantSpend adds a run's cost; the month counter restarts when the month of `at` changes.
func (s *Store) AddAssistantSpend(usd float64, at time.Time) error {
	month := at.Format("2006-01")
	_, err := s.db.Exec(`UPDATE assistant_state SET
		spend_month_usd = CASE WHEN spend_month = ? THEN spend_month_usd + ? ELSE ? END,
		spend_month = ?, spend_total_usd = spend_total_usd + ? WHERE id = 1`,
		month, usd, usd, month, usd)
	return err
}
