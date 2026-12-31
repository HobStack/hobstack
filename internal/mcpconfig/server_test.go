package mcpconfig

import (
	"strings"
	"testing"
)

func TestSuggestName(t *testing.T) {
	cases := map[string]string{
		"io.github.friendlygeorge/docker-mcp-server": "docker-mcp-server",
		"io.github.x/My_Server.v2!":                  "my-server-v2",
		"io.github.0nork/0nMCP":                      "mcp-0nmcp",
		"plain":                                      "plain",
		"a/--Weird--":                                "weird",
		"a/" + strings.Repeat("abcde", 10):           strings.Repeat("abcde", 8),
		"a/" + strings.Repeat("x", 39) + "_y":        strings.Repeat("x", 39),
		"a/!!!":                                      "mcp",
		"a/x":                                        "mcp-x",
		"a/team":                                     "team-mcp",
		"a/Team":                                     "team-mcp",
	}
	for in, want := range cases {
		if got := SuggestName(in); got != want {
			t.Errorf("SuggestName(%q) = %q, want %q", in, got, want)
		}
	}
}
