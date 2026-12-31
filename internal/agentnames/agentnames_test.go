package agentnames

import (
	"os"
	"regexp"
	"slices"
	"strings"
	"testing"
)

// the UI's list (static/js/agent-names.js) and names.txt must stay the same
func TestSameAsUIList(t *testing.T) {
	js, err := os.ReadFile("../web/static/js/agent-names.js")
	if err != nil {
		t.Fatal(err)
	}
	body := string(js)
	body = body[strings.Index(body, "AGENT_NAMES = ["):]
	body = body[:strings.Index(body, "];")]
	var ui []string
	for _, m := range regexp.MustCompile(`"((?:[^"\\]|\\.)*)"`).FindAllStringSubmatch(body, -1) {
		ui = append(ui, strings.ReplaceAll(m[1], `\"`, `"`))
	}
	if !slices.Equal(ui, All()) {
		t.Fatalf("names.txt (%d) differs from agent-names.js (%d)", len(All()), len(ui))
	}
}

var oneWord = regexp.MustCompile(`^[A-Z][a-z]{1,11}$`)

func TestPick(t *testing.T) {
	all := All()
	if len(all) < 400 {
		t.Fatalf("only %d names", len(all))
	}
	dup := map[string]bool{}
	for _, n := range all {
		// one plain word; not the user, not the assistant
		if !oneWord.MatchString(n) || n == "You" || n == "Raphael" || dup[n] {
			t.Fatalf("bad name %q", n)
		}
		dup[n] = true
	}
	got := Pick(20, []string{strings.ToUpper(all[0]), all[1]})
	if len(got) != 20 || slices.Contains(got, all[0]) || slices.Contains(got, all[1]) {
		t.Fatalf("%v", got)
	}
	seen := map[string]bool{}
	for _, n := range got {
		if seen[n] {
			t.Fatalf("duplicate %q", n)
		}
		seen[n] = true
	}
	if got := Pick(5, all); len(got) != 0 {
		t.Fatalf("all taken: %v", got)
	}
}
