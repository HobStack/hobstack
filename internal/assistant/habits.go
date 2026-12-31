package assistant

// habits.go: what the user and the agents do again and again, counted by HobStack from what is already saved (no model).
// The assistant reads it once a day (ideas.go), and with get_habits when the user asks what could be better.

import (
	"fmt"
	"net/url"
	"path"
	"regexp"
	"slices"
	"sort"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"hobstack/internal/gitcmd"
	"hobstack/internal/store"
)

const (
	habitDays     = 60  // how far back it looks
	habitProjects = 12  // the busiest ones in one digest; the others with get_habits
	habitMessages = 40  // of one project in the digest of all
	habitDeep     = 150 // of one project alone
	habitText     = 130 // characters of a message
	digestMax     = 90_000
)

// plainCommands: what every agent runs all the time; that they repeat says nothing.
var plainCommands = []string{"cd", "ls", "cat", "grep", "rg", "sed", "awk", "head", "tail", "echo", "printf", "find", "wc", "sort", "uniq", "test",
	"[", "pwd", "mkdir", "cp", "mv", "rm", "touch", "sleep", "which", "true", "false", "export", "set", "diff", "cut", "tr", "xargs", "tee", "chmod",
	"rmdir", "ln", "r", "timeout", "env", "sh", "bash", "zsh", "time", "nohup", "source", "read", "cmp", "basename", "dirname", "realpath", "exit", "break", "continue", "local", "return", "else", "elif", "esac", "case", "unset", "trap", "tar", "unzip", "zip",
	"for", "do", "done", "if", "then", "fi", "while", "kill", "pkill", "pgrep", "ps", "lsof", "file", "stat", "du", "date", "jq", "command", "wait"}

var plainGit = []string{"status", "diff", "log", "show", "branch", "rev-parse", "ls-files", "blame", "stash", "check-ignore", "grep", "ls-tree", "cat-file"}

var commandName = regexp.MustCompile(`^[A-Za-z][\w.-]+$`)

// commandKey: a command without what differs from one time to the next ("ssh web@10.0.0.4 docker compose"); "" = a plain one.
func commandKey(words []string) string {
	for len(words) > 0 && strings.Contains(words[0], "=") && !strings.HasPrefix(words[0], "-") { // NAME=value before it
		words = words[1:]
	}
	if len(words) == 0 {
		return ""
	}
	name := path.Base(words[0])
	if name == "timeout" && len(words) > 2 { // what it runs is the command
		return commandKey(words[2:])
	}
	if slices.Contains([]string{"sh", "bash", "zsh"}, name) && len(words) > 1 && !strings.HasPrefix(words[1], "-") {
		return cut("sh "+words[1], 90)
	}
	if slices.Contains(plainCommands, name) || !commandName.MatchString(name) {
		return ""
	}
	args := []string{}
	for _, w := range words[1:] {
		if !strings.HasPrefix(w, "-") && w != "" && !strings.ContainsAny(w, "\n%$") {
			args = append(args, w)
		}
	}
	keep := 2
	switch name {
	case "seq", "mktemp", "df", "xxd":
		return ""
	case "curl", "wget": // which address
		i := slices.IndexFunc(args, func(a string) bool { return strings.HasPrefix(a, "http") })
		if i < 0 {
			return ""
		}
		u, err := url.Parse(args[i])
		if err != nil {
			return ""
		}
		args = []string{u.Scheme + "://" + u.Host}
	case "python", "python3", "node", "php", "ruby", "perl": // a script by name; code on the command line says nothing
		if len(args) == 0 || strings.ContainsAny(args[0], " ;(") {
			return ""
		}
	case "docker", "docker-compose", "podman": // what runs in the container
		if slices.Contains(args, "exec") {
			keep = 5
		}
	case "git":
		if len(args) == 0 || slices.Contains(plainGit, args[0]) {
			return ""
		}
		if args[0] != "push" {
			keep = 1 // the message, the files
		}
	case "ssh":
		if len(args) > 1 { // the computer, and what runs there
			return cut("ssh "+args[0]+" "+strings.Join(strings.Fields(strings.Join(args[1:], " ")), " "), 90)
		}
	case "scp", "rsync":
		// between folders of this computer it is a copy; what matters is what reaches another one
		i := slices.IndexFunc(args, func(a string) bool { return strings.Contains(a, ":") })
		if i < 0 {
			return ""
		}
		args = []string{"…", args[i]}
	}
	return cut(strings.Join(append([]string{name}, args[:min(keep, len(args))]...), " "), 90)
}

