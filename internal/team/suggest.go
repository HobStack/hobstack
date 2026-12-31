package team

import (
	"errors"

	"hobstack/internal/mcp"
)

// SetSuggest connects a lead's suggest_idea to the assistant, which shows it to the user (assistant.SuggestFrom).
func (t *Team) SetSuggest(f func(projectID int64, agent string, args map[string]any) (string, error)) {
	t.suggest = f
}

// SuggestIdea (MCP suggest_idea, root leads): something that would save the user work.
func (t *Team) SuggestIdea(c mcp.Caller, args map[string]any) (string, error) {
	if !c.IsRoot {
		return "", errors.New("only a lead that talks to the user can suggest things; tell your lead")
	}
	if t.suggest == nil {
		return "", errors.New("suggestions are not available")
	}
	a, err := t.st.GetAgent(c.AgentID)
	if err != nil {
		return "", err
	}
	return t.suggest(c.ProjectID, a.Name, args)
}
