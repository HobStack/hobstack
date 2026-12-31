package prompt

import (
	"io"
	"strings"
	"testing"
)

func TestCheckSkill(t *testing.T) {
	for in, want := range map[string]int{
		`{"tool_name":"Skill","tool_input":{"skill":"hobstack-library:notes"}}`: 0,
		`{"tool_name":"Skill","tool_input":{"skill":"notes"}}`:                  2,
		`{"tool_name":"Skill","tool_input":{"skill":"superpowers:x"}}`:          2,
		`{"tool_name":"Skill"}`: 2,
		`nonsense`:              2,
	} {
		if got := CheckSkill(strings.NewReader(in), io.Discard); got != want {
			t.Errorf("%s: %d, want %d", in, got, want)
		}
	}
}
