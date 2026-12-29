package prompt

import "testing"

func TestCheckBash(t *testing.T) {
	shell := []string{"Read", "Bash"}
	git := []string{"Read", "Bash(git status:*)", "Bash(git log:*)"}
	deny := []string{"TaskCreate", "Bash(git push:*)", "Bash(sudo:*)"}
	for _, c := range []struct {
		cmd   string
		allow []string
		want  bool
	}{
		{"go test ./...", shell, true},
		{"git push origin main", shell, false},
		{"go test ./... && git push", shell, false},
		{"echo $(git push)", shell, false},
		{"X=1 sudo ls", shell, false},
		{"git pushy", shell, true},
		{"echo hi > out.txt", shell, true},
		{"", shell, false},
		{"git status --short", git, true},
		{"cd app && git log -3 | head -5", git, true},
		{"git status 2>&1", git, true},
		{"git log 2>/dev/null", git, true},
		{"git log > notes.txt", git, false},
		{"git status; rm -rf x", git, false},
		{"npm test", git, false},
		{"ls", nil, true},
	} {
		if ok, why := CheckBash(c.cmd, c.allow, deny); ok != c.want || ok != (why == "") {
			t.Errorf("%q with %v: %v %q", c.cmd, c.allow, ok, why)
		}
	}
	if ok, _ := CheckBash("ls", nil, []string{"Bash"}); ok {
		t.Error("Bash in deny refuses everything")
	}
}
