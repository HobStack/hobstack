package prompt

import (
	"path"
	"regexp"
	"slices"
	"strings"

	"hobstack/internal/store"
)

// Commands HobStack runs by itself for an agent (run_long_command) must not get past what Claude Code would refuse, so
// only what can be checked with certainty passes; anything else the agent runs itself, with Bash.

// plainWord: a program's name or path, with nothing the shell would change.
var plainWord = regexp.MustCompile(`^[A-Za-z0-9_./~@+-]+$`)

// background: an & that is not part of && , >& or &>.
var background = regexp.MustCompile(`(^|[^&>])&([^&>]|$)`)

// longRefused: words that run other commands or belong to the shell's language, and git (its rules and hooks look at every call).
var longRefused = []string{"env", "xargs", "eval", "exec", "sudo", "su", "doas", "nohup", "timeout", "nice", "time", "command", "builtin",
	"watch", "source", ".", "osascript", "if", "then", "else", "elif", "fi", "for", "while", "until", "do", "done", "case", "function", "git"}

// longInterpreters: fine with a script, not with code on the command line.
var longInterpreters = []string{"bash", "sh", "zsh", "fish", "dash", "python", "python3", "node", "perl", "ruby", "php"}

// LongCommandProblem says why HobStack cannot run the command by itself ("" = it can). granted / unblocked: the
// prefixes the user allowed on the task; approved: the exact commands.
func LongCommandProblem(command string, tools []string, rules []store.CommandRule, granted, unblocked []string, approved ...string) string {
	const yourself = "; run it yourself with Bash"
	for _, s := range []string{"`", "$(", "<(", ">(", "<<", "\n", "\r"} {
		if strings.Contains(command, s) {
			return "it cannot be checked with " + strings.TrimSpace(strings.NewReplacer("\n", "several lines", "\r", "several lines").Replace(s)) +
				" in it: put longer logic in a script in your folder and run the script"
		}
	}
	if background.MatchString(command) {
		return "it must not go to the background with &: its end would not be seen"
	}
	// the same words without quotes and backslashes too: g"it" push is still git push
	plain := strings.NewReplacer(`"`, "", "'", "", `\`, "").Replace(command)
	var denied []string
	for _, p := range DenyPrefixes(rules, granted, unblocked...) {
		denied = append(denied, "Bash("+p+":*)")
	}
	d := Decision{Rules: rules, Granted: granted, Unblocked: unblocked, Approved: approved}
	if d.approved(command) {
		denied = nil
		plain = command
	}
	for _, c := range []string{command, plain} {
		if mode, _ := d.Decide(c); mode == store.CmdAsk || mode == store.CmdBlock || bashMatches(c, denied) {
			return "a command rule of this project (Ask or Block) covers it" + yourself + ", so the user can decide"
		}
		if bashMatches(c, denyFor(tools)) {
			return "it installs packages, which needs the user's OK" + yourself
		}
	}
	parts := splitCommand(command)
	if len(parts) == 0 {
		return "it is empty"
	}
	for _, part := range parts {
		words := strings.Fields(part)
		name := path.Base(words[0])
		if !plainWord.MatchString(words[0]) || slices.Contains(longRefused, name) {
			return "the part \"" + part + "\" cannot be checked for sure" + yourself
		}
		if slices.Contains(longInterpreters, name) {
			for _, w := range words[1:] {
				if !strings.HasPrefix(w, "-") {
					break
				}
				if strings.ContainsAny(w, "cer") && !strings.HasPrefix(w, "--") || w == "--eval" || w == "--print" {
					return "code on the command line of " + name + " cannot be checked: put it in a script in your folder and run the script"
				}
			}
		}
	}
	return ""
}
