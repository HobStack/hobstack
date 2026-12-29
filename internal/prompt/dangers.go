package prompt

import (
	"errors"
	"fmt"
	"slices"
	"strings"

	"hobstack/internal/store"
)

const (
	MinDangerText = 5
	MaxDangerText = 160
	MaxOwnDangers = 20 // on a level
)

// CheckDangers cleans a level's descriptions (0 = all projects) and returns every problem in one error. known: the
// ones the level inherits, whose mode it may change; anything else is the user's own and needs a text.
func CheckDangers(list, known []store.Danger) ([]store.Danger, error) {
	var out []store.Danger
	var problems []string
	keys, texts, own := map[string]bool{}, map[string]bool{}, 0
	for _, k := range known {
		texts[strings.ToLower(k.Text)] = true
	}
	for _, d := range list {
		d.Text = strings.Join(strings.Fields(d.Text), " ")
		name := d.Text
		if name == "" {
			name = d.Key
		}
		if d.Mode != store.CmdAllow && d.Mode != store.CmdAsk && d.Mode != store.CmdBlock {
			problems = append(problems, fmt.Sprintf("%q: the rule must be allow, ask or block", name))
		}
		if d.Key != "" && keys[d.Key] {
			problems = append(problems, fmt.Sprintf("%q appears twice", name))
		}
		keys[d.Key] = true
		if slices.ContainsFunc(known, func(k store.Danger) bool { return k.Key == d.Key }) {
			d.Text = ""
		} else {
			if d.Text == "" && strings.HasPrefix(d.Key, store.OwnDangerPrefix) {
				continue // a mode for a description that was removed from the level above
			}
			own++
			if d.Key != "" && !strings.HasPrefix(d.Key, store.OwnDangerPrefix) {
				problems = append(problems, fmt.Sprintf("%q is not a known description", d.Key))
			}
			if n := len([]rune(d.Text)); n < MinDangerText || n > MaxDangerText {
				problems = append(problems, fmt.Sprintf("%q: describe it in %d to %d characters", name, MinDangerText, MaxDangerText))
			}
			if texts[strings.ToLower(d.Text)] {
				problems = append(problems, fmt.Sprintf("%q is already in the list", name))
			}
			texts[strings.ToLower(d.Text)] = true
		}
		out = append(out, d)
	}
	if own > MaxOwnDangers {
		problems = append(problems, fmt.Sprintf("at most %d descriptions of your own", MaxOwnDangers))
	}
	if len(problems) > 0 {
		return nil, errors.New(strings.Join(problems, "; "))
	}
	return out, nil
}

// DangerTurn tells the agent what is risky here and what to do about it. It goes in the turn, not in the system prompt,
// so a change does not start new sessions. allowed: the exact commands the user always allows; approved: the ones
// allowed on this task or in this chat.
func DangerTurn(list []store.Danger, allowed, approved []string, onTask bool) string {
	lines := func(mode string) string {
		var b strings.Builder
		for _, d := range list {
			if d.Mode == mode {
				fmt.Fprintf(&b, "- %s: %s\n", d.Key, d.Text)
			}
		}
		return b.String()
	}
	ask, block := lines(store.CmdAsk), lines(store.CmdBlock)
	if ask == "" && block == "" {
		return ""
	}
	var b strings.Builder
	b.WriteString("Risky commands. Before you run a command, judge what it really does, in any language, framework or tool, also inside a script you wrote.\n")
	if ask != "" {
		b.WriteString("Needs the user's OK first:\n" + ask)
	}
	if block != "" {
		b.WriteString("Blocked here:\n" + block)
	}
	if ask != "" {
		b.WriteString("If a command does one of the first, do not run it, or the same thing in another form: call mcp__team__ask_permission with the exact command. ")
	}
	if block != "" {
		if onTask {
			b.WriteString("What is blocked you do another way; only if the task cannot be finished without it, call mcp__team__ask_permission for it too. ")
		} else {
			b.WriteString("What is blocked you do not run. ")
		}
	}
	b.WriteString("After asking, end your run: you are woken with the answer. Once allowed, run the command exactly as you sent it.\n" +
		"No permission needed, so do not ask, for anything the list does not describe, for what can be made again (installed dependencies, build output, caches, temporary files) " +
		"and for what you created yourself on this task, such as a throwaway database or container")
	if len(allowed) > 0 {
		b.WriteString(". The user always allows these commands here: " + strings.Join(allowed, ", "))
	}
	b.WriteString(".")
	if len(approved) > 0 {
		b.WriteString("\nAlready allowed by the user, exactly as written:\n- " + strings.Join(approved, "\n- "))
	}
	return b.String()
}
