package store

import (
	"slices"
	"testing"
)

func modeOf(list []Danger, key string) string {
	for _, d := range list {
		if d.Key == key {
			return d.Mode
		}
	}
	return ""
}

func TestDangers(t *testing.T) {
	s := newStore(t)
	p, _ := newProject(t, s)
	if g, err := s.GlobalDangers(); err != nil || len(g) != len(Dangers) || modeOf(g, "admin") != CmdBlock {
		t.Fatalf("%+v %v", g, err)
	}
	// a changed mode and an own description, for all projects; an unchanged built-in is not saved
	if err := s.SetDangers(0, []Danger{{Key: "files", Mode: CmdAsk}, {Key: "remote", Mode: CmdAllow}, {Text: "Sends emails to customers", Mode: CmdAsk}}); err != nil {
		t.Fatal(err)
	}
	rows, _ := s.DangerRows(0)
	if len(rows) != 2 || !rows[1].Own {
		t.Fatalf("%+v", rows)
	}
	own := rows[1].Key
	// the project over it
	s.SetDangers(p.ID, []Danger{{Key: own, Mode: CmdBlock}, {Text: "Restarts the printer", Mode: CmdAsk}})
	s.SetDangerMode(p.ID, "data", CmdAllow)
	here, _ := s.ProjectDangers(p.ID)
	if len(here) != len(Dangers)+2 || modeOf(here, own) != CmdBlock || modeOf(here, "remote") != CmdAllow || modeOf(here, "data") != CmdAllow {
		t.Fatalf("%+v", here)
	}
	if g, _ := s.GlobalDangers(); modeOf(g, "data") != CmdAsk || modeOf(g, own) != CmdAsk {
		t.Fatalf("%+v", g)
	}
	if Dangers[3].Mode != CmdAsk {
		t.Fatal("the built-in list was changed")
	}
	// reset: the project's changed mode for a removed description means nothing
	s.ResetGlobalCommandRules()
	if here, _ = s.ProjectDangers(p.ID); modeOf(here, own) != "" || len(here) != len(Dangers)+1 {
		t.Fatalf("%+v", here)
	}
	if err := s.DeleteProject(p.ID); err != nil {
		t.Fatal(err)
	}
	if rows, _ := s.DangerRows(p.ID); len(rows) != 0 {
		t.Fatalf("left behind: %+v", rows)
	}
}

func TestDangerRequestsAndApprovals(t *testing.T) {
	s := newStore(t)
	p, lead := newProject(t, s)
	s.RecordDanger(p.ID, lead.ID, nil, "dropdb shop", "data", "", "")
	s.RecordDanger(p.ID, lead.ID, nil, "dropdb shop", "data", "Deletes the shop database", "to start over")
	s.RecordDanger(p.ID, lead.ID, nil, "dropdb shop", "data", "", "")
	s.RecordDanger(p.ID, lead.ID, nil, "dropdb blog", "data", "", "")
	reqs, _ := s.ListOpenAccessRequests(p.ID)
	if len(reqs) != 2 || reqs[0].Count != 3 || reqs[0].Effect != "Deletes the shop database" || reqs[0].Reason != "to start over" || reqs[1].Detail != "dropdb blog" {
		t.Fatalf("%+v", reqs)
	}
	s.ApproveCommand(p.ID, lead.ID, nil, "dropdb shop")
	if a, err := s.ApprovedCommands(lead.ID, 0); err != nil || !slices.Equal(a, []string{"dropdb shop"}) {
		t.Fatalf("%v %v", a, err)
	}
	// an approved command is not a prefix grant
	if g, _ := s.CommandGrants(lead.ID, 0); len(g) != 0 {
		t.Fatalf("%v", g)
	}
}
