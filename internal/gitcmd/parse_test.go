package gitcmd

import (
	"reflect"
	"testing"
)

func norm(in []Invocation) []Invocation {
	for i := range in {
		if len(in[i].Args) == 0 {
			in[i].Args = nil
		}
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
		got := Parse(c.cmd, "/r")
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
