package mcp

import "testing"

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
