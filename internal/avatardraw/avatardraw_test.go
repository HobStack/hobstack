package avatardraw

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"hobstack/internal/avatars"
	"hobstack/internal/mcp"
	"hobstack/internal/runner"
)

type fake struct {
	spec    runner.Spec
	done    func(runner.Outcome)
	stopped string
}

func (f *fake) Start(s runner.Spec, done func(runner.Outcome)) (*runner.Run, error) {
	f.spec, f.done = s, done
	return nil, nil
}
func (f *fake) Stop(id string) error { f.stopped = id; return nil }

type nobody struct{ mcp.Backend }

func (nobody) Resolve(string) (mcp.Caller, bool) { return mcp.Caller{}, false }

const variant = `{"name":"Owl","body_color":"#FFB340","eyes_color":"#14171c","parts":[{"role":"body","d":"M10 94C10 0 90 0 90 94z"},{"role":"detail","d":"M20 20h9v9z","color":"#ffffff"}],"eyes":[{"cx":38,"cy":50,"rx":5,"ry":8},{"cx":62,"cy":50,"rx":5,"ry":8}]}`

func start(t *testing.T) (*Manager, *fake, mcp.Backend, mcp.Caller, Drawing, func()) {
	t.Helper()
	f := &fake{}
	m := New(f, func(string) {}, "http://x", t.TempDir())
	var timeout func()
	m.after = func(_ time.Duration, fn func()) { timeout = fn }
	d, err := m.Start("a sleepy owl", nil, []string{"A=1"})
	if err != nil {
		t.Fatal(err)
	}
	b := m.Wrap(nobody{})
	c, ok := b.Resolve(m.list[0].token)
	if !ok || c.AvatarDrawID != d.ID {
		t.Fatalf("resolve: %+v", c)
	}
	return m, f, b, c, d, func() { timeout() }
}

func TestDraw(t *testing.T) {
	m, f, b, c, d, _ := start(t)
	if !strings.Contains(f.spec.Prompt, "a sleepy owl") || len(f.spec.Env) != 1 {
		t.Fatalf("%+v", f.spec)
	}
	if _, err := m.Start("another", nil, nil); err != ErrBusy {
		t.Fatalf("two at once: %v", err)
	}
	if _, err := b.DrawAvatars(c, json.RawMessage(`{"variants":[`+variant+`]}`)); err != nil {
		t.Fatal(err)
	}
	f.done(runner.Outcome{Status: "done"})
	got, _ := m.Get(d.ID)
	if got.Status != StatusReady || len(got.Variants) != 1 {
		t.Fatalf("%+v", got)
	}
	v := got.Variants[0]
	if v.Body != "#ffb340" || len(v.Parts) != 4 || v.Parts[2].Role != avatars.RoleEyes || v.EyeAt[1] != [2]float64{62, 50} || !avatars.IsOwn(v.ID) {
		t.Fatalf("%+v", v)
	}
	if left, _ := os.ReadDir(filepath.Dir(f.spec.Dir)); len(left) != 0 {
		t.Fatal("the run's folder stayed")
	}
	if _, ok := b.Resolve(m.list[0].token); ok {
		t.Fatal("the token works after the run")
	}
	// a change of it: the old drawing is in the turn
	if _, err := m.Start("bigger ears", &v.Shape, nil); err != nil || !strings.Contains(f.spec.Prompt, `class="eyes"`) || !strings.Contains(f.spec.Prompt, "bigger ears") {
		t.Fatalf("%v %s", err, f.spec.Prompt)
	}
}

func TestDrawRefuses(t *testing.T) {
	_, _, b, c, _, _ := start(t)
	bad := strings.NewReplacer(`"role":"body"`, `"role":"hat"`, `"#14171c"`, `"black"`, `M20 20h9v9z`, `<script>`).Replace(variant)
	_, err := b.DrawAvatars(c, json.RawMessage(`{"variants":[`+variant+`,`+bad+`]}`))
	if err == nil {
		t.Fatal("accepted")
	}
	for _, want := range []string{"variant 2", "role body", "#rrggbb", "SVG path"} {
		if !strings.Contains(err.Error(), want) {
			t.Errorf("no %q in %v", want, err)
		}
	}
	if strings.Contains(err.Error(), "variant 1") {
		t.Errorf("the good one is blamed: %v", err)
	}
	if _, err := b.DrawAvatars(mcp.Caller{}, nil); err == nil {
		t.Fatal("anyone can draw")
	}
}

func TestEnds(t *testing.T) {
	for want, end := range map[string]func(*fake, func()){
		"did not draw": func(f *fake, _ func()) { f.done(runner.Outcome{Status: "done"}) },
		"no claude":    func(f *fake, _ func()) { f.done(runner.Outcome{Status: "failed", Error: "no claude"}) },
		"too long":     func(f *fake, timeout func()) { timeout(); f.done(runner.Outcome{Status: "stopped"}) },
	} {
		m, f, _, _, d, timeout := start(t)
		end(f, timeout)
		if got, _ := m.Get(d.ID); got.Status != StatusFailed || !strings.Contains(got.Error, want) {
			t.Errorf("%s: %+v", want, got)
		}
	}
	m, f, _, _, d, _ := start(t)
	if err := m.Stop(d.ID); err != nil || f.stopped == "" {
		t.Fatal(err)
	}
	f.done(runner.Outcome{Status: "stopped"})
	if got, _ := m.Get(d.ID); got.Status != StatusStopped || got.Error != "" {
		t.Fatalf("%+v", got)
	}
}
