package web

import (
	"bufio"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"hobstack/internal/mcpconfig"
	"hobstack/internal/store"
)

// TestHelperMCPWeb is a minimal MCP server (the same as in the internal/library tests): the test restarts itself as a process.
func TestHelperMCPWeb(t *testing.T) {
	if os.Getenv("HOBSTACK_HELPER_MCP") != "1" {
		return
	}
	sc := bufio.NewScanner(os.Stdin)
	for sc.Scan() {
		var m struct {
			ID     any    `json:"id"`
			Method string `json:"method"`
		}
		json.Unmarshal(sc.Bytes(), &m)
		if m.ID == nil {
			continue
		}
		var r any = map[string]any{}
		switch m.Method {
		case "initialize":
			r = map[string]any{"protocolVersion": "2025-06-18", "capabilities": map[string]any{"tools": map[string]any{}}, "serverInfo": map[string]any{"name": "t", "version": "1"}}
		case "tools/list":
			tok := os.Getenv("VEH_TOKEN")
			if os.Getenv("HOBSTACK_HELPER_FAIL") == "1" { // error that repeats the secret's value
				out, _ := json.Marshal(map[string]any{"jsonrpc": "2.0", "id": m.ID, "error": map[string]any{"code": 1, "message": "rejected token " + tok}})
				fmt.Println(string(out))
				continue
			}
			tools := []any{map[string]any{"name": "list_vehicles"}, map[string]any{"name": "get_vehicle"}}
			if tok == "tok-123" { // the secret given at install reaches the probe's environment
				tools = append(tools, map[string]any{"name": "token_ok"})
			}
			r = map[string]any{"tools": tools}
		}
		out, _ := json.Marshal(map[string]any{"jsonrpc": "2.0", "id": m.ID, "result": r})
		fmt.Println(string(out))
	}
	os.Exit(0)
}

// helperArgs: `env HOBSTACK_HELPER_MCP=1 <test binary> -test.run=...` starts the test server (the probe has a cleaned environment).
func helperArgs(extra ...string) []string {
	return append(append([]string{"HOBSTACK_HELPER_MCP=1"}, extra...), os.Args[0], "-test.run=^TestHelperMCPWeb$")
}

func TestRecommendedMCP(t *testing.T) {
	e := setupLib(t)
	it := addMCPItem(t, e.st, "my-notion", "https://mcp.notion.com/mcp")
	_, _, raw := e.get(t, "/api/library/recommended-mcp")
	var out struct{ Servers []recommendedMCP }
	if err := json.Unmarshal(raw, &out); err != nil || len(out.Servers) != len(recommendedServers) {
		t.Fatalf("%v %s", err, raw)
	}
	for _, sv := range out.Servers {
		if sv.InLibrary != (sv.URL == it.URL) {
			t.Errorf("%s: in library = %v", sv.Name, sv.InLibrary)
		}
		if _, err := staticFS.ReadFile("static/mcp-icons/" + sv.Name + ".svg"); err != nil {
			t.Error(err)
		}
		// each one passes the checks of Install
		code, raw := e.do(t, "POST", "/api/library/install-mcp", map[string]any{"name": sv.Name + "-x", "description": sv.Description,
			"kind": sv.Kind, "command": sv.Command, "args": sv.Args, "url": strings.Replace(sv.URL, "https://", "https://127.0.0.1:1/", 1), "skipTest": true})
		if code != http.StatusCreated {
			t.Errorf("%s: %d %s", sv.Name, code, raw)
		}
	}
}

