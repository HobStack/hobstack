package runner

import (
	"os"
	"slices"
	"strings"
)

// patchFile: a file of a patch in the format of codex's apply_patch.
type patchFile struct {
	path   string
	moveTo string
	hunks  [][]string // lines with prefix "-", "+" or " "
}

// parsePatch reads "*** Add File: a", "*** Update File: a", "*** Move to: b", "*** Delete File: a" and their lines.
func parsePatch(text string) []patchFile {
	var files []patchFile
	for _, line := range strings.Split(strings.ReplaceAll(text, "\r\n", "\n"), "\n") {
		if path, ok := patchHeader(line); ok {
			files = append(files, patchFile{path: path})
			continue
		}
		if len(files) == 0 {
			continue
		}
		f := &files[len(files)-1]
		if to, ok := strings.CutPrefix(strings.TrimSpace(line), "*** Move to:"); ok {
			f.moveTo = strings.TrimSpace(to)
			continue
		}
		switch {
		case strings.HasPrefix(line, "***"):
		case strings.HasPrefix(line, "@@"):
			f.hunks = append(f.hunks, nil)
		case line != "" && strings.ContainsRune("+- ", rune(line[0])):
			if len(f.hunks) == 0 {
				f.hunks = append(f.hunks, nil)
			}
			f.hunks[len(f.hunks)-1] = append(f.hunks[len(f.hunks)-1], line)
		}
	}
	return files
}

func patchHeader(line string) (path string, ok bool) {
	for _, h := range []string{"*** Add File:", "*** Update File:", "*** Delete File:"} {
		if p, ok := strings.CutPrefix(strings.TrimSpace(line), h); ok {
			return strings.TrimSpace(p), true
		}
	}
	return "", false
}

// PatchPaths: every file a patch touches, where it moves them included.
func PatchPaths(text string) []string {
	var out []string
	for _, f := range parsePatch(text) {
		out = append(out, f.path)
		if f.moveTo != "" {
			out = append(out, f.moveTo)
		}
	}
	return out
}

func (f patchFile) added() []string {
	var out []string
	for _, h := range f.hunks {
		for _, l := range h {
			if l[0] == '+' {
				out = append(out, l[1:])
			}
		}
	}
	return out
}

// numbered: the hunks with line numbers, which the patch does not have: each is looked up, in order, in the file as it is
// after the change. Not found (changed again meanwhile) = 0, no number.
func (f patchFile) numbered(path string) []Hunk {
	data, _ := os.ReadFile(path)
	now := strings.Split(strings.ReplaceAll(string(data), "\r\n", "\n"), "\n")
	from, shift := 0, 0 // shift: how many lines the hunks before added
	out := []Hunk{}
	for _, lines := range f.hunks {
		var after []string
		old := 0
		for _, l := range lines {
			if l[0] != '-' {
				after = append(after, l[1:])
			}
			if l[0] != '+' {
				old++
			}
		}
		h := Hunk{OldLines: old, NewLines: len(after), Lines: lines}
		for i := from; len(after) > 0 && i+len(after) <= len(now); i++ {
			if slices.Equal(now[i:i+len(after)], after) {
				h.NewStart, h.OldStart = i+1, i+1-shift
				from = i + len(after)
				break
			}
		}
		shift += len(after) - old
		out = append(out, h)
	}
	return out
}
