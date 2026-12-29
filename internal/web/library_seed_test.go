package web

import (
	"errors"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"

	"hobstack/internal/store"
)

func seededAtlassian(t *testing.T, e *libEnv) []store.LibraryItem {
	t.Helper()
	items, err := e.st.ListLibraryItemsAnyStatus(store.KindMCP)
	if err != nil {
		t.Fatal(err)
	}
	return items
}

func TestSeedAtlassian(t *testing.T) {
	e := setupLib(t)
	for range 2 {
		if err := e.srv.SeedLibrary(); err != nil {
			t.Fatal(err)
		}
	}
	items := seededAtlassian(t, e)
	if len(items) != 1 {
		t.Fatalf("items: %d", len(items))
	}
	it := items[0]
	if it.Name != "atlassian-mcp-server" || it.URL != "https://mcp.atlassian.com/v2/mcp" || it.Transport != "remote" ||
		it.Auth != store.AuthOAuth || it.Status != store.ItemPublished || it.MadeBy != "You" || it.IsDefault {
		t.Fatalf("%+v", it)
	}
	if it.Description != "Connect to Atlassian Jira, Confluence, Loom, and more to search, create, and manage your work." {
		t.Fatalf("description %q", it.Description)
	}
	if ins, err := e.st.ListItemInstalls(it.ID); err != nil || len(ins) != 0 {
		t.Fatalf("installs %v %v", ins, err)
	}
}

func TestSeedAtlassianNotAfterDelete(t *testing.T) {
	e := setupLib(t)
	if err := e.srv.SeedLibrary(); err != nil {
		t.Fatal(err)
	}
	if err := e.st.DeleteLibraryItem(seededAtlassian(t, e)[0].ID); err != nil {
		t.Fatal(err)
	}
	if err := e.srv.SeedLibrary(); err != nil {
		t.Fatal(err)
	}
	if n := len(seededAtlassian(t, e)); n != 0 {
		t.Fatalf("re-added after delete: %d", n)
	}
}

func TestSeedAtlassianExisting(t *testing.T) {
	e := setupLib(t)
	own := store.LibraryItem{Kind: store.KindMCP, Name: "jira", Description: "mine", Status: store.ItemDeclined,
		Transport: "remote", URL: "https://mcp.atlassian.com/v1/sse", MadeBy: "You"}
	if err := e.st.AddLibraryItem(&own); err != nil {
		t.Fatal(err)
	}
	if err := e.srv.SeedLibrary(); err != nil {
		t.Fatal(err)
	}
	if items := seededAtlassian(t, e); len(items) != 1 || items[0].Name != "jira" {
		t.Fatalf("%+v", items)
	}
	if done, _ := e.st.SeedDone("atlassian-mcp"); !done {
		t.Fatal("seed not marked")
	}
}

// Atlassian's own setup: a local mcp-remote proxy, the host only in the arguments
func TestSeedAtlassianExistingProxy(t *testing.T) {
	e := setupLib(t)
	own := store.LibraryItem{Kind: store.KindMCP, Name: "atlassian-local", Description: "mine", Status: store.ItemPublished,
		Transport: "local", Command: "npx", Args: []string{"-y", "mcp-remote", "https://mcp.atlassian.com/v1/sse"}, MadeBy: "You"}
	if err := e.st.AddLibraryItem(&own); err != nil {
		t.Fatal(err)
	}
	if err := e.srv.SeedLibrary(); err != nil {
		t.Fatal(err)
	}
	if items := seededAtlassian(t, e); len(items) != 1 || items[0].Name != "atlassian-local" {
		t.Fatalf("%+v", items)
	}
}

