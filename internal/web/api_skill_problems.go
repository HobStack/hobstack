package web

import (
	"errors"
	"net/http"
	"strings"
	"time"

	"hobstack/internal/store"
)

// What a root agent reported about the project's skills (report_skill_problem), in "Needs you": stop one, or keep them.

type skillProblemView struct {
	ID        int64                `json:"id"`
	AgentID   int64                `json:"agentId"`
	AgentName string               `json:"agentName"`
	Kind      string               `json:"kind"` // conflict / unused
	Title     string               `json:"title"`
	Why       string               `json:"why"`
	Skills    []store.ProblemSkill `json:"skills"`
	CreatedAt time.Time            `json:"createdAt"`
}

// skillProblemTitle: "caveman and ponytail contradict each other" / "laravel-rules is of no use in this project"
func skillProblemTitle(p store.LiveSkillProblem) string {
	names := make([]string, len(p.Live))
	for i, s := range p.Live {
		names[i] = s.Name
	}
	if p.Kind == store.SkillUnused {
		return names[0] + " is of no use in this project"
	}
	last := len(names) - 1
	return strings.Join(names[:last], ", ") + " and " + names[last] + " contradict each other"
}

func (s *Server) skillProblemViews(projectID int64, agents []store.Agent) ([]skillProblemView, error) {
	list, err := s.st.OpenSkillProblems(projectID)
	if err != nil {
		return nil, err
	}
	out := make([]skillProblemView, 0, len(list))
	for _, p := range list {
		v := skillProblemView{ID: p.ID, AgentID: p.AgentID, Kind: p.Kind, Title: skillProblemTitle(p), Why: p.Why, Skills: p.Live, CreatedAt: p.CreatedAt}
		if a, ok := store.FindAgent(agents, p.AgentID); ok {
			v.AgentName = a.Name
		}
		out = append(out, v)
	}
	return out, nil
}

// POST /api/skill-problems/{id}/stop {"itemId": 3}
func (s *Server) stopProblemSkill(w http.ResponseWriter, r *http.Request) {
	id, err := pathID(r)
	if err != nil {
		fail(w, err)
		return
	}
	var in struct {
		ItemID int64 `json:"itemId"`
	}
	if err := decode(r, &in); err != nil {
		fail(w, err)
		return
	}
	s.skillDecided(w, s.team.StopProblemSkill(id, in.ItemID))
}

// POST /api/skill-problems/{id}/keep
func (s *Server) keepProblemSkills(w http.ResponseWriter, r *http.Request) {
	id, err := pathID(r)
	if err != nil {
		fail(w, err)
		return
	}
	s.skillDecided(w, s.team.KeepProblemSkills(id))
}

func (s *Server) skillDecided(w http.ResponseWriter, err error) {
	switch {
	case errors.Is(err, store.ErrConflict):
		writeErr(w, http.StatusConflict, "this was already decided")
	case err != nil:
		fail(w, err)
	default:
		w.WriteHeader(http.StatusNoContent)
	}
}