// topCommands: the commands that repeat, grouped by commandKey, the most frequent first.
func topCommands(list []store.Counted, max int) []store.Counted {
	n := map[string]int{}
	for _, c := range list {
		seen := map[string]bool{}
		for _, words := range gitcmd.Commands(c.Text) {
			if k := commandKey(words); k != "" && !seen[k] {
				seen[k] = true
				n[k] += c.Count
			}
		}
	}
	var out []store.Counted
	for k, count := range n {
		if count > 2 {
			out = append(out, store.Counted{Text: k, Count: count})
		}
	}
	sort.Slice(out, func(i, j int) bool {
		return out[i].Count > out[j].Count || out[i].Count == out[j].Count && out[i].Text < out[j].Text
	})
	return out[:min(max, len(out))]
}

// sameWords: messages that say the same thing in the same words are one line with a count; the order stays.
func sameWords(list []string) []store.Counted {
	var out []store.Counted
	at := map[string]int{}
	for _, t := range list {
		t = strings.Join(strings.Fields(t), " ")
		if t == "" || strings.HasPrefix(t, "You may now run ") { // HobStack's own note after an approval
			continue
		}
		key := strings.ToLower(strings.TrimRight(t, " .!?"))
		if i, ok := at[key]; ok {
			out[i].Count++
			continue
		}
		at[key] = len(out)
		out = append(out, store.Counted{Text: cut(t, habitText), Count: 1})
	}
	return out
}

// shortWords: the words that come back in the user's short messages, where a request said each time in other words ("push it",
// "commit and push please") still shows, with how many messages and projects have it. list: the messages by project.
func shortWords(list map[string][]string, max int) []string {
	type word struct {
		text     string
		messages int
		projects map[string]int
	}
	all := map[string]*word{}
	for project, msgs := range list {
		for _, t := range msgs {
			if len(strings.Fields(t)) > 12 || strings.HasPrefix(t, "You may now run ") {
				continue
			}
			seen := map[string]bool{}
			for _, w := range strings.FieldsFunc(strings.ToLower(t), func(r rune) bool { return !unicode.IsLetter(r) && r != '-' }) {
				if w = strings.Trim(w, "-"); utf8.RuneCountInString(w) < 4 || seen[w] {
					continue
				}
				seen[w] = true
				if all[w] == nil {
					all[w] = &word{text: w, projects: map[string]int{}}
				}
				all[w].messages++
				all[w].projects[project]++
			}
		}
	}
	var words []*word
	for _, w := range all {
		if w.messages > 3 {
			words = append(words, w)
		}
	}
	sort.Slice(words, func(i, j int) bool {
		return words[i].messages > words[j].messages || words[i].messages == words[j].messages && words[i].text < words[j].text
	})
	var out []string
	for _, w := range words[:min(max, len(words))] {
		top, n := "", 0
		for p, c := range w.projects {
			if c > n || c == n && p < top {
				top, n = p, c
			}
		}
		out = append(out, fmt.Sprintf("%s: %d messages in %d projects, most in %s (%d)", w.text, w.messages, len(w.projects), top, n))
	}
	return out
}

func writeCounted(b *strings.Builder, title string, list []store.Counted) {
	if len(list) == 0 {
		return
	}
	b.WriteString(title + ":\n")
	for _, c := range list {
		b.WriteString("- " + strings.Join(strings.Fields(cut(c.Text, 200)), " "))
		if c.Count > 1 {
			fmt.Fprintf(b, " (%d times)", c.Count)
		}
		b.WriteString("\n")
	}
}

// habitsOf: one project's digest: what was asked and done, then what is already set up there.
func (m *Manager) habitsOf(p store.Project, messages int) (string, error) {
	h, err := m.d.DB.Habits(p.ID, m.now().AddDate(0, 0, -habitDays), messages)
	if err != nil {
		return "", err
	}
	var b strings.Builder
	fmt.Fprintf(&b, "## %s (id %d)\n", p.Name, p.ID)
	writeCounted(&b, "What the user wrote to its leads, the newest first", sameWords(h.Messages))
	writeCounted(&b, "Why the user sent work back", sameWords(h.SentBack))
	writeCounted(&b, "Tasks, the newest first", sameWords(h.Tasks[:min(len(h.Tasks), messages/2)]))
	writeCounted(&b, "Commands the agents ran often", topCommands(h.Commands, 15))
	writeCounted(&b, "What the agents asked approval for", h.Approvals)
	writeCounted(&b, "Failed runs", h.Failures)
	have, err := m.already(p)
	if err != nil {
		return "", err
	}
	b.WriteString("Already set up there:\n" + have)
	return b.String(), nil
}

