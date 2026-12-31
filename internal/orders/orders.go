// Package orders: a short order of the user ("push it", "commit && push") is that action and nothing more. Pure logic: it reads
// which git steps the order names, and says which other step a command would take. The git words are the same in every
// language; a longer request, or one that names none of them, limits nothing: there the agent judges (prompt.OrderLine).
package orders

import (
	"regexp"
	"slices"
	"strings"
	"unicode"

	"hobstack/internal/cmdmatch"
)

// Order: the steps the user's order left out, and its words.
type Order struct {
	Text   string   `json:"text,omitempty"`
	Unsaid []string `json:"unsaid,omitempty"` // of steps; empty = no limit
}

const maxWords = 6

// the steps that are told apart; committing is not one: a push may need it, and it stays on this computer
var steps = []string{"push", "merge", "tag", "release"}

var (
	wordRe  = map[string]*regexp.Regexp{"commit": regexp.MustCompile(`^com+it|^comite`), "push": regexp.MustCompile(`^(git-?)?push`), "merge": regexp.MustCompile(`^merg(e|uie|uit|ed|ing)`), "tag": regexp.MustCompile(`^tag`), "release": regexp.MustCompile(`^releas`)}
	mergeGo = regexp.MustCompile(`^merge(-|$|uie|d$|ul$)`)
	// where work ends up, or a word for the whole way there: any step may be part of it
	wideRe  = regexp.MustCompile(`^(main|master|prod|production|productie|producție|live|deploy|public|publish|site|pr|prs|ship)`)
	no      = []string{"fara", "fără", "no", "not", "without", "nu", "dont", "don't", "never", "skip"}
	helpers = []string{"da", "dai", "face", "fa", "fă", "do", "a", "the"}
)

// Read: the order in what the user wrote for this work, all of it. Only when every message is short and at least one names a
// step or refuses one.
func Read(messages []string) Order {
	named, refused := map[string]bool{}, map[string]bool{}
	var texts []string
	order := false
	for _, m := range messages {
		if m = strings.TrimSpace(m); m == "" {
			continue
		}
		words := strings.FieldsFunc(strings.ToLower(m), func(r rune) bool { return !unicode.IsLetter(r) && r != '-' && r != '\'' })
		if len(words) > maxWords || strings.HasSuffix(m, "?") {
			return Order{}
		}
		for i, w := range words {
			if wideRe.MatchString(w) {
				return Order{}
			}
			for step, re := range wordRe {
				if !re.MatchString(w) || step == "merge" && !mergeGo.MatchString(w) {
					continue
				}
				before := i - 1
				if before > 0 && slices.Contains(helpers, words[before]) { // "nu da push"
					before--
				}
				if before >= 0 && slices.Contains(no, words[before]) {
					refused[step] = true
				} else {
					named[step] = true
					// "fă merge" is the git step, "merge" alone may be "it works"
					order = order || step != "merge" || i > 0 && slices.Contains([]string{"fa", "fă", "do", "dai", "git"}, words[i-1])
				}
			}
		}
		texts = append(texts, m)
	}
	if named["release"] { // a release is a tag that is pushed
		named["tag"], named["push"] = true, true
	}
	if len(refused) == 0 && !order {
		return Order{}
	}
	o := Order{Text: strings.Join(texts, " / ")}
	for _, s := range steps {
		if refused[s] || !named[s] {
			o.Unsaid = append(o.Unsaid, s)
		}
	}
	return o
}

// Extra: the step of the command that the order left out; "" = none.
func (o Order) Extra(command string) string {
	if len(o.Unsaid) == 0 {
		return ""
	}
	for _, c := range cmdmatch.Split(command, nil) {
		for _, step := range stepsOf(c.Words()) {
			if slices.Contains(o.Unsaid, step) {
				return step
			}
		}
	}
	return ""
}

func stepsOf(w []string) []string {
	if len(w) < 2 {
		return nil
	}
	has := func(flags ...string) bool {
		return slices.ContainsFunc(w[2:], func(a string) bool { return slices.Contains(flags, a) })
	}
	switch w[0] + " " + w[1] {
	case "git merge":
		if !has("--abort", "--quit") {
			return []string{"merge"}
		}
	case "git push":
		if has("--dry-run", "-n") {
			return nil
		}
		out := []string{"push"}
		if has("--tags", "--follow-tags", "--mirror") || slices.ContainsFunc(w[2:], func(a string) bool { return strings.Contains(a, "refs/tags/") }) {
			out = append(out, "tag")
		}
		for _, a := range w[2:] { // feature:main puts a branch into the main one
			from, to, two := strings.Cut(strings.TrimPrefix(a, "+"), ":")
			to = strings.TrimPrefix(to, "refs/heads/")
			if two && (to == "main" || to == "master") && strings.TrimPrefix(from, "refs/heads/") != to {
				out = append(out, "merge")
			}
		}
		return out
	case "git tag":
		if len(w) > 2 && !has("-l", "--list", "-n", "--contains", "--points-at", "--merged", "--no-merged", "--sort", "-v", "--verify") &&
			!strings.HasPrefix(w[2], "--sort=") {
			return []string{"tag"}
		}
	case "gh pr", "glab mr":
		if len(w) > 2 && w[2] == "merge" {
			return []string{"merge"}
		}
	case "gh release", "glab release":
		if len(w) > 2 && w[2] == "create" {
			return []string{"release"}
		}
	}
	return nil
}
