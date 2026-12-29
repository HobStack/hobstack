package web

import (
	"testing"

	"hobstack/internal/appprefs"
)

// An icon closed until the next start shows no bubble, whatever the setting says: the words go to a system notification.
func TestBubbleShownOnlyWithTheIcon(t *testing.T) {
	root := t.TempDir()
	on, closed := true, false
	if err := appprefs.Update(root, func(p *appprefs.Prefs) { p.Floating = &on }); err != nil {
		t.Fatal(err)
	}
	s := &Server{app: &appControl{root: root}}
	s.SetFloating(FloatingButton{Supported: true, Closed: func() bool { return closed }})
	if !s.bubbleShown() {
		t.Fatal("the icon is on screen: its bubble shows the words")
	}
	closed = true
	if s.bubbleShown() {
		t.Fatal("the icon is closed: nobody would see its bubble")
	}
}
