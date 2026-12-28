package web

import "testing"

func TestPlainLine(t *testing.T) {
	got := plainLine("**Which `my_db`?**\n\n- **Fast:** 2 * 3 * 4\n## See [the docs](https://x.y)")
	if want := "Which my_db? Fast: 2 * 3 * 4 See the docs"; got != want {
		t.Errorf("plainLine = %q, want %q", got, want)
	}
}