func TestLocalMCPNoValues(t *testing.T) {
	e := setupLib(t)
	home := t.TempDir()
	e.srv.home = func() (string, error) { return home, nil }
	cfg := `{"mcpServers": {
		"vehicles": {"command": "npx", "args": ["-y", "vehicles-mcp"], "env": {"VEH_TOKEN": "sup3r-s3cret-value"}},
		"remote-one": {"type": "http", "url": "https://example.com/mcp"},
		"old-one": {"command": "uvx", "args": ["old-mcp"]}
	}}`
	if err := os.WriteFile(filepath.Join(home, ".claude.json"), []byte(cfg), 0o600); err != nil {
		t.Fatal(err)
	}
	it := store.LibraryItem{Kind: store.KindMCP, Name: "vehicles-x", Description: "d", Status: store.ItemPublished,
		MadeBy: "You", Transport: "local", Command: "npx", Args: []string{"-y", "vehicles-mcp"}}
	if err := e.st.AddLibraryItem(&it); err != nil {
		t.Fatal(err)
	}
	// a declined item (hidden from Library) has the name taken: still "In library", like 409 at Install
	old := store.LibraryItem{Kind: store.KindMCP, Name: "old-one", Description: "d", Status: store.ItemDeclined,
		MadeBy: "You", Transport: "local", Command: "other"}
	if err := e.st.AddLibraryItem(&old); err != nil {
		t.Fatal(err)
	}
	code, _, raw := e.get(t, "/api/library/local-mcp")
	if code != http.StatusOK {
		t.Fatalf("%d %s", code, raw)
	}
	if strings.Contains(string(raw), "sup3r-s3cret-value") {
		t.Fatalf("the secret value leaked: %s", raw)
	}
	var out struct {
		Servers []struct {
			mcpconfig.LocalServer
			InLibrary bool `json:"inLibrary"`
		} `json:"servers"`
	}
	json.Unmarshal(raw, &out)
	if len(out.Servers) != 3 {
		t.Fatalf("%s", raw)
	}
	for _, s := range out.Servers {
		switch s.Name {
		case "vehicles":
			if !s.InLibrary || len(s.Env) != 1 || s.Env[0].Name != "VEH_TOKEN" {
				t.Fatalf("vehicles: %+v", s)
			}
		case "remote-one":
			if s.InLibrary {
				t.Fatalf("remote-one is not in the library")
			}
		case "old-one":
			if !s.InLibrary {
				t.Fatalf("old-one (declined) should be inLibrary")
			}
		}
	}
}

func installBody(name string, args []string) map[string]any {
	return map[string]any{"name": name, "description": "Vehicles", "kind": "local", "command": "env", "args": args,
		"secrets": []string{"VEH_TOKEN"}}
}

func TestInstallMCPProbed(t *testing.T) {
	e := setupLib(t)
	code, raw := e.do(t, "POST", "/api/library/install-mcp", installBody("vehicles", helperArgs()))
	if code != http.StatusCreated {
		t.Fatalf("%d %s", code, raw)
	}
	it, err := e.st.FindLibraryItem(store.KindMCP, "vehicles")
	if err != nil {
		t.Fatal(err)
	}
	if it.Status != store.ItemPublished || it.MadeBy != "You" || it.Transport != "local" ||
		strings.Join(it.ToolNames, ",") != "list_vehicles,get_vehicle" || strings.Join(it.Secrets, ",") != "VEH_TOKEN" {
		t.Fatalf("%+v", it)
	}
	if vs, _ := e.st.ListLibraryVersions(it.ID); len(vs) != 1 {
		t.Fatalf("versions: %v", vs)
	}
	// same name: 409
	code, raw = e.do(t, "POST", "/api/library/install-mcp", installBody("vehicles", helperArgs()))
	if code != http.StatusConflict {
		t.Fatalf("%d %s", code, raw)
	}
}

func TestInstallMCPProbeFails(t *testing.T) {
	e := setupLib(t)
	body := installBody("broken", []string{"false"})
	code, raw := e.do(t, "POST", "/api/library/install-mcp", body)
	if code != http.StatusUnprocessableEntity {
		t.Fatalf("%d %s", code, raw)
	}
	var out struct {
		Error      string `json:"error"`
		TestFailed bool   `json:"testFailed"`
	}
	json.Unmarshal(raw, &out)
	if !out.TestFailed || out.Error == "" {
		t.Fatalf("%s", raw)
	}
	if _, err := e.st.FindLibraryItem(store.KindMCP, "broken"); err == nil {
		t.Fatal("the item should not have been created")
	}
	// Install without test
	body["skipTest"] = true
	code, raw = e.do(t, "POST", "/api/library/install-mcp", body)
	if code != http.StatusCreated {
		t.Fatalf("%d %s", code, raw)
	}
	it, err := e.st.FindLibraryItem(store.KindMCP, "broken")
	if err != nil || it.Status != store.ItemPublished || len(it.ToolNames) != 0 {
		t.Fatalf("%+v %v", it, err)
	}
}

