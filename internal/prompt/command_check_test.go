package prompt

import (
	"encoding/json"
	"slices"
	"strings"
	"testing"

	"hobstack/internal/orders"
	"hobstack/internal/store"
)

func TestDecide(t *testing.T) {
	d := Decision{Rules: store.DefaultCommandRules, Roots: []string{"/w/app"}}
	for cmd, want := range map[string]string{
		"git push origin main": " ", "git push -f": "ask git push --force", "git push && ssh host": "ask ssh",
		"rm -r src": "ask rm -rf", "rm -rf node_modules": " ", "sudo rm -rf dist": "block sudo", "ls": " ",
	} {
		if mode, prefix := d.Decide(cmd); mode+" "+prefix != want {
			t.Errorf("%q = %s %s, want %s", cmd, mode, prefix, want)
		}
	}
	d.Granted, d.Unblocked = []string{"git push --force"}, []string{"sudo"}
	for cmd, want := range map[string]string{"git push -f": "allow", "sudo ls": "allow", "ssh h": "ask", "git push -f && ssh h": "ask"} {
		if mode, _ := d.Decide(cmd); mode != want {
			t.Errorf("granted: %q = %s, want %s", cmd, mode, want)
		}
	}
	// allowing "git push" does not allow a forced one; a longer rule wins over a shorter Ask, never over a Block
	for _, c := range []struct {
		d         Decision
		cmd, want string
	}{
		{Decision{Rules: rules("git push", "ask", "git push --force", "ask"), Granted: []string{"git push"}}, "git push -f", "ask"},
		{Decision{Rules: rules("docker", "ask", "docker ps", "allow")}, "docker ps", "allow"},
		{Decision{Rules: rules("git", "block", "git status", "allow")}, "git status", "block"},
		{Decision{Rules: rules("git status", "allow", "git", "block")}, "git status", "block"},
		{Decision{Rules: rules("sudo", "block"), Granted: []string{"sudo"}}, "sudo ls", "block"},
	} {
		if mode, _ := c.d.Decide(c.cmd); mode != c.want {
			t.Errorf("%+v: %q = %s, want %s", c.d, c.cmd, mode, c.want)
		}
	}
}

func TestBackstopPrefixes(t *testing.T) {
	d := Decision{Rules: append(rules("docker", "ask", "docker ps", "allow", "rm -r", "block"), store.DefaultCommandRules...), Granted: []string{"scp"}}
	got := d.BackstopPrefixes()
	for p, want := range map[string]bool{"ssh": true, "sudo": true, "git push --force": true, "rm -r": true,
		"rm -rf": false, "rsync": false, "git clean": false, "docker": false, "scp": false, "git push": false} {
		if slices.Contains(got, p) != want {
			t.Errorf("%s in %v: want %v", p, got, want)
		}
	}
}

// what the user allowed is one exact command, also against claude's own deny list
func TestApprovedCommand(t *testing.T) {
	d := Decision{Rules: store.DefaultCommandRules, Approved: []string{"sudo ls /root", "ssh box uptime"}}
	for cmd, want := range map[string]string{"sudo ls /root": "allow", " ssh box uptime\n": "allow", "ssh box reboot": "ask", "ssh box uptime && ssh box reboot": "ask", "sudo rm x": "block"} {
		if mode, _ := d.Decide(cmd); mode != want {
			t.Errorf("%q = %s, want %s", cmd, mode, want)
		}
	}
	if got := d.BackstopPrefixes(); slices.Contains(got, "sudo") || slices.Contains(got, "ssh") || !slices.Contains(got, "scp") {
		t.Errorf("%v", got)
	}
	if p := LongCommandProblem("terraform apply", nil, store.DefaultCommandRules, nil, nil); p == "" {
		t.Error("terraform apply without the user's OK")
	}
	if p := LongCommandProblem("terraform apply", nil, store.DefaultCommandRules, nil, nil, "terraform apply"); p != "" {
		t.Error(p)
	}
}

func TestCheckCommand(t *testing.T) {
	raw, _ := json.Marshal(Decision{Rules: store.DefaultCommandRules})
	order, _ := json.Marshal(Decision{Rules: store.DefaultCommandRules, Order: orders.Read([]string{"dai push"}), Approved: []string{"git merge ok"}})
	input := func(cmd string) string {
		b, _ := json.Marshal(map[string]any{"tool_input": map[string]string{"command": cmd}})
		return string(b)
	}
	for _, c := range []struct {
		rules, in string
		code      int
		says      string
	}{
		{string(raw), input("git push"), 0, ""},
		{string(raw), input("git push -f"), 2, "approval"},
		{string(raw), input("sudo ls"), 2, "blocked"},
		{string(order), input("git push"), 0, ""},
		{string(order), input("git merge x && git push"), 2, `only for "dai push", and this command would also do a merge`},
		{string(order), input("git merge ok"), 0, ""}, // the user allowed this very command
		{"", input("ls"), 2, "could not read"},
		{string(raw), "{", 2, "could not read"},
	} {
		var out strings.Builder
		if code := CheckCommand(c.rules, strings.NewReader(c.in), &out); code != c.code || !strings.Contains(out.String(), c.says) {
			t.Errorf("%s: %d %q", c.in, code, out.String())
		}
	}
}
