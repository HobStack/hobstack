package main

import (
	"fmt"
	"os"

	"hobstack/internal/hooks"
	"hobstack/internal/prompt"
)

// hookRun is `hobstack hook-run <rule file>`: the command claude runs for a project's Claude Code
// hook. It reads claude's JSON on stdin, runs the rule and exits with the code claude should see.
// It starts nothing else: no server, no data folder, no console setup.
func hookRun(args []string) int {
	if len(args) != 1 {
		fmt.Fprintln(os.Stderr, "usage: hobstack hook-run <rule file>")
		return 1
	}
	return hooks.RunWrapper(args[0], os.Stdin, os.Stdout, os.Stderr, os.Environ())
}

// skillCheck is `hobstack skill-check`: what claude runs before each skill of the assistant (prompt.CheckSkill).
func skillCheck() int { return prompt.CheckSkill(os.Stdin, os.Stderr) }

// commandCheck is `hobstack command-check`: what claude runs before each Bash command of an agent (prompt.CheckCommand).
func commandCheck() int {
	return prompt.CheckCommand(os.Getenv(prompt.CommandRulesEnv), os.Stdin, os.Stderr)
}
