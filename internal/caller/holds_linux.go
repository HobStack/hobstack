package caller

import (
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
)

// holdsPort: one of the processes has a TCP socket whose own port is this one. /proc/net/tcp gives the socket's inode,
// /proc/<pid>/fd who has it open.
func holdsPort(port int, pids map[int]bool) (bool, error) {
	socks := map[string]bool{}
	for _, f := range []string{"/proc/net/tcp", "/proc/net/tcp6"} {
		data, err := os.ReadFile(f)
		if err != nil {
			if strings.HasSuffix(f, "6") {
				continue // no IPv6
			}
			return false, err
		}
		for line := range strings.Lines(string(data)) {
			w := strings.Fields(line) // sl local_address rem_address st tx:rx tr:when retrnsmt uid timeout inode
			if len(w) < 10 || !strings.HasSuffix(w[1], fmt.Sprintf(":%04X", port)) {
				continue
			}
			socks["socket:["+w[9]+"]"] = true
		}
	}
	for pid := range pids {
		fds, _ := filepath.Glob("/proc/" + strconv.Itoa(pid) + "/fd/*")
		for _, fd := range fds {
			if to, err := os.Readlink(fd); err == nil && socks[to] {
				return true, nil
			}
		}
	}
	return false, nil
}
