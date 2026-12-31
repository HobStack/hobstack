// Package testenv gives the tests on Windows the `env` command (env NAME=value program args), which they use to start this
// test binary as a pretend MCP server.
package testenv

import (
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// Main runs the tests with an env.exe on PATH: this same binary under that name.
func Main(m *testing.M) {
	if strings.EqualFold(filepath.Base(os.Args[0]), "env.exe") || strings.EqualFold(filepath.Base(os.Args[0]), "env") {
		os.Exit(env(os.Args[1:]))
	}
	dir, err := os.MkdirTemp("", "hobstack-env")
	if err == nil {
		err = link(filepath.Join(dir, "env.exe"))
	}
	if err != nil {
		println("no env command for the tests:", err.Error())
	}
	os.Setenv("PATH", dir+string(os.PathListSeparator)+os.Getenv("PATH"))
	code := m.Run()
	os.RemoveAll(dir)
	os.Exit(code)
}

func link(to string) error {
	exe, err := os.Executable()
	if err != nil {
		return err
	}
	if os.Link(exe, to) == nil {
		return nil
	}
	in, err := os.Open(exe)
	if err != nil {
		return err
	}
	defer in.Close()
	out, err := os.Create(to)
	if err != nil {
		return err
	}
	if _, err := io.Copy(out, in); err != nil {
		out.Close()
		return err
	}
	return out.Close()
}

func env(args []string) int {
	vars := os.Environ()
	for len(args) > 0 && strings.Contains(args[0], "=") {
		vars, args = append(vars, args[0]), args[1:]
	}
	if len(args) == 0 {
		return 125
	}
	cmd := exec.Command(args[0], args[1:]...)
	cmd.Env, cmd.Stdin, cmd.Stdout, cmd.Stderr = vars, os.Stdin, os.Stdout, os.Stderr
	if err := cmd.Run(); err != nil {
		println(err.Error())
		return 1
	}
	return 0
}
