//go:build !windows

package caller

import (
	"context"
	"fmt"
	"os/exec"
	"strings"
	"time"
)

const lookupTimeout = 3 * time.Second

func processes() ([]proc, error) {
	ctx, cancel := context.WithTimeout(context.Background(), lookupTimeout)
	defer cancel()
	out, err := exec.CommandContext(ctx, "ps", "-axo", "pid=,ppid=,pgid=").Output()
	if err != nil {
		return nil, fmt.Errorf("ps: %w", err)
	}
	var all []proc
	for line := range strings.Lines(string(out)) {
		var p proc
		if n, _ := fmt.Sscan(line, &p.pid, &p.ppid, &p.pgid); n == 3 {
			all = append(all, p)
		}
	}
	return all, nil
}
