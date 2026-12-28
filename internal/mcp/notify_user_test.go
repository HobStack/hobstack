package mcp

import (
	"fmt"
	"strings"
	"testing"
)

func TestNotifyUserOnlyForRootLeads(t *testing.T) {
	has := func(c Caller) bool {
		for _, tl := range toolsFor(c) {
			if tl.Name == "notify_user" {
				return true
			}
		}
		return false
	}
	if !has(Caller{ProjectID: 1, IsRoot: true}) || !has(Caller{ProjectID: 1, IsRoot: true, TaskID: 3}) {
		t.Fatal("a root lead has no notify_user")
	}
	if has(Caller{ProjectID: 1, HasParent: true, TaskID: 3}) || has(Caller{AssistantRunID: "r"}) {
		t.Fatal("notify_user for someone who does not talk to the user as a lead")
	}
}

// A time (or cancel_waiting) goes to NotifyLater, plain words at once.
func TestNotifyUserAtATime(t *testing.T) {
	_, ts := setup(t)
	for args, want := range map[string]string{
		`{"text":"Hi"}`:                 "told: Hi",
		`{"text":"Hi","in_seconds":10}`: `later: Hi 10 "" false`,
		`{"text":"Hi","at":"17:00"}`:    `later: Hi <nil> "17:00" false`,
		`{"cancel_waiting":true}`:       `later:  <nil> "" true`,
	} {
		_, resp := rpc(t, ts, "rootchat", fmt.Sprintf(`{"jsonrpc":"2.0","id":1,"method":"tools/call","params":{"name":"notify_user","arguments":%s}}`, args))
		if got, _ := toolText(t, resp); !strings.Contains(got, want) {
			t.Errorf("%s: %s", args, got)
		}
	}
}
