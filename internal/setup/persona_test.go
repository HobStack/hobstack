package setup

import (
	"strings"
	"testing"
)

func TestChatTurnSpeaksAsTheAssistant(t *testing.T) {
	plain, err := chatTurn(Proposal{Name: "Shop"}, "add a tester", "", "")
	if err != nil || !strings.Contains(plain, "you are Raphael, HobStack's assistant") || strings.Contains(plain, "<persona>") || !strings.Contains(plain, "User: add a tester") {
		t.Fatalf("%v\n%s", err, plain)
	}
	named, _ := chatTurn(Proposal{Name: "Shop"}, "add a tester", "Luna", "Dry humor.")
	if !strings.Contains(named, "you are Luna,") || !strings.Contains(named, "<persona>\nDry humor.\n</persona>") || strings.Contains(named, "Raphael") {
		t.Fatal(named)
	}
}
