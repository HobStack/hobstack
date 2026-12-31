package assistant

import (
	"reflect"
	"strings"
	"testing"

	"hobstack/internal/appprefs"
	"hobstack/internal/runner"
)

func TestTakeBubbles(t *testing.T) {
	for _, c := range []struct {
		name, in, text string
		lines          []string
	}{
		{"none", "All done.", "All done.", nil},
		{"three", "All done.\n\n<bubble>Squashed it | Hello? |  Fine.\n</bubble>", "All done.", []string{"Squashed it", "Hello?", "Fine."}},
		{"too many, empty ones", "Ok\n<bubble>a||b|c|d</bubble>", "Ok", []string{"a", "b", "c"}},
		{"cut short", "Ok\n<bubble>a | b", "Ok", []string{"a", "b"}},
		{"in the middle", "One\n<bubble>a</bubble>\nTwo", "One\n\nTwo", []string{"a"}},
	} {
		text, lines := takeBubbles(c.in)
		if text != c.text || !reflect.DeepEqual(lines, c.lines) {
			t.Errorf("%s: %q %q", c.name, text, lines)
		}
	}
	if _, lines := takeBubbles("x <bubble>" + strings.Repeat("é", 200) + "</bubble>"); len([]rune(lines[0])) > bubbleLength+1 {
		t.Errorf("long line kept: %d", len([]rune(lines[0])))
	}
}

// the lines are asked for only when the user wants them, never reach the chat, and wait with the unread answer
func TestBubblesFromTheAnswer(t *testing.T) {
	e := newEnv(t)
	e.m.Send("hi", Page{})
	if strings.Contains(e.f.specs[0].Prompt, "<bubble>") {
		t.Error("asked for bubbles nobody wants")
	}
	e.f.finish(0, runner.Outcome{Status: "done", Result: "Hello", SessionID: "s"})
	if n := e.m.Status().Nudge; n == nil || n.Lines != nil {
		t.Errorf("nudge without lines: %+v", n)
	}
	e.prefs.Bubble = appprefs.BubbleAI
	e.m.Send("again", Page{})
	if !strings.HasSuffix(e.f.specs[1].Prompt, bubbleAsk) {
		t.Errorf("the turn does not ask: %q", e.f.specs[1].Prompt)
	}
	e.f.finish(1, runner.Outcome{Status: "done", Result: "Fixed it.\n<bubble>Squashed | Hello? | Fine.</bubble>", SessionID: "s"})
	msgs := e.messages(t)
	if last := msgs[len(msgs)-1]; last.Text != "Fixed it." {
		t.Errorf("chat: %q", last.Text)
	}
	if n := e.m.Status().Nudge; n == nil || len(n.Lines) != 3 || n.Lines[0] != "Squashed" || n.Bad {
		t.Errorf("nudge: %+v", n)
	}
	e.m.Seen()
	if s := e.m.Status(); s.Unread || s.Nudge != nil {
		t.Errorf("seen: %+v", s)
	}
}

// quick answers: asked for in every answer, saved apart from the text, beside the bubble's lines
func TestQuickAnswers(t *testing.T) {
	e := newEnv(t)
	e.m.Send("hi", Page{})
	if !strings.Contains(e.f.specs[0].Prompt, "<replies>") {
		t.Error("not asked for")
	}
	e.f.finish(0, runner.Outcome{Status: "done", Result: "Ready.\n<replies>push it | wait</replies>\n<bubble>Psst</bubble>", SessionID: "s"})
	msgs := e.messages(t)
	if last := msgs[len(msgs)-1]; last.Text != "Ready." || strings.Join(last.Choices, "|") != "push it|wait" {
		t.Errorf("%q %q", last.Text, last.Choices)
	}
}
