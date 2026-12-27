package gitwatch

import (
	"reflect"
	"testing"
)

func TestParseLsRemoteTags(t *testing.T) {
	out := "aaa\trefs/tags/v1.0\nbbb\trefs/tags/v1.1\nccc\trefs/tags/v1.1^{}\n\n"
	want := map[string]string{"v1.0": "aaa", "v1.1": "ccc"}
	if got := ParseLsRemoteTags(out); !reflect.DeepEqual(got, want) {
		t.Fatalf("got %v", got)
	}
}

func TestTagChanges(t *testing.T) {
	got := TagChanges(map[string]string{"v1.0": "a"}, map[string]string{"v1.0": "a", "v1.1": "c"})
	want := []Change{{Event: EventNewVersion, Branch: "v1.1", To: "c"}}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("new: %+v", got)
	}
	if got := TagChanges(map[string]string{"v1": "a"}, map[string]string{"v1": "b"}); len(got) != 1 || got[0].To != "b" {
		t.Fatalf("moved: %+v", got)
	}
	if got := TagChanges(map[string]string{"v1": "a"}, map[string]string{}); len(got) != 0 {
		t.Fatalf("deleted: %+v", got)
	}
}
