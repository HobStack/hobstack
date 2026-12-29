package store

import (
	"reflect"
	"testing"
)

func TestAssistantLibrary(t *testing.T) {
	s := newStore(t)
	shared := LibraryItem{Kind: KindMCP, Name: "gitea", Status: ItemPublished, Transport: "local", Command: "gitea-mcp", Secrets: []string{"TOKEN", "HOST"}}
	own := LibraryItem{Kind: KindSkill, Name: "notes", Status: ItemPublished}
	for _, it := range []*LibraryItem{&shared, &own} {
		if err := s.AddLibraryItem(it); err != nil {
			t.Fatal(err)
		}
	}
	if err := s.SetAssistantOnly(own.ID); err != nil {
		t.Fatal(err)
	}
	// its own item is not in the lists the projects choose from
	items, _ := s.ListLibraryItems("")
	if len(items) != 1 || items[0].ID != shared.ID {
		t.Errorf("library = %+v", items)
	}
	if got, _ := s.GetLibraryItem(own.ID); !got.AssistantOnly {
		t.Error("not marked as its own")
	}
	if got, _ := s.AssistantOwnItems(); len(got) != 1 || got[0].ID != own.ID {
		t.Errorf("own = %+v", got)
	}

	if err := s.SetAssistantItem(shared.ID, true); err != nil {
		t.Fatal(err)
	}
	tools := []AssistantTool{{Name: "list_repos", Description: "Lists", Reads: true}, {Name: "create_issue"}}
	if err := s.SetAssistantTools(shared.ID, tools, ""); err != nil {
		t.Fatal(err)
	}
	if err := s.SetAssistantAllowed(shared.ID, []string{"create_issue"}); err != nil {
		t.Fatal(err)
	}
	rows, err := s.AssistantLibrary()
	if err != nil || len(rows) != 1 || !rows[0].On || !reflect.DeepEqual(rows[0].Tools, tools) || !reflect.DeepEqual(rows[0].Allowed, []string{"create_issue"}) || rows[0].CheckedAt == nil {
		t.Fatalf("%+v %v", rows, err)
	}
	// a failed look keeps the tools known before, with the error
	if err := s.SetAssistantTools(shared.ID, nil, "no answer"); err != nil {
		t.Fatal(err)
	}
	// off keeps what was allowed
	_ = s.SetAssistantItem(shared.ID, false)
	rows, _ = s.AssistantLibrary()
	if rows[0].On || len(rows[0].Tools) != 2 || rows[0].ToolsError != "no answer" || len(rows[0].Allowed) != 1 {
		t.Errorf("%+v", rows[0])
	}

	// its own key wins over the global one, "" = back to it
	_ = s.SetDefaultSecret(shared.ID, "TOKEN", "global")
	_ = s.SetDefaultSecret(shared.ID, "HOST", "h")
	_ = s.SetAssistantSecret(shared.ID, "TOKEN", "mine")
	if got, _ := s.EffectiveAssistantSecrets(shared.ID); !reflect.DeepEqual(got, map[string]string{"TOKEN": "mine", "HOST": "h"}) {
		t.Errorf("%v", got)
	}
	_ = s.SetAssistantSecret(shared.ID, "TOKEN", "")
	if got, _ := s.EffectiveAssistantSecrets(shared.ID); got["TOKEN"] != "global" {
		t.Errorf("%v", got)
	}
}

func TestAssistantSignIn(t *testing.T) {
	s := newStore(t)
	it := LibraryItem{Kind: KindMCP, Name: "atlassian", Status: ItemPublished, Transport: "remote", URL: "https://x/mcp"}
	if err := s.AddLibraryItem(&it); err != nil {
		t.Fatal(err)
	}
	k, on, err := s.EffectiveAssistantOAuth(it.ID, 0)
	if err != nil || on || k != AssistantConn(it.ID) {
		t.Fatalf("%+v %v %v", k, on, err)
	}
	// its Claude account's sign-in serves it too
	_ = s.SaveMCPOAuth(MCPOAuth{ItemID: it.ID, Scope: ScopeAccount, AccessToken: "a"})
	if k, on, _ = s.EffectiveAssistantOAuth(it.ID, 0); !on || k != AccountConn(it.ID, 0) {
		t.Errorf("%+v %v", k, on)
	}
	if err := s.SaveMCPOAuth(MCPOAuth{ItemID: it.ID, Scope: ScopeAssistant, AccessToken: "b"}); err != nil {
		t.Fatal(err)
	}
	if k, on, _ = s.EffectiveAssistantOAuth(it.ID, 0); !on || k != AssistantConn(it.ID) {
		t.Errorf("%+v %v", k, on)
	}
	// it is nobody else's
	if got, _ := s.MCPOAuthUsers(AssistantConn(it.ID)); len(got) != 0 {
		t.Errorf("users = %v", got)
	}
}
