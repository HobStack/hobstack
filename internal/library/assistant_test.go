package library

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"
	"time"

	"hobstack/internal/store"
)

func projectHash(t *testing.T, lib *Lib, pid int64) (string, error) {
	t.Helper()
	return lib.inputsHash(owner{installs: mustInstalls(t, lib.St, pid),
		secrets: func(id int64) (map[string]string, error) { return lib.St.EffectiveSecrets(pid, id) }})
}

// publishMCP: a published server, turned on for the assistant.
func publishMCP(t *testing.T, lib *Lib, it store.LibraryItem) store.LibraryItem {
	t.Helper()
	it.Kind, it.Description, it.Status = store.KindMCP, "d", store.ItemProposed
	if err := lib.St.AddLibraryItem(&it); err != nil {
		t.Fatal(err)
	}
	dir, err := lib.NewStaging()
	if err != nil {
		t.Fatal(err)
	}
	if _, err := lib.AdoptStaged(dir, it.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := lib.PublishSkipTest(it.ID, ""); err != nil {
		t.Fatal(err)
	}
	if err := lib.St.SetAssistantItem(it.ID, true); err != nil {
		t.Fatal(err)
	}
	return it
}

func helperMCP(name string) store.LibraryItem {
	return store.LibraryItem{Name: name, Transport: "local", Command: os.Args[0], Args: []string{"-test.run=TestHelperMCP"}, Secrets: []string{"HOBSTACK_HELPER_MCP"}}
}

func TestBuildAssistantTools(t *testing.T) {
	st, lib, _ := newEnv(t)
	it := publishMCP(t, lib, helperMCP("fleet"))

	b, err := lib.BuildAssistant(0)
	if err != nil || len(b.MCPServers) != 0 || !strings.Contains(strings.Join(b.TurnLines, "\n"), "HOBSTACK_HELPER_MCP") {
		t.Fatalf("without its key: %+v %v", b, err)
	}
	_ = st.SetAssistantSecret(it.ID, "HOBSTACK_HELPER_MCP", "1")
	if b, _ = lib.BuildAssistant(0); len(b.MCPServers) != 0 {
		t.Fatal("a server whose tools are not known is on")
	}
	if err := lib.ReadAssistantTools(it.ID, 0); err != nil {
		t.Fatal(err)
	}
	b, _ = lib.BuildAssistant(0)
	if b.MCPServers["fleet"] == nil || !slices.Equal(b.Reads, []string{"mcp__fleet__list_vehicles"}) || len(b.Changes) != 0 ||
		!slices.Equal(b.Blocked, []string{"mcp__fleet__get_vehicle"}) || b.Allow != nil {
		t.Fatalf("%+v", b)
	}
	_ = st.SetAssistantAllowed(it.ID, []string{"get_vehicle"})
	if b, _ = lib.BuildAssistant(0); !slices.Equal(b.Changes, []string{"mcp__fleet__get_vehicle"}) || len(b.Blocked) != 0 {
		t.Fatalf("%+v", b)
	}
	_ = st.SetAssistantItem(it.ID, false)
	if b, _ = lib.BuildAssistant(0); len(b.MCPServers) != 0 || len(b.Reads) != 0 {
		t.Fatalf("turned off: %+v", b)
	}
	// a project does not get what the assistant has
	p := project(t, st)
	if pb, _ := lib.Build(p.ID); len(pb.MCPServers) != 0 {
		t.Fatalf("project: %+v", pb)
	}
}

// Jira only ever reads, whatever was allowed.
func TestAssistantJiraReadsOnly(t *testing.T) {
	for _, it := range []store.LibraryItem{{Name: "atlassian-mcp-server"}, {Name: "x", URL: "https://mcp.atlassian.com/v2/mcp"}, {Name: "x", Command: "npx", Args: []string{"-y", "mcp-JIRA"}}} {
		if !AlwaysReadOnly(it) {
			t.Errorf("%+v", it)
		}
		it.Name = "jira"
		var b AssistantBuild
		b.sortTools(it, store.AssistantItem{Tools: []store.AssistantTool{{Name: "get", Reads: true}, {Name: "edit"}}, Allowed: []string{"edit"}})
		if !slices.Equal(b.Blocked, []string{"mcp__jira__edit"}) || len(b.Changes) != 0 || len(b.Reads) != 1 {
			t.Errorf("%+v", b)
		}
	}
	if AlwaysReadOnly(store.LibraryItem{Name: "gitea"}) {
		t.Error("gitea")
	}
	// names that Claude Code cannot tell apart: the stricter one holds
	var b AssistantBuild
	b.sortTools(store.LibraryItem{Name: "s"}, store.AssistantItem{Tools: []store.AssistantTool{{Name: "a.b", Reads: true}, {Name: "a_b"}}})
	if len(b.Reads) != 0 || !slices.Equal(b.Blocked, []string{"mcp__s__a_b"}) {
		t.Errorf("%+v", b)
	}
}

func TestBuildAssistantSkill(t *testing.T) {
	st, lib, _ := newEnv(t)
	it := publishedSkill(t, st, lib, "notes")
	if b, _ := lib.BuildAssistant(0); b.PluginDir != "" {
		t.Fatal("it has a skill nobody turned on")
	}
	_ = st.SetAssistantItem(it.ID, true)
	b, err := lib.BuildAssistant(0)
	if err != nil || len(b.Skills) != 1 || !dirExists(filepath.Join(b.PluginDir, "skills", "notes")) {
		t.Fatalf("%+v %v", b, err)
	}
}

func TestRefreshAssistantTools(t *testing.T) {
	st, lib, _ := newEnv(t)
	it := publishMCP(t, lib, helperMCP("fleet"))
	_ = st.SetAssistantSecret(it.ID, "HOBSTACK_HELPER_MCP", "1")
	lib.RefreshAssistantTools(0, time.Now())
	rows, _ := st.AssistantLibrary()
	if len(rows[0].Tools) != 2 {
		t.Fatalf("%+v", rows)
	}
	_ = st.SetAssistantTools(it.ID, nil, "") // read a moment ago: not again
	lib.RefreshAssistantTools(0, time.Now())
	if rows, _ = st.AssistantLibrary(); len(rows[0].Tools) != 0 {
		t.Error("read again too early")
	}
	lib.RefreshAssistantTools(0, time.Now().Add(25*time.Hour))
	if rows, _ = st.AssistantLibrary(); len(rows[0].Tools) != 2 {
		t.Error("not read after a day")
	}
}

func TestListRemoteTools(t *testing.T) {
	for _, stream := range []bool{false, true} {
		var methods []string
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			var m struct {
				ID     int    `json:"id"`
				Method string `json:"method"`
				Params struct{ Cursor string }
			}
			_ = json.NewDecoder(r.Body).Decode(&m)
			methods = append(methods, m.Method+m.Params.Cursor)
			if r.Header.Get("X-Key") != "k" || m.Method != "initialize" && r.Header.Get("Mcp-Session-Id") != "s1" {
				w.WriteHeader(http.StatusUnauthorized)
				return
			}
			w.Header().Set("Mcp-Session-Id", "s1")
			if m.ID == 0 {
				w.WriteHeader(http.StatusAccepted)
				return
			}
			result := `{}`
			if m.Method == "tools/list" {
				result = `{"tools":[{"name":"get","annotations":{"readOnlyHint":true}}],"nextCursor":"2"}`
				if m.Params.Cursor == "2" {
					result = `{"tools":[{"name":"edit"}]}`
				}
			}
			answer := fmt.Sprintf(`{"jsonrpc":"2.0","id":%d,"result":%s}`, m.ID, result)
			if stream {
				w.Header().Set("Content-Type", "text/event-stream")
				fmt.Fprintf(w, "event: message\ndata: {\"jsonrpc\":\"2.0\",\"method\":\"notifications/x\"}\n\ndata: %s\n\n", answer)
				return
			}
			w.Header().Set("Content-Type", "application/json")
			fmt.Fprint(w, answer)
		}))
		got, err := listRemoteTools(context.Background(), srv.URL, map[string]string{"X-Key": "k"})
		if err != nil || !reflect.DeepEqual(got, []store.AssistantTool{{Name: "get", Reads: true}, {Name: "edit"}}) {
			t.Errorf("stream %v: %+v %v", stream, got, err)
		}
		if want := []string{"initialize", "notifications/initialized", "tools/list", "tools/list2"}; !slices.Equal(methods, want) {
			t.Errorf("%v", methods)
		}
		if _, err := listRemoteTools(context.Background(), srv.URL, nil); err == nil || !strings.Contains(err.Error(), "sign-in") {
			t.Errorf("without the key: %v", err)
		}
		srv.Close()
		if _, err := listRemoteTools(context.Background(), srv.URL+"/secret-path", nil); err == nil || strings.Contains(err.Error(), "secret-path") {
			t.Errorf("closed: %v", err)
		}
	}
}

// The keys are not sent to another address.
func TestListRemoteToolsRedirect(t *testing.T) {
	called := false
	other := httptest.NewServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) { called = true }))
	defer other.Close()
	srv := httptest.NewServer(http.RedirectHandler(other.URL, http.StatusTemporaryRedirect))
	defer srv.Close()
	if _, err := listRemoteTools(context.Background(), srv.URL, map[string]string{"X-Key": "k"}); err == nil || called {
		t.Errorf("%v %v", err, called)
	}
}
