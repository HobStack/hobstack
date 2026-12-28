// Package avatars holds what the agents' drawn avatars are made of: the built-in shapes, the user's own ones (an uploaded SVG or
// one drawn by Claude, taken apart into checked paths) and the avatar a new project's lead starts with. An avatar is the text
// "bot:<shape>:<body #rrggbb>:<eyes #rrggbb>"; the pages draw it (static/js/bot.js).
package avatars

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"math"
	"math/rand/v2"
	"regexp"
	"slices"
	"strings"
)

// Builtin: the symbols of static/agent-shapes.svg (a test in web compares them).
var Builtin = []string{"antenna", "terminal", "triangle", "hexagon", "diamond", "capsule", "tv", "octagon", "dome", "cloud", "droplet", "flame",
	"star", "apple-leaf", "mushroom", "crescent", "pebble", "flower", "cat", "bunny", "bear", "fox", "frog", "owl", "chick", "octopus", "bat",
	"ghost", "crown", "wizard", "headphones", "mug", "rocket", "heart", "acorn", "speech"}

// leadBodies: the body colors a new lead gets: the recommended, muted ones (bot-logic.js SOFT_COLORS); all are light
// enough for dark eyes and seen on a dark page
var leadBodies = []string{"#d0b380", "#dfaa8d", "#e4a5a4", "#dca4c1", "#c6aadc", "#a9b4e8", "#88c0e1", "#85c7b2", "#acc08c"}

const leadEyes = "#14171c"

var (
	valueRe = regexp.MustCompile(`^bot:([a-z0-9-]{1,30}):(#[0-9a-f]{6}):(#[0-9a-f]{6})$`)
	ownRe   = regexp.MustCompile(`^my-[0-9a-f]{12}$`)
)

// ShapeOf: the shape of an avatar's value, or "" when it is not a drawn avatar
func ShapeOf(value string) string {
	if m := valueRe.FindStringSubmatch(value); m != nil {
		return m[1]
	}
	return ""
}

// IsOwn: a shape the user added (a row in avatar_shapes), not a built-in one
func IsOwn(shape string) bool { return ownRe.MatchString(shape) }

// ForLead picks the avatar of a new project's lead: a shape and a color the other agents (used = their avatars) have the least.
func ForLead(used []string) string {
	shapes, bodies := map[string]int{}, map[string]int{}
	for _, v := range used {
		if m := valueRe.FindStringSubmatch(v); m != nil {
			shapes[m[1]]++
			bodies[m[2]]++
		}
	}
	return "bot:" + rarest(Builtin, shapes) + ":" + rarest(leadBodies, bodies) + ":" + leadEyes
}

func rarest(list []string, count map[string]int) string {
	var best []string
	for _, v := range list {
		if len(best) == 0 || count[v] < count[best[0]] {
			best = best[:0]
		}
		if len(best) == 0 || count[v] == count[best[0]] {
			best = append(best, v)
		}
	}
	return best[rand.IntN(len(best))]
}

// ---- the user's own shapes ----

const (
	RoleBody   = "body"   // takes the body's color
	RoleEyes   = "eyes"   // takes the eyes' color; follows the cursor and blinks
	RoleDetail = "detail" // keeps its own colors, moves with the body

	MaxParts = 80
	MaxPath  = 100_000 // characters of all paths together
	MaxEyes  = 4
	MaxOwn   = 100
	MaxName  = 40
)

// Part is one path of a shape, in a 100 x 100 drawing after its matrix.
type Part struct {
	Role   string    `json:"role"`
	D      string    `json:"d"`
	M      []float64 `json:"m,omitempty"`      // [a b c d e f]; empty = as it is
	Fill   string    `json:"fill,omitempty"`   // "#rrggbb" or "" = none; for body and eyes only whether it is filled counts
	Stroke string    `json:"stroke,omitempty"` // as Fill
	Width  float64   `json:"width,omitempty"`  // the stroke's
	Even   bool      `json:"even,omitempty"`   // fill-rule evenodd
}

