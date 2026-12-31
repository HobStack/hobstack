package team

import (
	"errors"
	"fmt"
	"log"
	"slices"
	"strings"
	"time"

	"hobstack/internal/library"
	"hobstack/internal/mcp"
	"hobstack/internal/store"
)

// report_skill_problem: a root agent has the text of the project's always-on skills in front of it, so it is the one that
// sees when two of them ask for opposite things, or when one is about something the project does not have. The user decides
// in Needs you, also with Full autonomy: the skills are theirs.

const (
	maxSkillWhy = 240
	// stoppedSkillsFor: how long the turns say that a skill was stopped (older conversations have usually ended)
	stoppedSkillsFor = 14 * 24 * time.Hour
)

// ReportSkillProblem is the report_skill_problem tool.
func (t *Team) ReportSkillProblem(c mcp.Caller, problem string, skills []string, why string) (string, error) {
	kind := map[string]string{"conflict": store.SkillConflict, "not_useful": store.SkillUnused}[problem]
	why = strings.Join(strings.Fields(why), " ")
	switch {
	case kind == "":
		return "", errors.New(`problem: "conflict" or "not_useful"`)
	case why == "":
		return "", errors.New("why: one plain sentence for the user")
	case len([]rune(why)) > maxSkillWhy:
		return "", fmt.Errorf("why: at most %d characters", maxSkillWhy)
	}
	t.work.Lock()
	defer t.work.Unlock()
	on, always, err := t.st.ProjectSkills(c.ProjectID)
	if err != nil {
		return "", err
	}
	var ids []int64
	var names []string
	for _, name := range skills {
		name = strings.TrimPrefix(strings.TrimSpace(name), library.PluginName+":")
		id := int64(0)
		for _, it := range on {
			if it.Name == name {
				id = it.ID
			}
		}
		if id == 0 {
			return "", fmt.Errorf("skills: %q is not a Library skill turned on in this project", name)
		}
		if kind == store.SkillConflict && !always[id] {
			return "", fmt.Errorf("skills: %q is not always on, it loads only when it is needed; there is nothing to report", name)
		}
		if !slices.Contains(ids, id) {
			ids, names = append(ids, id), append(names, name)
		}
	}
	if kind == store.SkillConflict && len(ids) < 2 {
		return "", errors.New("skills: a conflict needs at least two skills")
	}
	if kind == store.SkillUnused && len(ids) != 1 {
		return "", errors.New("skills: report one skill at a time")
	}
	if told, ok, err := t.st.ToldSkillProblem(c.ProjectID, kind, ids); err != nil {
		return "", err
	} else if ok && told.Status == store.SkillProblemKept {
		return "The user already knows and keeps these skills as they are. Go on; do not report it again.", nil
	} else if ok {
		return "The user was already told and has not decided yet. Go on with your work.", nil
	}
	p := store.SkillProblem{ProjectID: c.ProjectID, AgentID: c.AgentID, Kind: kind, Skills: ids, Why: why}
	if err := t.st.AddSkillProblem(&p); err != nil {
		return "", err
	}
	t.emitSkillProblem(p)
	return fmt.Sprintf("The user sees it in Needs you (%s). Do not repeat it in your answer; go on with your work.", strings.Join(names, ", ")), nil
}

// StopProblemSkill: the user's choice on a report. A conflict: the skill is no longer always on (in every project when that is
// how it was set); it stays installed and can still be asked for. An unused skill: turned off in this project.
func (t *Team) StopProblemSkill(id, itemID int64) error {
	t.work.Lock()
	defer t.work.Unlock()
	p, err := t.openSkillProblem(id)
	if err != nil {
		return err
	}
	if !slices.Contains(p.Skills, itemID) {
		return store.ErrNotFound
	}
	it, err := t.st.GetLibraryItem(itemID)
	if err != nil {
		return err
	}
	if p.Kind == store.SkillConflict {
		if it.AlwaysLoad {
			err = t.st.SetItemAlwaysLoad(itemID, false)
		}
		if err == nil {
			err = t.st.SetProjectAlwaysLoad(p.ProjectID, itemID, nil) // the project's own "on", if any
		}
	} else {
		err = t.turnOffSkill(p.ProjectID, itemID)
	}
	if err != nil {
		return err
	}
	if !slices.Contains(p.Stopped, itemID) {
		p.Stopped = append(p.Stopped, itemID)
	}
	// with three skills, the other two may still be at odds: the report stays for them
	if p.Kind == store.SkillUnused || len(p.Skills)-len(p.Stopped) < 2 {
		p.Status = store.SkillProblemSolved
	}
	if err := t.st.SaveSkillProblem(p); err != nil {
		return err
	}
	t.emitSkillProblem(p)
	t.emit(p.ProjectID, "project", map[string]int64{"id": p.ProjectID})
	return nil
}

func (t *Team) turnOffSkill(projectID, itemID int64) error {
	installs, err := t.st.EffectiveInstalls(projectID)
	if err != nil {
		return err
	}
	for _, in := range installs {
		if in.ItemID == itemID {
			return t.st.DisableInstall(projectID, itemID, in.VersionID)
		}
	}
	return nil // removed meanwhile
}

// KeepProblemSkills: the user wants the skills as they are; the same is not reported again.
func (t *Team) KeepProblemSkills(id int64) error {
	t.work.Lock()
	defer t.work.Unlock()
	p, err := t.openSkillProblem(id)
	if err != nil {
		return err
	}
	p.Status = store.SkillProblemKept
	if err := t.st.SaveSkillProblem(p); err != nil {
		return err
	}
	t.emitSkillProblem(p)
	return nil
}

func (t *Team) openSkillProblem(id int64) (store.SkillProblem, error) {
	p, err := t.st.GetSkillProblem(id)
	if err == nil && p.Status != store.SkillProblemOpen {
		err = store.ErrConflict
	}
	return p, err
}

func (t *Team) emitSkillProblem(p store.SkillProblem) {
	t.emit(p.ProjectID, "skill_problem", map[string]any{"id": p.ID, "status": p.Status})
}

// skillTurn: what the turn says about the skills besides loading them. check != "" = the run is asked to check them: when it
// ends well, it is saved (SetSkillsChecked), so a project pays for the check once per change of its always-on skills.
func (t *Team) skillTurn(projectID int64, always string, isRoot bool) (lines []string, check string) {
	stopped, err := t.st.StoppedSkills(projectID, t.Now().Add(-stoppedSkillsFor))
	if err != nil {
		log.Printf("project %d: stopped skills: %v", projectID, err)
	}
	if len(stopped) > 0 {
		lines = append(lines, "The user stopped these skills; if one is loaded in this conversation, no longer follow it: "+strings.Join(stopped, ", ")+".")
	}
	if !isRoot || always == "" {
		return lines, ""
	}
	done, err := t.st.SkillsChecked(projectID)
	if err != nil {
		log.Printf("project %d: skills checked: %v", projectID, err)
		return lines, ""
	}
	if done == always {
		return lines, ""
	}
	return append(lines, skillCheckLine), always
}

const skillCheckLine = "Once, after you loaded the always-on skills, compare them point by point: how an answer starts, how it ends, its length and format, " +
	"how much code and tests to write, when to ask the user. Where one skill requires what another forbids, or two require different things in the " +
	"same place, call mcp__team__report_skill_problem with all the skills involved. Report also a skill about a language, framework or tool this " +
	"project does not use. The user decides. If they fit, do nothing. Do not mention this check in your answer. Where skills disagree, what the " +
	"user and this project ask for comes first."
