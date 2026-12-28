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
	CreatedAt time.Time       `json:"createdAt"`
	Files     []AssistantFile `json:"files,omitempty"` // what the user attached; user rows only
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
	ts, files := now(), ""
	if len(m.Files) > 0 {
		raw, err := json.Marshal(m.Files)
		if err != nil {
			return err
		}
		files = string(raw)
	}
	res, err := s.db.Exec(`INSERT INTO assistant_messages (role, text, page, run_id, batch_id, created_at, files) VALUES (?, ?, ?, ?, ?, ?, ?)`,
		m.Role, m.Text, m.Page, m.RunID, m.BatchID, ts, files)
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
	rows, err := s.db.Query(`SELECT id, role, text, page, run_id, batch_id, created_at, files FROM
		(SELECT * FROM assistant_messages WHERE id >= ? AND id < ? ORDER BY id DESC LIMIT ?) ORDER BY id`, fromID, before, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []AssistantMessage
	for rows.Next() {
		var m AssistantMessage
		var created, files string
		if err := rows.Scan(&m.ID, &m.Role, &m.Text, &m.Page, &m.RunID, &m.BatchID, &created, &files); err != nil {
			return nil, err
		}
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

// AssistantUnread: the visible chat has something from the assistant (not the user's own messages, nor what it says while it
// works) that the user has not seen.
func (s *Store) AssistantUnread() (bool, error) {
	var unread bool
	err := s.db.QueryRow(`SELECT EXISTS (SELECT 1 FROM assistant_messages m, assistant_state st
		WHERE st.id = 1 AND m.id > st.seen_id AND m.id >= st.chat_from AND m.role NOT IN ('user', 'aside'))`).Scan(&unread)
	return unread, err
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
