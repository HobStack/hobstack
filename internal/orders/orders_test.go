package orders

import (
	"strings"
	"testing"
)

func TestRead(t *testing.T) {
	for _, c := range []struct{ said, unsaid string }{
		{"dai push", "merge tag release"},
		{"Fă push!", "merge tag release"},
		{"commit && push", "merge tag release"},
		{"commit", "push merge tag release"},
		{"da, comite, fără push", "push merge tag release"},
		{"merge și push", "tag release"},
		{"fa merge fara push", "push tag release"},
		{"push si tag", "merge release"},
		{"release", "merge"},
		{"commit, nu da push", "push merge tag release"},
		{"push la landing", "merge tag release"},
		{"fă merge", "push tag release"},
		{"push the release", "merge"},
		// no limit
		{"da", ""}, {"merge?", ""}, {"merge acum", ""}, {"fa sa merge", ""}, {"push in main", ""}, {"merge in prod", ""}, {"publică", ""}, {"ai dat push?", ""},
		{"fă push după ce repari testele care au picat azi", ""},
	} {
		if got := strings.Join(Read([]string{c.said}).Unsaid, " "); got != c.unsaid {
			t.Errorf("%q: %q, want %q", c.said, got, c.unsaid)
		}
	}
	if o := Read([]string{"dai push", "si merge, te rog"}); strings.Join(o.Unsaid, " ") != "tag release" || o.Text != "dai push / si merge, te rog" {
		t.Errorf("two messages: %+v", o)
	}
	if o := Read([]string{"dai push", "and then tidy up whatever is left of the old branch"}); o.Unsaid != nil {
		t.Errorf("a longer message lifts the limit: %+v", o)
	}
}

func TestExtra(t *testing.T) {
	push := Read([]string{"dai push"})
	for cmd, want := range map[string]string{
		"git push": "",
		"git add -A && git commit -m 'x' && git push":   "",
		"git checkout main && git merge feature":        "merge",
		"git -C /a/b merge --no-ff feature && git push": "merge",
		"bash -c 'git merge x'":                         "merge",
		"git merge --abort":                             "",
		"git push origin HEAD:main":                     "merge",
		"git push origin main:main":                     "",
		"git push origin main":                          "",
		"git tag":                                       "",
		"git tag -l 'v*'":                               "",
		"git tag -a v1.2.3 -m x":                        "tag",
		"git push --tags":                               "tag",
		"gh pr merge 12 --squash":                       "merge",
		"gh release create v1":                          "release",
		"git log --merges && echo git merge":            "",
	} {
		if got := push.Extra(cmd); got != want {
			t.Errorf("%s: %q, want %q", cmd, got, want)
		}
	}
	if got := Read([]string{"commit"}).Extra("git commit -m x && git push"); got != "push" {
		t.Errorf("only a commit was asked: %q", got)
	}
	if got := (Order{}).Extra("git merge x"); got != "" {
		t.Errorf("no order, no limit: %q", got)
	}
}
