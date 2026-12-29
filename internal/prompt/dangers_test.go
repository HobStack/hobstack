package prompt

import (
	"strings"
	"testing"

	"hobstack/internal/store"
)

func TestDangerTurn(t *testing.T) {
	list := append([]store.Danger{{Key: "own-1", Text: "Sends emails to customers", Mode: store.CmdAsk}}, store.Dangers...)
	got := DangerTurn(list, []string{"rm -rf"}, []string{"dropdb shop"}, true)
	for _, want := range []string{"- own-1: Sends emails to customers", "Blocked here:\n- admin: Runs as administrator", "mcp__team__ask_permission",
		"always allows these commands here: rm -rf", "exactly as written:\n- dropdb shop"} {
		if !strings.Contains(got, want) {
			t.Errorf("missing %q in\n%s", want, got)
		}
	}
	if chat := DangerTurn(list, nil, nil, false); !strings.Contains(chat, "What is blocked you do not run") {
		t.Error(chat)
	}
	if got := DangerTurn([]store.Danger{{Key: "files", Mode: store.CmdAllow}}, nil, nil, true); got != "" {
		t.Error(got)
	}
}

func TestCheckDangers(t *testing.T) {
	ok, err := CheckDangers([]store.Danger{{Key: "files", Text: "x", Mode: "block"}, {Text: "  Sends   emails ", Mode: "ask"}, {Key: "own-gone", Mode: "ask"}}, store.Dangers)
	if err != nil || len(ok) != 2 || ok[0].Text != "" || ok[1].Text != "Sends emails" {
		t.Fatalf("%+v %v", ok, err)
	}
	_, err = CheckDangers([]store.Danger{{Text: "abc", Mode: "ask"}, {Text: "Runs as administrator", Mode: "ask"}, {Key: "nope", Text: "Something else", Mode: "maybe"}}, store.Dangers)
	for _, want := range []string{"5 to 160", "already in the list", "not a known", "allow, ask or block"} {
		if err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("missing %q in %v", want, err)
		}
	}
}
