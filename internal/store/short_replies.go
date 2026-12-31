package store

import (
	"encoding/json"
	"sort"
	"strings"
	"time"
	"unicode"
)

// short_replies.go: the short messages the user writes again and again ("push", "yes, commit"), for the buttons under an
// agent's message (internal/replies). Counted from what is saved, with no model.

// ShortReply: one of them, as the user last wrote it.
type ShortReply struct {
	Text  string
	Count int
	After string // the end of the message it last answered in this very project (or in the assistant's chat); "" = only used elsewhere
}

const (
	shortReplyMax    = 8
	shortReplyLength = 40 // characters
	shortReplyWords  = 5
	shortReplyAfter  = 140
)

var plainLetters = strings.NewReplacer("ă", "a", "â", "a", "î", "i", "ș", "s", "ş", "s", "ț", "t", "ţ", "t")

// shortReplyKey: the same message whatever its capitals, diacritics and final mark; "" = not one to propose (a question,
// a number, a command, a sentence).
func shortReplyKey(text string) string {
	words := strings.Fields(plainLetters.Replace(strings.ToLower(text)))
	key := strings.TrimRight(strings.Join(words, " "), " .!")
	if len(words) > shortReplyWords || strings.HasSuffix(key, "?") || strings.HasPrefix(key, "/") || strings.HasPrefix(key, "(") ||
		!strings.ContainsFunc(key, unicode.IsLetter) {
		return ""
	}
	return key
}

// ShortReplies: the user's usual short messages since then, those of this project first (0 = the assistant's chat). One used
// only in another project counts when the user writes it in at least two: it is their habit, not that project's matter.
func (s *Store) ShortReplies(projectID int64, since time.Time) ([]ShortReply, error) {
	rows, err := s.db.Query(`SELECT project_id, id, text, created_at FROM messages
			WHERE author = 'user' AND kind = 'msg' AND reply = 0 AND via = '' AND length(text) <= ?1 AND created_at >= ?2
		UNION ALL SELECT 0, id, text, created_at FROM assistant_messages WHERE role = 'user' AND length(text) <= ?1 AND created_at >= ?2
		ORDER BY created_at, id`, shortReplyLength, since.UTC().Format(time.RFC3339Nano))
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	type habit struct {
		ShortReply
		key       string
		own, last int64 // times in this project, and the last message of it there
		projects  map[int64]bool
	}
	all := map[string]*habit{}
	for rows.Next() {
		var project, id int64
		var text, at string
		if err := rows.Scan(&project, &id, &text, &at); err != nil {
			return nil, err
		}
		key := shortReplyKey(text)
		if key == "" {
			continue
		}
		h := all[key]
		if h == nil {
			h = &habit{key: key, projects: map[int64]bool{}}
			all[key] = h
		}
		h.Text = strings.TrimRight(strings.Join(strings.Fields(text), " "), " .!")
		h.Count++
		h.projects[project] = true
		if project == projectID {
			h.own++
			h.last = id
		}
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	rows.Close() // one connection
	var list []*habit
	for _, h := range all {
		if h.own > 1 || len(h.projects) > 1 {
			list = append(list, h)
		}
	}
	sort.Slice(list, func(i, j int) bool {
		a, b := list[i], list[j]
		if a.own != b.own {
			return a.own > b.own
		}
		if a.Count != b.Count {
			return a.Count > b.Count
		}
		return a.key < b.key
	})
	out := []ShortReply{}
	for _, h := range list[:min(shortReplyMax, len(list))] {
		if h.last != 0 {
			if h.After, err = s.answeredBy(projectID, h.last); err != nil {
				return nil, err
			}
		}
		out = append(out, h.ShortReply)
	}
	return out, nil
}

// answeredBy: the last line of what the user had just read when they wrote the message; "" = nothing before it
func (s *Store) answeredBy(projectID, id int64) (string, error) {
	q := `SELECT COALESCE((SELECT p.text FROM messages p WHERE p.agent_id = m.agent_id AND p.id < m.id AND p.kind = 'msg' AND p.author <> 'user'
		AND p.reply = 0 ORDER BY p.id DESC LIMIT 1), '') FROM messages m WHERE m.id = ?`
	if projectID == 0 {
		q = `SELECT COALESCE((SELECT text FROM assistant_messages WHERE id < ? AND role = 'assistant' ORDER BY id DESC LIMIT 1), '')`
	}
	var text string
	if err := s.db.QueryRow(q, id).Scan(&text); err != nil {
		return "", err
	}
	text = strings.TrimSpace(text)
	line := []rune(strings.TrimSpace(text[strings.LastIndex(text, "\n")+1:]))
	if len(line) > shortReplyAfter {
		return "…" + string(line[len(line)-shortReplyAfter:]), nil
	}
	return string(line), nil
}

// a list of strings kept in one column; "" = empty
func listText(list []string) string {
	if len(list) == 0 {
		return ""
	}
	raw, _ := json.Marshal(list) // strings always marshal
	return string(raw)
}

func textList(raw string) (list []string) {
	if raw != "" {
		_ = json.Unmarshal([]byte(raw), &list)
	}
	return list
}
