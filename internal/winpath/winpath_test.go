package winpath

import (
	"path/filepath"
	"testing"
)

func TestFromBash(t *testing.T) {
	for in, want := range map[string]string{
		"/c/Users/x": "C:/Users/x", "/d": "D:/", "/c/": "C:/",
		"/tmp/x": "/tmp/x", "/cd/x": "/cd/x", "sub/x": "sub/x", "": "", `C:\x`: `C:\x`,
	} {
		if in != `C:\x` && in != "/tmp/x" && in != "/cd/x" && in != "sub/x" {
			want = filepath.FromSlash(want)
		}
		if got := fromBash(in); got != want {
			t.Errorf("%q = %q, want %q", in, got, want)
		}
	}
}