// already: what the project has, so nothing is suggested twice.
func (m *Manager) already(p store.Project) (string, error) {
	var b strings.Builder
	line := func(what string, list []string) {
		if len(list) == 0 {
			list = []string{"none"}
		}
		b.WriteString("- " + what + ": " + strings.Join(list, "; ") + "\n")
	}
	state := func(on bool) string {
		if on {
			return ""
		}
		return " (off)"
	}
	hooks, err := m.d.DB.ListHooks(p.ID)
	if err != nil {
		return "", err
	}
	var list []string
	for _, h := range hooks {
		list = append(list, fmt.Sprintf("%s [%s, %s]%s", h.Name, h.Event, h.Action, state(h.Enabled)))
	}
	line("Hooks", list)
	recurring, err := m.d.DB.ListRecurring(p.ID)
	if err != nil {
		return "", err
	}
	list = nil
	for _, r := range recurring {
		list = append(list, r.Title+state(r.Enabled))
	}
	line("Recurring tasks", list)
	installs, err := m.d.DB.EffectiveInstalls(p.ID)
	if err != nil {
		return "", err
	}
	items, err := m.d.DB.ListLibraryItems("")
	if err != nil {
		return "", err
	}
	list = nil
	var off []string
	for _, it := range items {
		name := strings.ToLower(kindLabel(it.Kind)) + " " + it.Name
		if slices.ContainsFunc(installs, func(in store.LibraryInstall) bool { return in.ItemID == it.ID && in.Enabled }) {
			list = append(list, name)
		} else {
			off = append(off, name)
		}
	}
	line("Skills, tools and MCP servers", list)
	line("In the Library, not on here", off)
	memory, err := m.d.DB.ListMemory(p.ID, false)
	if err != nil {
		return "", err
	}
	list = nil
	for _, e := range memory {
		if e.Kind != store.MemoryKindCode && len(list) < 25 {
			list = append(list, e.Key+" = "+e.Summary)
		}
	}
	line("In its memory", list)
	return b.String(), nil
}

// habitsText: the digest of the given projects, cut to a size a run can read, then what is known and what was suggested.
func (m *Manager) habitsText(projects []int64, messages int) (string, error) {
	var b strings.Builder
	var left []string
	n := 0
	if len(projects) > 1 {
		said := map[string][]string{}
		for _, id := range projects {
			p, err := m.d.DB.GetProject(id)
			if err != nil {
				continue
			}
			h, err := m.d.DB.UserMessages(id, m.now().AddDate(0, 0, -habitDays), 1000)
			if err != nil {
				return "", err
			}
			said[p.Name] = h
		}
		if words := shortWords(said, 80); len(words) > 0 {
			b.WriteString("## Words in the user's short messages, in every project together\n- " + strings.Join(words, "\n- ") + "\n\n")
		}
	}
	for _, id := range projects {
		p, err := m.d.DB.GetProject(id)
		if err != nil {
			continue
		}
		if n >= habitProjects || b.Len() > digestMax {
			left = append(left, p.Name)
			continue
		}
		n++
		text, err := m.habitsOf(p, messages)
		if err != nil {
			return "", err
		}
		b.WriteString(text + "\n")
	}
	if len(left) > 0 {
		b.WriteString("Also active, read them with get_habits: " + strings.Join(left, ", ") + "\n\n")
	}
	known, err := m.knownText()
	if err != nil {
		return "", err
	}
	past, err := m.pastIdeas()
	if err != nil {
		return "", err
	}
	return redactText(b.String() + known + past), nil
}

// getHabits is the get_habits tool.
func (m *Manager) getHabits(args map[string]any) (string, error) {
	if v, ok := args["project"]; ok && v != nil && v != "" {
		p, err := m.findProject(v)
		if err != nil {
			return "", err
		}
		return m.habitsText([]int64{p.ID}, habitDeep)
	}
	active, err := m.d.DB.ActiveProjects(m.now().Add(-30 * 24 * time.Hour))
	if err != nil {
		return "", err
	}
	return m.habitsText(active, habitMessages)
}

func tooLong(s string, max int) bool { return utf8.RuneCountInString(s) > max }
