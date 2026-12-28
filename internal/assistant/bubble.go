package assistant

// bubble.go: the lines of the speech bubble beside its desktop icon, when the user wants them from the assistant (Settings →
// Assistant, "ai"). It writes them at the end of its answer, so they cost a few words, not a run; they never show in the chat.

import (
	"regexp"
	"strings"
)

const (
	maxBubbles   = 3  // when it arrives, after 10 minutes, after an hour (float.js)
	bubbleLength = 60 // characters; it is asked for fewer
)

// bubbleAsk goes at the end of a run's turn, not in the system prompt: turning it on does not start a fresh session.
const bubbleAsk = "\n\n[HobStack] After your answer, on its own last line, add <bubble>first | second | third</bubble>: three short, funny lines " +
	"for the small speech bubble beside your icon on the user's desktop. They show while the user has not read this answer: the first when it " +
	"arrives, the second after 10 minutes, the third after an hour (you may sulk a little). At most 45 characters each, in the user's language, " +
	"in your own personality, about what you just did or found. No passwords, amounts of money, or names of people or clients: others may see the " +
	"screen. HobStack takes this line out of the chat; do not mention it."

// an unclosed one (an answer cut short) goes to the end of the text
var bubbleRe = regexp.MustCompile(`(?is)\s*<bubble>(.*?)(?:</bubble>\s*|$)`)

// takeBubbles: the text without its bubble lines, and the lines. Always done: a session that was asked before goes on writing them.
func takeBubbles(text string) (string, []string) {
	found := bubbleRe.FindAllStringSubmatch(text, -1)
	if found == nil {
		return text, nil
	}
	var lines []string
	for _, line := range strings.Split(found[len(found)-1][1], "|") {
		line = redactText(strings.Join(strings.Fields(line), " "))
		if line != "" && len(lines) < maxBubbles {
			lines = append(lines, cut(line, bubbleLength))
		}
	}
	return strings.TrimSpace(bubbleRe.ReplaceAllString(text, "\n\n")), lines
}
