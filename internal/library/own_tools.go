package library

// own_tools.go: the tools agents make and repair by themselves. A tool brings its own test (test.sh); a new version that
// passes it and asks for nothing more than the one in use is published at once, the rest waits for the user
// (store.ToolUpdate). What a script does is read from its text, so it catches what is written plainly, not what is hidden.

import (
	"bytes"
	"context"
	"crypto/sha256"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"sort"
	"strings"
	"time"
	"unicode/utf8"

	"hobstack/internal/cmdmatch"
	"hobstack/internal/store"
)

// TestFile is run by HobStack from a copy of the tool's folder, with no arguments and no keys: exit 0 = the tool works.
const TestFile = "test.sh"

// ToolProject: the kind that gives CopyStaged the limits of a tool built by a tool project (a script made on the way stays small).
const ToolProject = "tool-project"

var (
	toolTestTime = time.Minute
	// ErrNoShell: there is nothing to run test.sh with (Windows without Git Bash)
	ErrNoShell = errors.New("there is no sh on this computer to run " + TestFile)
)

// TestTool runs the tool's test in a copy of dir. The error is a UserError with the end of the output when it fails.
func TestTool(dir string) error {
	sh, err := exec.LookPath("sh")
	if err != nil {
		return ErrNoShell
	}
	if fi, err := os.Stat(filepath.Join(dir, TestFile)); err != nil || !fi.Mode().IsRegular() {
		return UserError{"a tool needs " + TestFile + " in files, next to the entry: it runs the tool without arguments from outside, keys or the project's files, and exits 0 only when the result is right"}
	}
	tmp, err := os.MkdirTemp("", "hobstack-tool-")
	if err != nil {
		return err
	}
	defer os.RemoveAll(tmp)
	if err := copyTree(dir, tmp); err != nil {
		return err
	}
	ctx, cancel := context.WithTimeout(context.Background(), toolTestTime)
	defer cancel()
	cmd := exec.CommandContext(ctx, sh, TestFile)
	setProcessGroup(cmd)
	cmd.Dir = tmp
	cmd.WaitDelay = 2 * time.Second
	for _, e := range os.Environ() { // the user's sign-ins are not for a script
		name, _, _ := strings.Cut(e, "=")
		up := strings.ToUpper(name)
		if strings.HasPrefix(up, "CLAUDE") || strings.HasPrefix(up, "ANTHROPIC") || strings.HasPrefix(up, "HOBSTACK") ||
			strings.Contains(up, "TOKEN") || strings.Contains(up, "SECRET") || strings.Contains(up, "PASSWORD") || strings.Contains(up, "API_KEY") {
			continue
		}
		cmd.Env = append(cmd.Env, e)
	}
	var out tail
	cmd.Stdout, cmd.Stderr = &out, &out
	err = cmd.Run()
	_ = killTree(cmd) // what the test left running
	switch {
	case ctx.Err() != nil:
		return UserError{fmt.Sprintf("%s did not end in %s. Its output ended with:\n%s", TestFile, toolTestTime, out.String())}
	case err != nil:
		return UserError{fmt.Sprintf("%s failed (%v). Its output ended with:\n%s", TestFile, err, out.String())}
	}
	return nil
}

// tail keeps the end of what is written to it.
type tail struct{ b []byte }

func (t *tail) Write(p []byte) (int, error) {
	t.b = append(t.b, p...)
	if n := len(t.b) - 2000; n > 0 {
		t.b = slices.Clone(t.b[n:])
	}
	return len(p), nil
}

func (t *tail) String() string {
	if s := strings.TrimSpace(strings.ToValidUTF8(string(t.b), "")); s != "" {
		return s
	}
	return "(nothing)"
}

var (
	webHost = regexp.MustCompile(`(?i)\b(?:https?|wss?|ftp)://([a-z0-9.-]+)`)
	netUse  = regexp.MustCompile(`(?i)\b((?:curl|wget|nc|ncat|telnet)\b|fetch\s*\(|axios|urllib|requests\.(get|post|put|delete|request)|http\.client|net/http|node:https?|require\(['"]https?['"]\)|from ['"]https?['"]|Net::HTTP|file_get_contents\(\s*['"]http|curl_init|Invoke-WebRequest|XMLHttpRequest|socket\.(socket|create_connection|connect))`)
	notWord = regexp.MustCompile(`[\s"'` + "`" + `,\[\](){};]+`)
)

// Risks says, in sentences for the user, what the tool's files in dir do that those in old do not (old "" = everything):
// commands the rules stop or ask about, other computers it talks to, files that cannot be read.
func Risks(old, dir string, rules []store.CommandRule) ([]string, error) {
	now, err := findings(dir, rules)
	if err != nil {
		return nil, err
	}
	before := map[string]string{}
	if old != "" {
		if before, err = findings(old, rules); err != nil {
			return nil, err
		}
	}
	out, hosts := []string{}, false
	for key, text := range now {
		if _, ok := before[key]; ok || key == "net" {
			continue
		}
		hosts = hosts || strings.HasPrefix(key, "host:")
		out = append(out, text)
	}
	if _, ok := before["net"]; !ok && now["net"] != "" && !hosts { // a new address says it already
		out = append(out, now["net"])
	}
	sort.Strings(out)
	return slices.Compact(out), nil
}

