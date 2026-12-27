package gitcmd

import "strings"

// PushTarget is a branch a push updates on a remote.
type PushTarget struct {
	Remote string
	Branch string
}

// BranchInfo is what the checkout says about its branches when the push runs.
type BranchInfo struct {
	Current  string   // the current branch ("" when detached)
	Detached bool     // HEAD is not on a branch
	Upstream string   // the current branch's upstream, "origin/main"; "" = none
	Local    []string // every local branch
}

// pushValueOptions take their value as the next word.
var pushValueOptions = map[string]bool{"-o": true, "--push-option": true, "--repo": true, "--receive-pack": true, "--exec": true}

// PushDests returns the remote branches `git push <args>` updates. Deletions, tags and glob refspecs give
// nothing. Without a refspec it follows push.default simple / current: the upstream branch when there is one,
// else the current branch's name (other push.default values are treated the same way).
func PushDests(args []string, info BranchInfo) []PushTarget {
	var positional []string
	remote, all, del, tagsOnly := "", false, false, false
	for i := 0; i < len(args); i++ {
		a := args[i]
		switch {
		case a == "--":
			positional = append(positional, args[i+1:]...)
			i = len(args)
		case pushValueOptions[a]:
			if a == "--repo" && i+1 < len(args) {
				remote = args[i+1]
			}
			i++
		case strings.HasPrefix(a, "--repo="):
			remote = strings.TrimPrefix(a, "--repo=")
		case a == "--all" || a == "--mirror" || a == "--branches":
			all = true
		case a == "-d" || a == "--delete":
			del = true
		case a == "--tags":
			tagsOnly = true
		case strings.HasPrefix(a, "-"):
			// -u, -f, --force-with-lease, --follow-tags, -o=...: no effect on the destination
		default:
			positional = append(positional, a)
		}
	}
	if del {
		return nil
	}
	if len(positional) > 0 {
		remote, positional = positional[0], positional[1:]
	}
	upRemote, upBranch := "", ""
	if i := strings.IndexByte(info.Upstream, '/'); i > 0 {
		upRemote, upBranch = info.Upstream[:i], info.Upstream[i+1:]
	}
	if remote == "" {
		remote = upRemote
	}
	if remote == "" {
		remote = "origin"
	}
	var out []PushTarget
	switch {
	case all:
		for _, b := range info.Local {
			out = append(out, PushTarget{remote, b})
		}
	case len(positional) > 0:
		for _, spec := range positional {
			if b, ok := destOf(spec, info); ok {
				out = append(out, PushTarget{remote, b})
			}
		}
	case tagsOnly:
		return nil
	default:
		if info.Detached || info.Current == "" {
			return nil
		}
		if upBranch != "" && upRemote == remote {
			out = append(out, PushTarget{remote, upBranch})
		} else {
			out = append(out, PushTarget{remote, info.Current})
		}
	}
	return out
}

// destOf: the branch a refspec writes to; false for deletions, tags, globs and a detached HEAD.
func destOf(spec string, info BranchInfo) (string, bool) {
	spec = strings.TrimPrefix(spec, "+")
	src, dst := spec, spec
	if i := strings.IndexByte(spec, ':'); i >= 0 {
		src, dst = spec[:i], spec[i+1:]
		if src == "" {
			return "", false // ":dst" deletes
		}
	}
	if strings.Contains(dst, "*") || strings.HasPrefix(dst, "refs/tags/") || strings.HasPrefix(src, "refs/tags/") {
		return "", false
	}
	if dst == "HEAD" || dst == "@" {
		if info.Detached || info.Current == "" {
			return "", false
		}
		dst = info.Current
	}
	dst = strings.TrimPrefix(dst, "refs/heads/")
	if dst == "" || strings.HasPrefix(dst, "refs/") {
		return "", false
	}
	return dst, true
}
