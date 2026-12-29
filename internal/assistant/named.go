package assistant

import (
	"fmt"
	"slices"
	"strings"
	"unicode"
	"unicode/utf8"

	"hobstack/internal/store"
)

// named.go: the projects the user names with @ in a message, told to the run with their ids, so it does not guess which one is meant.

// namedProjects: the projects written as "@<name>" in the texts, in the list's order. The longest name wins: "@Shop Admin" is not
// also the project Shop.
func namedProjects(texts []string, projects []store.Project) []store.Project {
	byLength := slices.Clone(projects)
	slices.SortStableFunc(byLength, func(a, b store.Project) int { return len(b.Name) - len(a.Name) })
	found := map[int64]bool{}
	for _, text := range texts {
		text = strings.ToLower(text)
		for i := 0; i < len(text); i++ {
			if text[i] != '@' {
				continue
			}
			if before, _ := utf8.DecodeLastRuneInString(text[:i]); i > 0 && wordRune(before) { // an email address
				continue
			}
			for _, p := range byLength {
				rest, ok := strings.CutPrefix(text[i+1:], strings.ToLower(p.Name))
				if after, _ := utf8.DecodeRuneInString(rest); !ok || p.Name == "" || rest != "" && wordRune(after) {
					continue
				}
				found[p.ID] = true
				break
			}
		}
	}
	return slices.DeleteFunc(slices.Clone(projects), func(p store.Project) bool { return !found[p.ID] })
}

func wordRune(r rune) bool { return r == '_' || unicode.IsLetter(r) || unicode.IsDigit(r) }

// namedText: the line for the turn; "" when the messages name no project
func (m *Manager) namedText(msgs []store.AssistantMessage) (string, error) {
	var texts []string
	for _, x := range msgs {
		if x.Role == "user" && strings.Contains(x.Text, "@") {
			texts = append(texts, x.Text)
		}
	}
	if len(texts) == 0 {
		return "", nil
	}
	projects, err := m.d.DB.ListProjects()
	if err != nil {
		return "", err
	}
	var names []string
	for _, p := range namedProjects(texts, projects) {
		names = append(names, fmt.Sprintf("%s (project id %d)", p.Name, p.ID))
	}
	if len(names) == 0 {
		return "", nil
	}
	return "\n\nNamed with @ by the user: " + strings.Join(names, ", ") + ".", nil
}
