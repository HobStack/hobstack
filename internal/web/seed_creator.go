package web

import (
	"bytes"
	"embed"
	"io/fs"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"hobstack/internal/agentnames"
	"hobstack/internal/store"
)

// The project every HobStack starts with: a lead who makes themes and mods, in a folder with their documentation. It is
// made once (a deleted one does not come back) and nothing runs in it until the user asks.

const (
	creatorSeed   = "creator-project"
	creatorName   = "HobStack - Creator" // setup.js finds it by this name
	creatorFolder = "hobstack-creator"
)

// creatorFS: themes.md = docs/themes.md, hello = docs/examples/mods/hello (kept equal by TestCreatorMatchesDocs)
//
//go:embed seed/creator
var creatorFS embed.FS

const creatorContext = `This project makes themes and mods for HobStack itself, the app you run in.

- A theme changes how HobStack looks: colors, fonts, background, the layout of its zones, its own stylesheet. It has no code.
- A mod adds a feature: a tab on projects or tasks, a page, a command, a shortcut, a card in Needs you. It is JavaScript the user must trust.

reference/ has the documentation of this HobStack version: themes.md, mods.md and working examples in examples/. HobStack rewrites that folder at its updates: read it, never change it.
Each theme goes in themes/<slug>/, each mod in mods/<slug>/.`

const creatorInstructions = `Read reference/themes.md before a theme and reference/mods.md before a mod: they are the contract, do not work from memory.

A theme: write it in themes/<slug>/, then call install_theme with use: true, so the user sees it at once. Change it and install it again as they react. Check that text stays readable on every surface.
A mod: write it in mods/<slug>/ with as few permissions as it needs, check the syntax of main.js as a module, then call propose_mod. The user installs it from Needs you.

What it looks like or does is the user's to say. When a request leaves it open ("make me a theme", or a task that says you ask first), ask before you read or write anything, never pick for them: 2-4 short questions, each its own ask_user call with 3-4 options of your own plus "You choose", all in the same run, then stop. Ask only what they have not said, in plain words, with no file or setting names.
- For a theme: the mood (how HobStack should feel), the colors (light or dark included), the background (plain, a pattern, a drawing).
- For a mod: what they miss in HobStack or do by hand too often (offer small mods as options, for example a tab with the tasks finished this week, grouped by agent), and where they want it (a tab on projects, a page, a command, a shortcut).
In a chat, start the task with start_task first and ask on it. Once they answered, build without more questions.`

// creatorHello: the lead's first message, so the project explains itself
const creatorHello = `I make themes and mods for your HobStack. Tell me what you want in your own words and you see the result here.

**Themes** change how HobStack looks: colors, fonts, background, where things sit. I switch to a new one as soon as it is ready, and you can go back any time in Settings → Appearance.

**Mods** add something new: a tab, a page, a command, a shortcut. They run code, so each one waits in Needs you until you install it.

For example:
- "A calm, dark green theme with a serif font"
- "Like Neon night, but without the stars"
- "A tab that shows my open GitHub pull requests"
- "A shortcut that opens today's finished tasks"

The full documentation and working examples are in this project's folder, under reference.`

// creatorTasks: starters that wait for the user's OK, only on a HobStack with no other project
var creatorTasks = [][2]string{
	{"Make my first theme", "You are asked first how you want it: the mood, the colors, the background. Then the theme is made and HobStack switches to it."},
	{"Make my first mod", "You are asked first what you miss in HobStack and where you want it. Then the mod is made and waits in Needs you until you install it."},
}

// SeedCreator makes the project once and brings its reference folder up to date with this version at every start.
func (s *Server) SeedCreator() error {
	dir := filepath.Join(s.dirs.Workspaces, creatorFolder)
	projects, err := s.st.ListProjects()
	if err != nil {
		return err
	}
	there := false
	for _, p := range projects {
		for _, f := range p.Folders {
			there = there || f.Path == dir
		}
	}
	done, err := s.st.SeedDone(creatorSeed)
	if err != nil {
		return err
	}
	if !there && done {
		return nil // the user deleted it
	}
	if err := writeReference(filepath.Join(dir, "reference")); err != nil {
		return err
	}
	if there {
		return s.st.MarkSeed(creatorSeed)
	}
	p := store.Project{Name: creatorName, Goal: "Make themes and mods for your HobStack: say what you want and see it here.",
		Context: creatorContext, Workdir: dir, MaxParallel: 1}
	name := "Lead"
	if free := agentnames.Pick(1, nil); len(free) > 0 {
		name = free[0]
	}
	team, err := s.st.CreateProjectWithTeam(&p, []store.NewMember{{Parent: -1, Reviewer: -1, Agent: store.Agent{Name: name, Role: "Theme and mod maker", Model: "sonnet",
		Responsibilities: "Themes and mods for HobStack, from the idea to the installed result.", Instructions: creatorInstructions}}})
	if err != nil {
		return err
	}
	if err := s.st.MarkSeed(creatorSeed); err != nil {
		return err
	}
	os.RemoveAll(filepath.Join(s.dirs.Projects, strconv.FormatInt(p.ID, 10))) // ids can be reused, as in createProject
	if err := s.st.AddMessage(&store.Message{ProjectID: p.ID, AgentID: team[0].ID, Kind: store.KindMsg, Author: name, Text: creatorHello, Delivered: true}); err != nil {
		return err
	}
	if len(projects) > 0 {
		return nil
	}
	for _, t := range creatorTasks {
		if err := s.st.CreateTask(&store.Task{ProjectID: p.ID, Title: t[0], Description: t[1], AssigneeID: team[0].ID, ByUser: true, Held: true}); err != nil {
			return err
		}
	}
	return nil
}

// writeReference writes the files that differ.
func writeReference(dir string) error {
	files := map[string][]byte{}
	add := func(src fs.FS, root, to string) error {
		return fs.WalkDir(src, root, func(p string, d fs.DirEntry, err error) error {
			if err != nil || d.IsDir() || d.Name() == "preview.png" {
				return err
			}
			data, err := fs.ReadFile(src, p)
			files[to+strings.TrimPrefix(p, root)] = data
			return err
		})
	}
	if err := add(staticFS, "static/themes/neon-night", "examples/theme-neon-night"); err != nil {
		return err
	}
	if err := add(creatorFS, "seed/creator/hello", "examples/mod-hello"); err != nil {
		return err
	}
	guide, err := creatorFS.ReadFile("seed/creator/themes.md")
	if err != nil {
		return err
	}
	files["themes.md"] = guide
	_, body, _ := strings.Cut(string(modsSkillMD), "\n---\n") // without the skill's header
	files["mods.md"] = []byte(strings.TrimLeft(body, "\n"))
	for name, data := range files {
		to := filepath.Join(dir, filepath.FromSlash(name))
		if old, err := os.ReadFile(to); err == nil && bytes.Equal(old, data) {
			continue
		}
		if err := os.MkdirAll(filepath.Dir(to), 0o755); err != nil {
			return err
		}
		if err := os.WriteFile(to, data, 0o644); err != nil {
			return err
		}
	}
	return nil
}
