package web

import (
	"embed"
	"errors"
	"log"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"

	"hobstack/internal/library"
	"hobstack/internal/store"
)

// modsSkillSeed: the skill that teaches agents to write HobStack mods, added to Library once per installation.
// It is not a default and is installed in no project: the user turns it on where agents should build mods.
const modsSkillSeed = "hobstack-mods-skill"

const (
	modsSkillName = "hobstack-mods"
	modsSkillDesc = "Write HobStack mods: tabs, panels, commands and automations for the HobStack UI"
)

// modsSkillMD is docs/mods.md with the agent workflow in front (kept equal to it by TestModsSkillMatchesDocs).
//
//go:embed seed/hobstack-mods/SKILL.md
var modsSkillMD []byte

func (s *Server) seedModsSkill() error {
	return s.seedSkill(modsSkillSeed, map[string][]byte{"SKILL.md": modsSkillMD}, false,
		store.LibraryItem{Name: modsSkillName, Description: modsSkillDesc, MadeBy: "You"})
}

// workSkillFiles: the skills that come with HobStack (library.WorkSkills), one folder each.
//
//go:embed seed/skills
var workSkillFiles embed.FS

// seedWorkSkills adds them to Library, on in every project; the user turns them off per project or deletes them.
func (s *Server) seedWorkSkills() error {
	var errs []error
	for _, sk := range library.WorkSkills {
		dir := "seed/skills/" + sk.Name
		entries, err := workSkillFiles.ReadDir(dir)
		if err != nil {
			errs = append(errs, err)
			continue
		}
		files := map[string][]byte{}
		for _, e := range entries {
			b, err := workSkillFiles.ReadFile(dir + "/" + e.Name())
			if err != nil {
				return err
			}
			files[e.Name()] = b
		}
		errs = append(errs, s.seedSkill("skill-"+sk.Name, files, true,
			store.LibraryItem{Name: sk.Name, Description: skillDescription(files["SKILL.md"]), MadeBy: library.WorkSkillsBy}))
	}
	return errors.Join(errs...)
}

// skillDescription: the description line of a SKILL.md of ours (one line, no quotes).
func skillDescription(md []byte) string {
	_, rest, _ := strings.Cut(string(md), "\ndescription: ")
	line, _, _ := strings.Cut(rest, "\n")
	return line
}

// seedSkill publishes a skill once (seed = its name in the seeds table); isDefault = on in every project. A skill with that
// name that already exists (the user's own, in any state) counts as done. On error nothing is marked, so the next start tries again.
func (s *Server) seedSkill(seed string, files map[string][]byte, isDefault bool, it store.LibraryItem) error {
	if done, err := s.st.SeedDone(seed); err != nil || done {
		return err
	}
	if _, err := s.st.FindLibraryItem(store.KindSkill, it.Name); err == nil {
		return s.st.MarkSeed(seed)
	} else if !errors.Is(err, store.ErrNotFound) {
		return err
	}
	// the same path as "Add skill": a working folder, the checks of CopyStaged, then the published version
	src, err := os.MkdirTemp("", "hobstack-skill-")
	if err != nil {
		return err
	}
	defer os.RemoveAll(src)
	for name, body := range files {
		if err := os.WriteFile(filepath.Join(src, name), body, 0o644); err != nil {
			return err
		}
	}
	staging, _, _, err := s.lib.CopyStaged(store.KindSkill, src, slices.Sorted(maps.Keys(files)))
	if err != nil {
		return err
	}
	defer os.RemoveAll(staging) // after AdoptStaged it no longer exists

	it.Kind, it.Status = store.KindSkill, store.ItemDeclined // hidden until PublishSkipTest makes it published
	if err := s.st.AddLibraryItem(&it); errors.Is(err, store.ErrConflict) {
		return s.st.MarkSeed(seed) // the user has an item by that name
	} else if err != nil {
		return err
	}
	undo := func() {
		_ = s.st.DeleteLibraryItem(it.ID)
		s.lib.DiscardProposal(it.ID)
		_ = os.RemoveAll(filepath.Join(s.lib.Root, "items", strconv.FormatInt(it.ID, 10)))
	}
	if _, err := s.lib.AdoptStaged(staging, it.ID); err != nil {
		undo()
		return err
	}
	if _, err := s.lib.PublishSkipTest(it.ID, ""); err != nil {
		undo()
		log.Printf("seed %s: %v", it.Name, err)
		return err
	}
	if isDefault {
		if err := s.st.SetLibraryDefault(it.ID, true); err != nil {
			undo()
			return err
		}
	}
	return s.st.MarkSeed(seed)
}
