package caller

import (
	"encoding/binary"
	"errors"
	"fmt"
	"unsafe"

	"golang.org/x/sys/windows"
)

var getExtendedTCPTable = windows.NewLazySystemDLL("iphlpapi.dll").NewProc("GetExtendedTcpTable")

func processes() ([]proc, error) {
	snap, err := windows.CreateToolhelp32Snapshot(windows.TH32CS_SNAPPROCESS, 0)
	if err != nil {
		return nil, fmt.Errorf("process list: %w", err)
	}
	defer windows.CloseHandle(snap)
	var all []proc
	e := windows.ProcessEntry32{}
	e.Size = uint32(unsafe.Sizeof(e))
	for err = windows.Process32First(snap, &e); err == nil; err = windows.Process32Next(snap, &e) {
		all = append(all, proc{pid: int(e.ProcessID), ppid: int(e.ParentProcessID), start: started(e.ProcessID)})
	}
	if !errors.Is(err, windows.ERROR_NO_MORE_FILES) {
		return nil, fmt.Errorf("process list: %w", err)
	}
	return all, nil
}

// started: when the process was created; 0 = not ours to ask (a system process, never the child of an agent's).
func started(pid uint32) int64 {
	h, err := windows.OpenProcess(windows.PROCESS_QUERY_LIMITED_INFORMATION, false, pid)
	if err != nil {
		return 0
	}
	defer windows.CloseHandle(h)
	var created, exited, kernel, user windows.Filetime
	if windows.GetProcessTimes(h, &created, &exited, &kernel, &user) != nil {
		return 0
	}
	return created.Nanoseconds()
}

// holdsPort: one of the processes has an IPv4 TCP socket whose own port is this one (the server listens only on 127.0.0.1).
func holdsPort(port int, pids map[int]bool) (bool, error) {
	const ownerPIDAll = 5 // TCP_TABLE_OWNER_PID_ALL
	size := uint32(64 << 10)
	for range 5 { // the table can grow between two calls
		buf := make([]byte, size)
		r, _, _ := getExtendedTCPTable.Call(uintptr(unsafe.Pointer(&buf[0])), uintptr(unsafe.Pointer(&size)), 0, windows.AF_INET, ownerPIDAll, 0)
		if r == uintptr(windows.ERROR_INSUFFICIENT_BUFFER) {
			size += 4 << 10
			continue
		}
		if r != 0 {
			return false, fmt.Errorf("GetExtendedTcpTable: %w", windows.Errno(r))
		}
		// a count, then rows of six DWORDs: state, local address, local port (network order), remote address, remote port, pid
		n := int(binary.LittleEndian.Uint32(buf))
		for i := range n {
			row := buf[4+i*24:]
			if int(binary.BigEndian.Uint16(row[8:])) == port && pids[int(binary.LittleEndian.Uint32(row[20:]))] {
				return true, nil
			}
		}
		return false, nil
	}
	return false, errors.New("GetExtendedTcpTable: the table keeps growing")
}