func TestInstallMCPInProject(t *testing.T) {
	e := setupLib(t)
	p := e.project(t)
	body := installBody("vehicles", helperArgs())
	body["projectId"] = p.ID
	code, raw := e.do(t, "POST", "/api/library/install-mcp", body)
	if code != http.StatusCreated {
		t.Fatalf("%d %s", code, raw)
	}
	it, _ := e.st.FindLibraryItem(store.KindMCP, "vehicles")
	ins, err := e.st.ListInstalls(p.ID)
	if err != nil || len(ins) != 1 || ins[0].ItemID != it.ID || !ins[0].Enabled {
		t.Fatalf("%+v %v", ins, err)
	}
	// nonexistent project: nothing created
	body = installBody("other", helperArgs())
	body["projectId"] = 99999
	code, _ = e.do(t, "POST", "/api/library/install-mcp", body)
	if code != http.StatusNotFound {
		t.Fatalf("nonexistent project: %d", code)
	}
	if _, err := e.st.FindLibraryItem(store.KindMCP, "other"); err == nil {
		t.Fatal("created on a nonexistent project")
	}
}

func TestInstallMCPRemoteNoProbe(t *testing.T) {
	e := setupLib(t)
	code, raw := e.do(t, "POST", "/api/library/install-mcp", map[string]any{"name": "remote-one", "description": "R",
		"kind": "remote", "url": "https://example.com/mcp"})
	if code != http.StatusCreated {
		t.Fatalf("%d %s", code, raw)
	}
	it, err := e.st.FindLibraryItem(store.KindMCP, "remote-one")
	if err != nil || it.Transport != "remote" || it.URL != "https://example.com/mcp" || it.Status != store.ItemPublished {
		t.Fatalf("%+v %v", it, err)
	}
}

func TestInstallMCPRejects(t *testing.T) {
	e := setupLib(t)
	cases := []map[string]any{
		// the redaction placeholder is not a real argument
		{"name": "hid-a", "description": "d", "kind": "local", "command": "npx", "args": []string{"--token", mcpconfig.Hidden}, "skipTest": true},
		{"name": "hid-b", "description": "d", "kind": "remote", "url": "https://x.com/mcp?key=" + mcpconfig.Hidden, "skipTest": true},
		{"name": "hid-c", "description": "d", "kind": "local", "command": mcpconfig.Hidden, "skipTest": true},
		// validation from library
		{"name": "Bad Name", "description": "d", "kind": "local", "command": "npx", "skipTest": true},
		{"name": "no-cmd", "description": "d", "kind": "local", "skipTest": true},
		{"name": "bad-secret", "description": "d", "kind": "local", "command": "npx", "secrets": []string{"PATH"}, "skipTest": true},
		// ${DIR} makes sense only for agent proposals (their files)
		{"name": "dir-a", "description": "d", "kind": "local", "command": "node", "args": []string{"${DIR}/x.js"}, "skipTest": true},
		{"name": "dir-b", "description": "d", "kind": "local", "command": "${DIR}/run", "skipTest": true},
		{"name": "dir-c", "description": "d", "kind": "remote", "url": "https://x.com/${DIR}", "skipTest": true},
		// secret values without a project / for an undeclared name / invalid
		{"name": "sv-a", "description": "d", "kind": "local", "command": "npx", "secrets": []string{"VEH_TOKEN"}, "secretValues": map[string]string{"VEH_TOKEN": "x"}, "skipTest": true},
		// kind not matching the fields
		{"name": "mixed", "description": "d", "kind": "local", "url": "https://x.com/mcp", "skipTest": true},
		{"name": "mixed-b", "description": "d", "kind": "remote", "command": "npx", "skipTest": true},
	}
	for _, c := range cases {
		code, raw := e.do(t, "POST", "/api/library/install-mcp", c)
		if code != http.StatusBadRequest {
			t.Fatalf("%v: %d %s", c["name"], code, raw)
		}
	}
	p := e.project(t)
	for _, sv := range []map[string]string{{"OTHER_KEY": "x"}, {"VEH_TOKEN": "a\x00b"}, {"VEH_TOKEN": strings.Repeat("x", maxSecretLen+1)}, {"PATH": "x"}} {
		body := installBody("sv-b", helperArgs())
		body["projectId"], body["secretValues"], body["skipTest"] = p.ID, sv, true
		if code, raw := e.do(t, "POST", "/api/library/install-mcp", body); code != http.StatusBadRequest {
			t.Fatalf("%v: %d %s", sv, code, raw)
		}
	}
	items, _ := e.st.ListLibraryItemsAnyStatus(store.KindMCP)
	if len(items) != 0 {
		t.Fatalf("create: %+v", items)
	}
}

