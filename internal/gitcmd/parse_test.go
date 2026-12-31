package gitcmd

import (
	"path/filepath"
	"reflect"
	"testing"
)

func norm(in []Invocation) []Invocation {
	for i := range in {
		if len(in[i].Args) == 0 {
			in[i].Args = nil
		}
		in[i].Dir = filepath.ToSlash(in[i].Dir) // Windows
	}
	return in
}

func TestParseChain(t *testing.T) {
	got := norm(Parse(`npm test && git commit -m x; git push`, "/r"))
	want := []Invocation{{Sub: "commit", Dir: "/r", Args: []string{"-m", "x"}}, {Sub: "push", Dir: "/r"}}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("got %#v, want %#v", got, want)
	}
}

func TestParseQuoted(t *testing.T) {
	got := norm(Parse(`FOO=1 git commit -m "a && b"`, "/r"))
	want := []Invocation{{Sub: "commit", Dir: "/r", Args: []string{"-m", "a && b"}}}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("got %#v, want %#v", got, want)
	}
	got = norm(Parse(`git commit -m 'it'"'"'s; fine'`, "/r"))
	if len(got) != 1 || got[0].Args[1] != "it's; fine" {
		t.Fatalf("single quotes: %#v", got)
	}
}

func TestParseCdAndC(t *testing.T) {
	cases := []struct {
		cmd, dir, sub string
	}{
		{`cd sub && git push`, "/r/sub", "push"},
		{`git -C ../o push`, "/o", "push"},
		{`git -c a=b --no-pager push`, "/r", "push"},
		{`cd /abs; git commit -am x`, "/abs", "commit"},
		{`/usr/bin/git push`, "/r", "push"},
	}
	for _, c := range cases {
		got := norm(Parse(c.cmd, "/r"))
		if len(got) != 1 || got[0].Dir != c.dir || got[0].Sub != c.sub {
			t.Errorf("%s: got %#v", c.cmd, got)
		}
	}
}

func TestParseNotGit(t *testing.T) {
	for _, cmd := range []string{"echo git push", "gitk", "grep git x", `echo "git push"`} {
		if got := Parse(cmd, "/r"); len(got) != 0 {
			t.Errorf("%s: got %#v", cmd, got)
		}
	}
}

// redirections are not arguments; subshells and groups are seen through; heredoc bodies are not commands
func TestParseRedirections(t *testing.T) {
	cases := []struct {
		cmd  string
		args []string
	}{
		{`git push 2>&1 | tail -5`, nil},
		{`git push origin main 2>&1`, []string{"origin", "main"}},
		{`git push > out.txt`, nil},
		{`git push origin main >/tmp/o.txt 2>/dev/null`, []string{"origin", "main"}},
		{`git push &> log.txt`, nil},
		{`git push origin main >> log 2>&1 && echo ok`, []string{"origin", "main"}},
		{`git push origin main < /dev/null`, []string{"origin", "main"}},
	}
	for _, c := range cases {
		got := norm(Parse(c.cmd, "/r"))
		if len(got) != 1 || got[0].Sub != "push" || !reflect.DeepEqual(got[0].Args, c.args) {
			t.Errorf("%s: %#v", c.cmd, got)
		}
	}
}

func TestParseSubshell(t *testing.T) {
	for _, cmd := range []string{`(cd sub && git push)`, `{ cd sub; git push; }`} {
		got := norm(Parse(cmd, "/r"))
		if len(got) != 1 || got[0].Sub != "push" || got[0].Dir != "/r/sub" {
			t.Errorf("%s: %#v", cmd, got)
		}
	}
}

func TestParseHeredoc(t *testing.T) {
	cmd := "git commit -F - <<'EOF'\nfix it\ngit push origin main\nEOF\necho done"
	got := norm(Parse(cmd, "/r"))
	if len(got) != 1 || got[0].Sub != "commit" || !reflect.DeepEqual(got[0].Args, []string{"-F", "-"}) {
		t.Fatalf("%#v", got)
	}
	got = norm(Parse("cat <<-END > f\n\tgit push\n\tEND\ngit push", "/r"))
	if len(got) != 1 || got[0].Sub != "push" {
		t.Fatalf("<<-: %#v", got)
	}
}