func TestSeedModsSkillOnce(t *testing.T) {
	e := setupLib(t)
	for range 2 {
		if err := e.srv.SeedLibrary(); err != nil {
			t.Fatal(err)
		}
	}
	it, err := e.st.FindLibraryItem(store.KindSkill, "hobstack-mods")
	if err != nil {
		t.Fatal(err)
	}
	if it.Name != "hobstack-mods" || it.Status != store.ItemPublished || it.IsDefault || it.MadeBy != "You" ||
		it.Description != "Write HobStack mods: tabs, panels, commands and automations for the HobStack UI" {
		t.Fatalf("%+v", it)
	}
	if ins, err := e.st.ListItemInstalls(it.ID); err != nil || len(ins) != 0 {
		t.Fatalf("installs %v %v", ins, err)
	}
	// the published version has SKILL.md with the docs' contract in it
	body, err := os.ReadFile(filepath.Join(e.lib.Root, "items", strconv.FormatInt(it.ID, 10), "1.0", "SKILL.md"))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.HasPrefix(string(body), "---\nname: hobstack-mods\n") || !strings.Contains(string(body), "propose_mod") {
		t.Fatalf("SKILL.md: %.200s", body)
	}

	// deleted by the user: not added again
	if err := e.st.DeleteLibraryItem(it.ID); err != nil {
		t.Fatal(err)
	}
	if err := e.srv.SeedLibrary(); err != nil {
		t.Fatal(err)
	}
	if _, err := e.st.FindLibraryItem(store.KindSkill, "hobstack-mods"); !errors.Is(err, store.ErrNotFound) {
		t.Fatalf("re-added after delete: %v", err)
	}
}

// the seeded SKILL.md carries the whole contract: every line of docs/mods.md is in it
func TestModsSkillMatchesDocs(t *testing.T) {
	doc, err := os.ReadFile("../../docs/mods.md")
	if err != nil {
		t.Fatal(err)
	}
	_, body, _ := strings.Cut(string(doc), "\n")
	if !strings.HasSuffix(string(modsSkillMD), strings.TrimLeft(body, "\n")) {
		t.Fatal("internal/web/seed/hobstack-mods/SKILL.md is out of date: regenerate it from docs/mods.md")
	}
}

func TestSeedWorkSkills(t *testing.T) {
	e := setupLib(t)
	p := e.project(t)
	own := store.LibraryItem{Kind: store.KindSkill, Name: "verify", Description: "mine", Status: store.ItemUnpublished, MadeBy: "You"}
	if err := e.st.AddLibraryItem(&own); err != nil {
		t.Fatal(err)
	}
	for range 2 {
		if err := e.srv.SeedLibrary(); err != nil {
			t.Fatal(err)
		}
	}
	b, err := e.lib.Build(p.ID)
	if err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"planning", "debugging", "test-first"} {
		it, err := e.st.FindLibraryItem(store.KindSkill, name)
		if err != nil || it.Status != store.ItemPublished || !it.IsDefault || it.AlwaysLoad || it.MadeBy != "HobStack" ||
			!strings.HasPrefix(it.Description, "Use ") || strings.Contains(it.Description, "\n") {
			t.Fatalf("%s: %+v %v", name, it, err)
		}
		// the project's plugin has the skill with its license
		for _, f := range []string{"SKILL.md", "LICENSE"} {
			if _, err := os.Stat(filepath.Join(b.PluginDir, "skills", name, f)); err != nil {
				t.Error(err)
			}
		}
	}
	// the user's own skill of the same name stays as it is
	if it, err := e.st.FindLibraryItem(store.KindSkill, "verify"); err != nil || it.ID != own.ID || it.IsDefault {
		t.Fatalf("%+v %v", it, err)
	}
	// deleted by the user: not added again
	it, _ := e.st.FindLibraryItem(store.KindSkill, "planning")
	if err := e.st.DeleteLibraryItem(it.ID); err != nil {
		t.Fatal(err)
	}
	if err := e.srv.SeedLibrary(); err != nil {
		t.Fatal(err)
	}
	if _, err := e.st.FindLibraryItem(store.KindSkill, "planning"); !errors.Is(err, store.ErrNotFound) {
		t.Fatalf("re-added: %v", err)
	}
}