func TestInstallMCPSecretValues(t *testing.T) {
	e := setupLib(t)
	p := e.project(t)
	body := installBody("vehicles", helperArgs())
	body["projectId"], body["secretValues"] = p.ID, map[string]string{"VEH_TOKEN": "tok-123"}
	code, raw := e.do(t, "POST", "/api/library/install-mcp", body)
	if code != http.StatusCreated {
		t.Fatalf("%d %s", code, raw)
	}
	if strings.Contains(string(raw), "tok-123") {
		t.Fatalf("the secret value in the response: %s", raw)
	}
	it, _ := e.st.FindLibraryItem(store.KindMCP, "vehicles")
	if !slices.Contains(it.ToolNames, "token_ok") {
		t.Fatalf("the probe did not get the secret: %v", it.ToolNames)
	}
	sec, _ := e.st.Secrets(p.ID, it.ID)
	if sec["VEH_TOKEN"] != "tok-123" {
		t.Fatalf("secret not saved: %v", sec)
	}
	ins, _ := e.st.ListInstalls(p.ID)
	if len(ins) != 1 || !ins[0].Enabled {
		t.Fatalf("%+v", ins)
	}
}

func TestInstallMCPSecretNotInProbeError(t *testing.T) {
	e := setupLib(t)
	p := e.project(t)
	body := installBody("vehicles", helperArgs("HOBSTACK_HELPER_FAIL=1"))
	body["projectId"], body["secretValues"] = p.ID, map[string]string{"VEH_TOKEN": "tok-123"}
	code, raw := e.do(t, "POST", "/api/library/install-mcp", body)
	if code != http.StatusUnprocessableEntity {
		t.Fatalf("%d %s", code, raw)
	}
	if strings.Contains(string(raw), "tok-123") || !strings.Contains(string(raw), "rejected token") {
		t.Fatalf("response: %s", raw)
	}
	if items, _ := e.st.ListLibraryItemsAnyStatus(store.KindMCP); len(items) != 0 {
		t.Fatalf("creat: %+v", items)
	}
}

func TestInstallMCPProjectInstallFailsUndoes(t *testing.T) {
	e := setupLib(t)
	p := e.project(t)
	orig := installWithSecrets
	installWithSecrets = func(*store.Store, int64, int64, int64, map[string]string) error { return errors.New("disk full") }
	t.Cleanup(func() { installWithSecrets = orig })
	body := installBody("vehicles", helperArgs())
	body["projectId"], body["secretValues"] = p.ID, map[string]string{"VEH_TOKEN": "tok-123"}
	code, raw := e.do(t, "POST", "/api/library/install-mcp", body)
	if code != http.StatusInternalServerError {
		t.Fatalf("%d %s", code, raw)
	}
	if items, _ := e.st.ListLibraryItemsAnyStatus(store.KindMCP); len(items) != 0 {
		t.Fatalf("item left: %+v", items)
	}
	if ents, _ := os.ReadDir(filepath.Join(e.lib.Root, "items")); len(ents) != 0 {
		t.Fatalf("folder left: %v", ents)
	}
	// the retry works (the name was not left taken)
	installWithSecrets = orig
	if code, raw := e.do(t, "POST", "/api/library/install-mcp", body); code != http.StatusCreated {
		t.Fatalf("retry: %d %s", code, raw)
	}
}
