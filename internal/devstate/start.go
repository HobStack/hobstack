package devstate

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

// firstIgnore: what no project wants in its history, whatever it is written in. The team adds its own stack's.
const firstIgnore = `# secrets
.env
.env.*
!.env.example

# the system's and the editors' own files
.DS_Store
Thumbs.db
.idea/
*.swp

# logs
*.log

# worktrees made by Claude Code
.claude/worktrees/
`

// StartRepo makes an empty folder a git repository ready for a remote: the branch is the user's init.defaultBranch, else
// main, and .gitignore is its first commit. A folder already in a repository is left alone. An error may leave a repository
// with no commit (git does not know the user's name): the first commit is then the user's.
func StartRepo(ctx context.Context, dir string) error {
	if ReadGit(ctx, dir).Repo {
		return nil
	}
	args := []string{"init", "-q"}
	if b, _ := git(ctx, dir, "config", "--get", "init.defaultBranch"); b == "" {
		args = append(args, "-b", "main")
	}
	if _, err := git(ctx, dir, args...); err != nil {
		return err
	}
	f, err := os.OpenFile(filepath.Join(dir, ".gitignore"), os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o644)
	if err == nil {
		_, err = f.WriteString(firstIgnore)
		err = errors.Join(err, f.Close())
	}
	if err != nil && !errors.Is(err, os.ErrExist) {
		return err
	}
	if _, err := git(ctx, dir, "add", ".gitignore"); err != nil {
		return err
	}
	// not signed: a signing key may ask for its password, and nobody is there to answer
	_, err = git(ctx, dir, "commit", "-q", "--no-verify", "--no-gpg-sign", "-m", "First commit")
	return err
}

// ConnectError: why connecting a repository to its remote failed, in words the user can act on, with the command to run
// when there is one and git's own line last.
func ConnectError(repo, out string, err error) string {
	computer, herr := os.Hostname()
	if herr != nil || computer == "" {
		computer = "this computer"
	}
	return connectError(computer, repo, out, err)
}

func connectError(computer, repo, out string, err error) string {
	low := strings.ToLower(out + "\n" + err.Error())
	has := func(parts ...string) bool {
		for _, p := range parts {
			if strings.Contains(low, p) {
				return true
			}
		}
		return false
	}
	e := cloneError(computer, repo, strings.Split(out, "\n"), err)
	switch {
	case has("fetch first", "non-fast-forward"):
		e.Msg, e.Command = "That repository already has commits of its own. Use an empty one: made with no README, license or .gitignore.", ""
	case has("src refspec"):
		e.Msg, e.Command = "Nothing is committed here yet, so there is nothing to push.", ""
	case has("tell me who you are", "unable to auto-detect email", "empty ident"):
		e.Msg = fmt.Sprintf("Git on %s does not know your name and email, which every commit carries. Run these once in a terminal there, with yours, then try again.", computer)
		e.Command = "git config --global user.name \"Your Name\"\ngit config --global user.email \"you@example.com\""
	case e.Msg == "Git could not clone the repository.":
		e.Msg = "Git could not push to this address."
	}
	lines := []string{e.Msg}
	for _, l := range []string{e.Command, e.Git} {
		if l != "" {
			lines = append(lines, l)
		}
	}
	return strings.Join(lines, "\n\n")
}
