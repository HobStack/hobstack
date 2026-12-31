package replies

import (
	"slices"
	"strings"
	"testing"

	"hobstack/internal/store"
)

func TestTake(t *testing.T) {
	for _, c := range []struct {
		in, text string
		want     []string
	}{
		{"All done.", "All done.", nil},
		{"Ready.\n\n<replies>publică | „comite, fără push” | Publică</replies>", "Ready.", []string{"publică", "comite, fără push"}},
		{"Ready.\n<replies>a | b | c | d | e</replies>\n<bubble>x</bubble>", "Ready.\n\n<bubble>x</bubble>", []string{"a", "b", "c", "d"}},
		{"Ready. <replies>push the", "Ready.", nil}, // cut short: half an answer is no button
		{"Ready.\n<replies>" + strings.Repeat("x", 61) + " | ok</replies>", "Ready.", []string{"ok"}},
		{"<replies> | </replies>", "", nil},
	} {
		if text, got := Take(c.in); text != c.text || !slices.Equal(got, c.want) {
			t.Errorf("%q -> %q %q", c.in, text, got)
		}
	}
}

func TestAsk(t *testing.T) {
	if got := Ask(nil); !strings.Contains(got, "<replies>") || strings.Contains(got, "usual") {
		t.Error(got)
	}
	got := Ask([]store.ShortReply{{Text: "commit && push", Count: 4, After: "Shall I commit?"}, {Text: "da", Count: 7}})
	if !strings.Contains(got, `- "commit && push" (4 times), last after: "Shall I commit?"`) || !strings.HasSuffix(got, `- "da" (7 times)`) {
		t.Error(got)
	}
}
