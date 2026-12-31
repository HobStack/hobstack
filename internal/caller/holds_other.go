//go:build !windows && !linux

package caller

import (
	"context"
	"errors"
	"fmt"
	"os/exec"
	"strconv"
	"strings"
	"time"
)

// holdsPort: one of the processes has a TCP socket whose own port is this one, asked from lsof (part of macOS; ~50 ms).
func holdsPort(port int, pids map[int]bool) (bool, error) {
	list := make([]string, 0, len(pids))
	for pid := range pids {
		list = append(list, strconv.Itoa(pid))
	}
	ctx, cancel := context.WithTimeout(context.Background(), lookupTimeout)
	defer cancel()
	cmd := exec.CommandContext(ctx, "/usr/sbin/lsof", "-nP", "-a", "-p", strings.Join(list, ","), "-iTCP:"+strconv.Itoa(port), "-Fn")
	cmd.WaitDelay = time.Second
	out, err := cmd.Output()
	// it also exits with 1 when it found nothing or a process ended meanwhile
	if exit := (*exec.ExitError)(nil); err != nil && (!errors.As(err, &exit) || ctx.Err() != nil) {
		return false, fmt.Errorf("lsof: %w", err)
	}
	for line := range strings.Lines(string(out)) {
		// n127.0.0.1:52137->127.0.0.1:7777: only the near end counts, a server of the agent's also shows the port at the far end
		near, _, _ := strings.Cut(strings.TrimSpace(line), "->")
		if strings.HasPrefix(near, "n") && strings.HasSuffix(near, ":"+strconv.Itoa(port)) {
			return true, nil
		}
	}
	return false, nil
}
