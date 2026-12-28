package avatars

import (
	"strings"
	"testing"
)

func TestForLead(t *testing.T) {
	seen := map[string]bool{}
	var used []string
	for range Builtin {
		v := ForLead(used)
		shape := ShapeOf(v)
		if shape == "" || seen[shape] {
			t.Fatalf("%q after %v", v, used)
		}
		seen[shape] = true
		used = append(used, v)
	}
	if ShapeOf(ForLead(used)) == "" { // all taken once: they start again
		t.Fatal("no avatar when every shape is used")
	}
	// the colors go round too
	bodies := map[string]bool{}
	for _, v := range used[:len(leadBodies)] {
		bodies[strings.Split(v, ":")[2]] = true
	}
	if len(bodies) != len(leadBodies) {
		t.Fatalf("%d colors in the first %d leads", len(bodies), len(leadBodies))
	}
}

func good() Shape {
	return Shape{Name: "  My  bot ", Parts: []Part{{Role: "body", D: "M10 10 h80 v80\n h-80z", Fill: "#FFB340", M: []float64{1, 0, 0, 1, 0, 0}},
		{Role: "eyes", D: "M30 40a5 8 0 1 0 10 0a5 8 0 1 0 -10 0z", Fill: "#000000"}}, EyeAt: [][2]float64{{35, 40}}}
}

func TestClean(t *testing.T) {
	a := good()
	if err := Clean(&a); err != nil || !IsOwn(a.ID) || a.Name != "My bot" || a.Parts[0].Fill != "#ffb340" {
		t.Fatalf("%v %+v", err, a)
	}
	b := good()
	b.Name = "Other"
	if Clean(&b); b.ID != a.ID {
		t.Fatal("the same drawing got two ids")
	}
	for want, change := range map[string]func(*Shape){
		"name":       func(s *Shape) { s.Name = " " },
		"parts":      func(s *Shape) { s.Parts = nil },
		"role":       func(s *Shape) { s.Parts[0].Role = "hat" },
		"SVG path":   func(s *Shape) { s.Parts[0].D = `M0 0"/><script>alert(1)</script>` },
		"matrix":     func(s *Shape) { s.Parts[0].M = []float64{1, 2} },
		"#rrggbb":    func(s *Shape) { s.Parts[0].Fill = "url(http://x)" },
		"nothing":    func(s *Shape) { s.Parts[0].Fill = "" },
		"width":      func(s *Shape) { s.Parts[0].Width = -1 },
		"detailed":   func(s *Shape) { s.Parts[0].D = "M" + strings.Repeat("1 ", MaxPath) },
		"only eyes":  func(s *Shape) { s.Parts = s.Parts[1:] },
		"at most":    func(s *Shape) { s.EyeAt = make([][2]float64, 5) },
		"are inside": func(s *Shape) { s.EyeAt[0][0] = 400 },
	} {
		s := good()
		change(&s)
		if err := Clean(&s); err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("want %q: %v", want, err)
		}
	}
}