// Shape: an own shape. EyeAt = the middle of each eye, where the pages draw the happy and the sleeping ones.
type Shape struct {
	ID    string       `json:"id"`
	Name  string       `json:"name"`
	Parts []Part       `json:"parts"`
	EyeAt [][2]float64 `json:"eyeAt"`
}

var (
	pathRe  = regexp.MustCompile(`^[Mm][MmLlHhVvCcSsQqTtAaZz0-9eE+\-., ]*$`)
	colorRe = regexp.MustCompile(`^#[0-9a-f]{6}$`)
	spaces  = regexp.MustCompile(`\s+`)
)

// Clean checks a shape and gives it its id (from its content, so the same drawing twice is one shape). Every problem is in the
// error. Nothing but paths, numbers and plain colors passes: no element, no address, no style.
func Clean(s *Shape) error {
	var bad []string
	add := func(format string, a ...any) { bad = append(bad, fmt.Sprintf(format, a...)) }
	s.Name = strings.TrimSpace(spaces.ReplaceAllString(s.Name, " "))
	if n := len([]rune(s.Name)); n == 0 || n > MaxName {
		add("name: 1-%d characters", MaxName)
	}
	if len(s.Parts) == 0 || len(s.Parts) > MaxParts {
		add("a shape has 1-%d parts, this one has %d", MaxParts, len(s.Parts))
	}
	size, body := 0, false
	for i := range s.Parts {
		p := &s.Parts[i]
		p.D = strings.TrimSpace(spaces.ReplaceAllString(p.D, " "))
		size += len(p.D)
		body = body || p.Role != RoleEyes
		if !slices.Contains([]string{RoleBody, RoleEyes, RoleDetail}, p.Role) {
			add("part %d: role is body, eyes or detail", i+1)
		}
		if !pathRe.MatchString(p.D) {
			add("part %d: not an SVG path", i+1)
		}
		if len(p.M) != 0 && len(p.M) != 6 || !finite(p.M...) {
			add("part %d: the matrix has 6 numbers", i+1)
		}
		for _, c := range []*string{&p.Fill, &p.Stroke} {
			*c = strings.ToLower(*c)
			if *c != "" && !colorRe.MatchString(*c) {
				add("part %d: colors are #rrggbb", i+1)
			}
		}
		if p.Fill == "" && p.Stroke == "" {
			add("part %d: nothing to see, it has neither fill nor stroke", i+1)
		}
		if !finite(p.Width) || p.Width < 0 {
			add("part %d: the stroke's width is a positive number", i+1)
		}
	}
	if size > MaxPath {
		add("the drawing is too detailed: %d KB of paths, at most %d", size/1000, MaxPath/1000)
	}
	if len(s.Parts) > 0 && !body {
		add("the shape has only eyes; mark at least one part as body")
	}
	if len(s.EyeAt) > MaxEyes {
		add("at most %d eyes", MaxEyes)
	}
	for _, e := range s.EyeAt {
		if !finite(e[0], e[1]) || e[0] < 0 || e[0] > 100 || e[1] < 0 || e[1] > 100 {
			add("the eyes are inside the 100 x 100 drawing")
			break
		}
	}
	if len(bad) > 0 {
		if len(bad) > 8 {
			bad = append(bad[:8], fmt.Sprintf("and %d more", len(bad)-8))
		}
		return fmt.Errorf("%s", strings.Join(bad, "; "))
	}
	if s.EyeAt == nil {
		s.EyeAt = [][2]float64{}
	}
	raw, err := json.Marshal([]any{s.Parts, s.EyeAt})
	if err != nil {
		return err
	}
	sum := sha256.Sum256(raw)
	s.ID = "my-" + hex.EncodeToString(sum[:6])
	return nil
}

func finite(v ...float64) bool {
	for _, x := range v {
		if math.IsNaN(x) || math.Abs(x) > 1e6 {
			return false
		}
	}
	return true
}
