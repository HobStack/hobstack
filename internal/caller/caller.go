// Package caller finds out whether a request to the local server comes from an agent. The API has no sign-in and an agent
// runs as the same user, so with curl or a script it could approve its own requests or change its own rules. HobStack starts
// every claude itself, so it can look up the process that holds the other end of the connection and see if a run started it.
//
// It stops shortcuts, not an attacker: a process that left the run's tree and its groups (setsid + the parent gone) is not found.
package caller

import (
	"net"
	"strconv"
)

// proc is a process of this computer; pgid 0 = no process groups (Windows). start is set only on Windows, where ppid stays
// after the parent ends and its number can be given to another process: a parent is never younger than its child.
type proc struct {
	pid, ppid, pgid int
	start           int64
}

// IsFrom says whether the connection's other end (http.Request.RemoteAddr) belongs to one of the root processes or to
// something they started. With no roots it does nothing; an error = it could not be found out.
func IsFrom(remoteAddr string, roots []int) (bool, error) {
	_, p, err := net.SplitHostPort(remoteAddr)
	if err != nil || len(roots) == 0 {
		return false, nil
	}
	port, err := strconv.Atoi(p)
	if err != nil || port <= 0 {
		return false, nil
	}
	all, err := processes()
	if err != nil {
		return false, err
	}
	pids := family(roots, all)
	if len(pids) == 0 {
		return false, nil
	}
	return holdsPort(port, pids)
}

// family: the roots still running and everything they started: by parent, and by process group for what lost its parent
// (claude gives each background command a group of its own, led by a process of the family).
func family(roots []int, all []proc) map[int]bool {
	in := map[int]bool{}
	start := map[int]int64{}
	for _, p := range all {
		start[p.pid] = p.start
	}
	for _, p := range all {
		for _, r := range roots {
			if p.pid == r {
				in[r] = true
			}
		}
	}
	for grew := len(in) > 0; grew; {
		grew = false
		for _, p := range all {
			if !in[p.pid] && (in[p.ppid] && start[p.ppid] <= p.start || p.pgid != 0 && in[p.pgid]) {
				in[p.pid], grew = true, true
			}
		}
	}
	return in
}
