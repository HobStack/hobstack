package team

import (
	"slices"
	"strings"
	"testing"

	"hobstack/internal/runner"
	"hobstack/internal/store"
)

// the lead's last line becomes buttons; it is asked for with the user's own words, and a member is never asked
func TestQuickAnswers(t *testing.T) {
	f := setup(t)
	f.tm.UserMessage(f.lead.ID, "fa push", nil)
	mustReconcile(t, f)
	f.fs.finish(f.fs.last(t, f.lead).ID, runner.Outcome{Status: store.RunDone, Result: "Pushed.\nThe site is next.\n\n<replies>publică | lasă pe mai târziu</replies>"})
	msgs, err := f.st.ListMessages(f.lead.ID)
	if err != nil {
		t.Fatal(err)
	}
	last := msgs[len(msgs)-1]
	if last.Text != "Pushed.\nThe site is next." || !slices.Equal(last.Choices, []string{"publică", "lasă pe mai târziu"}) {
		t.Fatalf("%q %q", last.Text, last.Choices)
	}
	f.tm.UserMessage(f.lead.ID, "fă push", nil)
	f.task(t, "A", f.rook, store.StatusQueued)
	mustReconcile(t, f)
	if got := f.fs.last(t, f.lead).Prompt; !strings.Contains(got, `- "fă push" (2 times), last after: "The site is next."`) {
		t.Fatalf("the user's words: %s", got)
	}
	if got := f.fs.last(t, f.rook).Prompt; strings.Contains(got, "<replies>") {
		t.Fatal("a member's answer goes to its lead")
	}
}
