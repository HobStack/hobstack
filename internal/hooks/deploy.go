package hooks

import (
	"regexp"
	"slices"
	"strings"

	"hobstack/internal/gitcmd"
)

// remoteDeploy: what a command run on another computer does there when it puts a new version up.
var remoteDeploy = regexp.MustCompile(`(?i)\bgit\b.*\bpull\b|\bdocker[ -]compose\b.*\b(up|pull|restart)\b|\bsystemctl\b.*\b(restart|reload)\b|\bpm2\b.*\b(restart|reload)\b`)

// deployers: programs whose given word puts something in production ("" = the program itself does).
var deployers = map[string][]string{
	"kubectl": {"apply", "rollout", "set"}, "helm": {"upgrade", "install"}, "vercel": {"--prod"}, "netlify": {"--prod"}, "kamal": {"redeploy"}, "dep": {""},
}

// Deploys: a hook that puts the project in production. Its name or its command says so ("deploy"), it updates the
// project on another computer (ssh ... git pull, docker compose up), or it calls a program made for that.
func Deploys(name, command string) bool {
	if strings.Contains(strings.ToLower(name+" "+command), "deploy") {
		return true
	}
	for _, words := range gitcmd.Commands(command) {
		if len(words) == 0 {
			continue
		}
		program := words[0][strings.LastIndexAny(words[0], `/\`)+1:]
		rest := words[1:]
		if program == "ssh" && remoteDeploy.MatchString(strings.Join(rest, " ")) {
			return true
		}
		for _, w := range deployers[program] {
			if w == "" || slices.Contains(rest, w) {
				return true
			}
		}
	}
	return false
}
