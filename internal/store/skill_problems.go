package store

import (
	"database/sql"
	"encoding/json"
	"errors"
	"slices"
	"time"
)

// Skill problems: what a root agent reports about the skills of its project (report_skill_problem), decided by the user in Needs you.
const (
	SkillConflict = "conflict" // always-on skills that ask for opposite things
	SkillUnused   = "unused"   // a skill that is of no use in this project

	SkillProblemOpen   = "open"
	SkillProblemKept   = "kept" // the user wants the skills as they are: not reported again
	SkillProblemSolved = "solved"
)

type SkillProblem struct {
	ID        int64
	ProjectID int64
	AgentID   int64   // 0 = the agent was removed
	Kind      string  // SkillConflict / SkillUnused
	Skills    []int64 // library items
	Stopped   []int64 // those the user stopped from here
	Why       string
	Status    string
	CreatedAt time.Time
	DecidedAt time.Time // the user's last choice on it; zero = none yet
}

const skillProblemCols = `id, project_id, COALESCE(agent_id, 0), kind, skills, stopped, why, status, created_at, COALESCE(decided_at, '')`

func (s *Store) skillProblems(where string, args ...any) ([]SkillProblem, error) {
	rows, err := s.db.Query(`SELECT `+skillProblemCols+` FROM skill_problems WHERE `+where+` ORDER BY id`, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []SkillProblem{}
	for rows.Next() {
		var p SkillProblem
		var skills, stopped, created, decided string
		if err := rows.Scan(&p.ID, &p.ProjectID, &p.AgentID, &p.Kind, &skills, &stopped, &p.Why, &p.Status, &created, &decided); err != nil {
			return nil, err
		}
		if err := errors.Join(json.Unmarshal([]byte(skills), &p.Skills), json.Unmarshal([]byte(stopped), &p.Stopped)); err != nil {
			return nil, err
		}
		p.CreatedAt, p.DecidedAt = parseTime(created), parseTime(decided)
		out = append(out, p)
	}
	return out, rows.Err()
}

func (s *Store) AddSkillProblem(p *SkillProblem) error {
	ts := now()
	res, err := s.db.Exec(`INSERT INTO skill_problems (project_id, agent_id, kind, skills, why, created_at) VALUES (?, ?, ?, ?, ?, ?)`,
		p.ProjectID, nullID(p.AgentID), p.Kind, toJSON(p.Skills), p.Why, ts)
	if err != nil {
		return err
	}
	p.Status, p.CreatedAt = SkillProblemOpen, parseTime(ts)
	p.ID, err = res.LastInsertId()
	return err
}

func (s *Store) GetSkillProblem(id int64) (SkillProblem, error) {
	list, err := s.skillProblems(`id = ?`, id)
	if err != nil {
		return SkillProblem{}, err
	}
	if len(list) == 0 {
		return SkillProblem{}, ErrNotFound
	}
	return list[0], nil
}

// ToldSkillProblem: an open or kept report that already covers these skills. A conflict is the same in every project (the
// skills are), so the user answers it once; an unused skill is a matter of its project.
func (s *Store) ToldSkillProblem(projectID int64, kind string, skills []int64) (SkillProblem, bool, error) {
	list, err := s.skillProblems(`kind = ? AND status IN ('open', 'kept') AND (kind = 'conflict' OR project_id = ?)`, kind, projectID)
	if err != nil {
		return SkillProblem{}, false, err
	}
	for _, p := range list {
		if !slices.ContainsFunc(skills, func(id int64) bool { return !slices.Contains(p.Skills, id) }) {
			return p, true, nil
		}
	}
	return SkillProblem{}, false, nil
}

// SaveSkillProblem writes the user's decision (Stopped, Status). ErrConflict when it was already decided.
func (s *Store) SaveSkillProblem(p SkillProblem) error {
	err := mustAffect(s.db.Exec(`UPDATE skill_problems SET stopped = ?, status = ?, decided_at = ? WHERE id = ? AND status = 'open'`,
		toJSON(p.Stopped), p.Status, now(), p.ID))
	if errors.Is(err, ErrNotFound) {
		return ErrConflict
	}
	return err
}

// ProblemSkill: a skill of a report that is still the way the agent found it.
type ProblemSkill struct {
	ID         int64  `json:"id"`
	Name       string `json:"name"`
	Everywhere bool   `json:"everywhere"` // always on in every project (the skill's own flag), so stopping it applies to all
}

// LiveSkillProblem: an open report with the skills it still holds for.
type LiveSkillProblem struct {
	SkillProblem
	Live []ProblemSkill
}

// OpenSkillProblems: the project's open reports that still hold. The user may have settled one from Settings meanwhile (a skill
// turned off, or no longer always on): such a report is left out.
func (s *Store) OpenSkillProblems(projectID int64) ([]LiveSkillProblem, error) {
	list, err := s.skillProblems(`project_id = ? AND status = 'open'`, projectID)
	if err != nil || len(list) == 0 {
		return []LiveSkillProblem{}, err
	}
	on, always, err := s.ProjectSkills(projectID)
	if err != nil {
		return nil, err
	}
	unused := map[int64]bool{} // reported as of no use here: not also at odds with another one, Stop would stop it in every project
	for _, p := range list {
		if p.Kind == SkillUnused {
			unused[p.Skills[0]] = true
		}
	}
	out := []LiveSkillProblem{}
	for _, p := range list {
		l := LiveSkillProblem{SkillProblem: p, Live: []ProblemSkill{}}
		for _, id := range p.Skills {
			it, ok := on[id]
			if !ok || p.Kind == SkillConflict && (!always[id] || unused[id]) {
				continue
			}
			l.Live = append(l.Live, ProblemSkill{ID: id, Name: it.Name, Everywhere: it.AlwaysLoad})
		}
		if len(l.Live) >= 2 || p.Kind == SkillUnused && len(l.Live) == 1 {
			out = append(out, l)
		}
	}
	return out, nil
}

// ProjectSkills: the skills turned on in the project, and which of them are always on.
func (s *Store) ProjectSkills(projectID int64) (map[int64]LibraryItem, map[int64]bool, error) {
	installs, err := s.EffectiveInstalls(projectID)
	if err != nil {
		return nil, nil, err
	}
	overrides, err := s.AlwaysLoadOverrides(projectID)
	if err != nil {
		return nil, nil, err
	}
	on, always := map[int64]LibraryItem{}, map[int64]bool{}
	for _, in := range installs {
		if !in.Enabled {
			continue
		}
		it, err := s.GetLibraryItem(in.ItemID)
		if errors.Is(err, ErrNotFound) || errors.Is(err, sql.ErrNoRows) {
			continue
		}
		if err != nil {
			return nil, nil, err
		}
		if it.Kind == KindSkill {
			on[it.ID], always[it.ID] = it, AlwaysLoadIn(it, overrides)
		}
	}
	return on, always, nil
}

// StoppedSkills: the names of the skills the user stopped from a report since the given time, that are not always on in the
// project now. Conversations that go on still have their text, so the turn says to drop them.
func (s *Store) StoppedSkills(projectID int64, since time.Time) ([]string, error) {
	list, err := s.skillProblems(`stopped != '[]' AND decided_at >= ? AND (kind = 'conflict' OR project_id = ?)`,
		since.UTC().Format(time.RFC3339Nano), projectID)
	if err != nil || len(list) == 0 {
		return nil, err
	}
	_, always, err := s.ProjectSkills(projectID)
	if err != nil {
		return nil, err
	}
	var out []string
	for _, p := range list {
		for _, id := range p.Stopped {
			it, err := s.GetLibraryItem(id)
			if err == nil && !always[id] && !slices.Contains(out, it.Name) {
				out = append(out, it.Name)
			}
		}
	}
	return out, nil
}

// SkillsChecked: the always-on skills the project's root agent last checked ("" = never).
func (s *Store) SkillsChecked(projectID int64) (string, error) {
	var v string
	err := s.db.QueryRow(`SELECT skills FROM skill_checks WHERE project_id = ?`, projectID).Scan(&v)
	if errors.Is(err, sql.ErrNoRows) {
		return "", nil
	}
	return v, err
}

func (s *Store) SetSkillsChecked(projectID int64, skills string) error {
	_, err := s.db.Exec(`INSERT INTO skill_checks (project_id, skills) VALUES (?, ?)
		ON CONFLICT (project_id) DO UPDATE SET skills = excluded.skills`, projectID, skills)
	return err
}
