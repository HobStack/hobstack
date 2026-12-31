package store

import (
	"database/sql"
	"encoding/json"
	"time"
)

// What the assistant has of its own: skills and MCP servers from Library turned on for it. An item is either shared with
// the projects (borrowed) or only the assistant's (LibraryItem.AssistantOnly). Always on the newest version.

// ScopeAssistant: a sign-in that belongs to the assistant (MCPOAuthKey.ScopeID is 0).
const ScopeAssistant = "assistant"

// AssistantConn is the key of the assistant's own connection to the item.
func AssistantConn(itemID int64) MCPOAuthKey {
	return MCPOAuthKey{ItemID: itemID, Scope: ScopeAssistant}
}

// AssistantTool: a tool of an MCP server. Reads = the server says that it changes nothing (readOnlyHint).
type AssistantTool struct {
	Name        string `json:"name"`
	Description string `json:"description"`
	Reads       bool   `json:"reads"`
}

// AssistantItem: an item the assistant has or had (On).
type AssistantItem struct {
	ItemID     int64
	On         bool
	Tools      []AssistantTool // mcp: as last read from the server
	Allowed    []string        // the tools that change something and the user allowed
	ToolsError string          // why the last read failed
	CheckedAt  *time.Time
}

// AssistantLibrary: every item it has or had, by item id.
func (s *Store) AssistantLibrary() ([]AssistantItem, error) {
	rows, err := s.db.Query(`SELECT item_id, enabled, tools, allowed, tools_error, checked_at FROM assistant_library ORDER BY item_id`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []AssistantItem{}
	for rows.Next() {
		var a AssistantItem
		var tools, allowed string
		var checked sql.NullString
		if err := rows.Scan(&a.ItemID, &a.On, &tools, &allowed, &a.ToolsError, &checked); err != nil {
			return nil, err
		}
		_ = json.Unmarshal([]byte(tools), &a.Tools)
		a.Allowed, a.CheckedAt = parseList(allowed), timePtr(checked)
		out = append(out, a)
	}
	return out, rows.Err()
}

// SetAssistantItem turns an item on or off for the assistant; what was allowed stays saved.
func (s *Store) SetAssistantItem(itemID int64, on bool) error {
	_, err := s.db.Exec(`INSERT INTO assistant_library (item_id, enabled) VALUES (?, ?)
		ON CONFLICT (item_id) DO UPDATE SET enabled = excluded.enabled`, itemID, on)
	return err
}

// SetAssistantTools saves what a server offers. errText != "" = it could not be read: the tools known before stay.
func (s *Store) SetAssistantTools(itemID int64, tools []AssistantTool, errText string) error {
	if errText != "" {
		return mustAffect(s.db.Exec(`UPDATE assistant_library SET tools_error = ?, checked_at = ? WHERE item_id = ?`, errText, now(), itemID))
	}
	if tools == nil {
		tools = []AssistantTool{}
	}
	b, err := json.Marshal(tools)
	if err != nil {
		return err
	}
	return mustAffect(s.db.Exec(`UPDATE assistant_library SET tools = ?, tools_error = '', checked_at = ? WHERE item_id = ?`, string(b), now(), itemID))
}

// SetAssistantAllowed replaces the list of changing tools it may use.
func (s *Store) SetAssistantAllowed(itemID int64, names []string) error {
	return mustAffect(s.db.Exec(`UPDATE assistant_library SET allowed = ? WHERE item_id = ?`, jsonList(names), itemID))
}

// SetAssistantOnly makes an item the assistant's own: it disappears from the lists the projects choose from.
func (s *Store) SetAssistantOnly(itemID int64) error {
	return mustAffect(s.db.Exec(`UPDATE library_items SET assistant_only = 1 WHERE id = ?`, itemID))
}

// AssistantOwnItems: the items that are only the assistant's, by name.
func (s *Store) AssistantOwnItems() ([]LibraryItem, error) {
	rows, err := s.db.Query(`SELECT ` + libraryItemCols + ` FROM library_items WHERE assistant_only = 1 AND status = 'published'
		ORDER BY name COLLATE NOCASE, id`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []LibraryItem{}
	for rows.Next() {
		it, err := scanLibraryItem(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, it)
	}
	return out, rows.Err()
}

// SetAssistantSecret saves its own value of a key; "" deletes it (the global one is used again).
func (s *Store) SetAssistantSecret(itemID int64, name, value string) error {
	if value == "" {
		_, err := s.db.Exec(`DELETE FROM assistant_library_secrets WHERE item_id = ? AND name = ?`, itemID, name)
		return err
	}
	_, err := s.db.Exec(`INSERT INTO assistant_library_secrets (item_id, name, value) VALUES (?, ?, ?)
		ON CONFLICT (item_id, name) DO UPDATE SET value = excluded.value`, itemID, name, value)
	return err
}

// AssistantSecrets: its own values.
func (s *Store) AssistantSecrets(itemID int64) (map[string]string, error) {
	rows, err := s.db.Query(`SELECT name, value FROM assistant_library_secrets WHERE item_id = ?`, itemID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[string]string{}
	for rows.Next() {
		var k, v string
		if err := rows.Scan(&k, &v); err != nil {
			return nil, err
		}
		out[k] = v
	}
	return out, rows.Err()
}

// EffectiveAssistantSecrets: the item's global keys, overridden by the assistant's own.
func (s *Store) EffectiveAssistantSecrets(itemID int64) (map[string]string, error) {
	out, err := s.DefaultSecrets(itemID)
	if err != nil {
		return nil, err
	}
	own, err := s.AssistantSecrets(itemID)
	if err != nil {
		return nil, err
	}
	for k, v := range own {
		out[k] = v
	}
	return out, nil
}

// EffectiveAssistantOAuth: the sign-in the assistant uses for a server: its own, else its Claude account's; not
// connected = its own key.
func (s *Store) EffectiveAssistantOAuth(itemID, accountID int64) (MCPOAuthKey, bool, error) {
	own := AssistantConn(itemID)
	if ok, err := s.MCPOAuthConnected(own); err != nil || ok {
		return own, ok, err
	}
	acc := AccountConn(itemID, accountID)
	if ok, err := s.MCPOAuthConnected(acc); err != nil || ok {
		return acc, ok, err
	}
	return own, false, nil
}
