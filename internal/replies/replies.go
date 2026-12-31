// Package replies: the short answers a lead or the assistant proposes at the end of a message ("publish", "commit, no push"),
// drawn as buttons under it; a press sends that text. The turn tells the agent which short messages the user writes most often,
// and after what, so the buttons say it in the user's own words.
package replies

import (
	"fmt"
	"regexp"
	"strings"
	"unicode/utf8"

	"hobstack/internal/redact"
	"hobstack/internal/store"
)

const (
	Max       = 4  // buttons under a message
	MaxLength = 60 // characters; a longer one is left out, never cut: a press would send half a sentence
)

// an unclosed one (an answer cut short) goes to the end of the text and gives no buttons
var tag = regexp.MustCompile(`(?is)\s*<replies>(.*?)(</replies>\s*|$)`)

// Take: the text without its replies line, and the replies. Always done: a session asked before goes on writing them.
func Take(text string) (string, []string) {
	found := tag.FindAllStringSubmatch(text, -1)
	if found == nil {
		return text, nil
	}
	last := found[len(found)-1]
	var out []string
	seen := map[string]bool{}
	if last[2] != "" {
		for _, r := range strings.Split(last[1], "|") {
			r = strings.Trim(strings.Join(strings.Fields(r), " "), "\"“”„`* ")
			key := strings.ToLower(r)
			if r == "" || seen[key] || utf8.RuneCountInString(r) > MaxLength || len(out) == Max {
				continue
			}
			seen[key] = true
			out = append(out, r)
		}
	}
	return strings.TrimSpace(tag.ReplaceAllString(text, "\n\n")), out
}

// Ask goes in the turn, not in the system prompt (sessions stay). habits: what the user writes most often (store.ShortReplies).
func Ask(habits []store.ShortReply) string {
	var b strings.Builder
	b.WriteString("When your final answer waits for the user's word (a yes, a choice, a next step you offer), end it with one last line " +
		"<replies>first | second</replies>: 1 to 4 messages they could send back, at most 40 characters each, in their language, as they " +
		"would write them. HobStack shows them as buttons and a press sends that text to you, as if the user had typed it: each must be clear " +
		"by itself (\"push the 3 commits\", not \"option 2\"), and one that publishes, pushes or deletes must say so. So do not write \"reply with X\" in the answer. " +
		"No such line when you wait for nothing; do not mention it.")
	if len(habits) > 0 {
		b.WriteString("\nThe user's own usual short messages; use their words when one fits, only for what it meant there:")
		for _, h := range habits {
			fmt.Fprintf(&b, "\n- %q (%d times)", redact.Line(h.Text, ""), h.Count)
			if h.After != "" {
				fmt.Fprintf(&b, ", last after: %q", redact.Line(h.After, ""))
			}
		}
	}
	return b.String()
}