func findings(dir string, rules []store.CommandRule) (map[string]string, error) {
	out := map[string]string{}
	err := filepath.WalkDir(dir, func(path string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return err
		}
		data, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		rel, _ := filepath.Rel(dir, path)
		if !utf8.Valid(data) || bytes.IndexByte(data, 0) >= 0 {
			out[fmt.Sprintf("file:%x", sha256.Sum256(data))] = fmt.Sprintf("%s is not text, so HobStack cannot see what it does", filepath.ToSlash(rel))
			return nil
		}
		text := strings.ReplaceAll(string(data), "\\\n", " ")
		for _, m := range webHost.FindAllStringSubmatch(text, -1) {
			if h := strings.ToLower(m[1]); h != "localhost" && h != "127.0.0.1" {
				out["host:"+h] = "It connects to " + h
			}
		}
		if netUse.MatchString(text) {
			out["net"] = "It uses the network"
		}
		for _, line := range strings.Split(text, "\n") {
			// as a shell line, and as words: subprocess.run(["rm", "-rf", x])
			words := strings.TrimSpace(notWord.ReplaceAllString(line, " "))
			if words == "" || strings.HasPrefix(words, "#") {
				continue
			}
			for _, r := range rules {
				if r.Mode != store.CmdAllow && lineRuns(line, words, r) {
					out["rule:"+r.Prefix] = fmt.Sprintf("It runs %q, which your command rules %s", r.Prefix, map[bool]string{true: "block", false: "ask you about"}[r.Mode == store.CmdBlock])
				}
			}
		}
		return nil
	})
	return out, err
}

// lineRuns: the line does what the rule covers, written as a command or anywhere among its words.
func lineRuns(line, words string, r store.CommandRule) bool {
	first, _, _ := strings.Cut(r.Prefix, " ")
	if !strings.Contains(words, first) {
		return false
	}
	if strings.Contains(" "+words+" ", " "+r.Prefix+" ") {
		return true
	}
	tries := []string{line}
	list := strings.Fields(words)
	for i, w := range list {
		if w == first || filepath.Base(w) == first {
			tries = append(tries, strings.Join(list[i:], " "))
		}
	}
	for _, t := range tries {
		for _, c := range cmdmatch.Split(t, nil) {
			if c.Matches(r.Prefix, true) {
				return true
			}
		}
	}
	return false
}

// SameFiles: the two folders have the same files with the same content.
func SameFiles(a, b string) bool {
	read := func(dir string) map[string]string {
		out := map[string]string{}
		for _, f := range ListFiles(dir) {
			data, err := os.ReadFile(filepath.Join(dir, filepath.FromSlash(f.Name)))
			if err != nil {
				return nil
			}
			out[f.Name] = string(data)
		}
		return out
	}
	x, y := read(a), read(b)
	if x == nil || y == nil || len(x) != len(y) {
		return false
	}
	for name, data := range x {
		if other, ok := y[name]; !ok || other != data {
			return false
		}
	}
	return true
}

// ErrMoved: the tool got another version since the new one was made from it.
var ErrMoved = errors.New("the tool has a newer version than the one this was made from")

// PublishToolUpdate publishes the files of u.Dir as the tool's next version and moves the projects that follow it. u.Dir is
// used up. ErrMoved when the version in use is not u.Base any more.
func (l *Lib) PublishToolUpdate(u store.ToolUpdate) (store.LibraryVersion, error) {
	mu := l.lockFor(l.itemMus, u.ItemID)
	mu.Lock()
	defer mu.Unlock()
	it, err := l.St.GetLibraryItem(u.ItemID)
	if err != nil {
		return store.LibraryVersion{}, err
	}
	if it.Kind != store.KindTool || it.Status != store.ItemPublished {
		return store.LibraryVersion{}, ErrStatus
	}
	versions, err := l.St.ListLibraryVersions(u.ItemID)
	if err != nil {
		return store.LibraryVersion{}, err
	}
	if len(versions) == 0 || versions[0].ID != u.Base {
		return store.LibraryVersion{}, ErrMoved
	}
	if _, err := l.AdoptStaged(u.Dir, u.ItemID); err != nil {
		return store.LibraryVersion{}, err
	}
	v, err := l.publishLocked(u.ItemID, u.Note, false, true, true)
	if err != nil {
		l.DiscardProposal(u.ItemID)
		return v, err
	}
	return v, l.St.MoveTool(u.ItemID, u.Base, v.ID, u.Description, u.Needs, u.Secrets)
}

// GoBack publishes the files of one of the tool's older versions again, as its next version.
func (l *Lib) GoBack(itemID, versionID int64) (store.LibraryVersion, error) {
	it, err := l.St.GetLibraryItem(itemID)
	if err != nil {
		return store.LibraryVersion{}, err
	}
	versions, err := l.St.ListLibraryVersions(itemID)
	if err != nil {
		return store.LibraryVersion{}, err
	}
	i := slices.IndexFunc(versions, func(v store.LibraryVersion) bool { return v.ID == versionID })
	if i < 1 { // unknown, or the one in use
		return store.LibraryVersion{}, ErrStatus
	}
	dir, err := l.NewStaging()
	if err != nil {
		return store.LibraryVersion{}, err
	}
	defer os.RemoveAll(dir) // after the publish it no longer exists
	if err := copyTree(versions[i].Dir, dir); err != nil {
		return store.LibraryVersion{}, err
	}
	return l.PublishToolUpdate(store.ToolUpdate{ItemID: itemID, Base: versions[0].ID, Description: it.Description, Needs: it.Needs, Secrets: it.Secrets,
		Note: "Back to v" + versions[i].Version, Dir: dir})
}

// KeepUpdate moves the staged files out of the way of the clean-up, until the user decides.
func (l *Lib) KeepUpdate(staging string) (string, error) {
	base := filepath.Join(l.Root, "updates")
	if err := os.MkdirAll(base, 0o755); err != nil {
		return "", err
	}
	dir := filepath.Join(base, strings.TrimPrefix(filepath.Base(staging), "."))
	return dir, os.Rename(staging, dir)
}
