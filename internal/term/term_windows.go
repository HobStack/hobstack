package term

import (
	"errors"
	"os"
	"os/exec"
	"strings"
	"sync"
	"unsafe"

	"golang.org/x/sys/windows"
)

// Supported: the pseudo console (ConPTY) exists since Windows 10 1809.
func Supported() bool {
	return windows.NewLazySystemDLL("kernel32.dll").NewProc("CreatePseudoConsole").Find() == nil
}

// Build is the Windows build number: xterm.js wraps lines the way this version's ConPTY does.
func Build() int { return int(windows.RtlGetVersion().BuildNumber) }

type conPTY struct {
	console windows.Handle
	process windows.Handle
	pid     uint32
	in, out *os.File // our ends of the pipes: keys in, output out

	mu     sync.Mutex // Resize must not use a closed console
	closed bool
	gone   chan struct{} // closed when ClosePseudoConsole returned
}

// userShell: PowerShell 7, else the PowerShell that comes with Windows, else cmd.
func userShell() []string {
	for _, name := range []string{"pwsh.exe", "powershell.exe"} {
		if p, err := exec.LookPath(name); err == nil {
			return []string{p, "-NoLogo"}
		}
	}
	if p := os.Getenv("ComSpec"); p != "" {
		return []string{p}
	}
	return []string{"cmd.exe"}
}

// envBlock: "K=V\0K=V\0\0" in UTF-16.
func envBlock(env []string) (*uint16, error) {
	var block []uint16
	for _, kv := range env {
		u, err := windows.UTF16FromString(kv)
		if err != nil {
			return nil, err
		}
		block = append(block, u...)
	}
	block = append(block, 0)
	return &block[0], nil
}

func startShell(dir string, cols, rows uint16) (ptyProc, error) {
	if !Supported() {
		return nil, ErrUnsupported
	}
	var opened []windows.Handle // closed when something below fails
	ok := false
	defer func() {
		if !ok {
			for _, h := range opened {
				windows.CloseHandle(h)
			}
		}
	}()
	var inRead, inWrite, outRead, outWrite windows.Handle
	if err := windows.CreatePipe(&inRead, &inWrite, nil, 0); err != nil {
		return nil, err
	}
	opened = append(opened, inRead, inWrite)
	if err := windows.CreatePipe(&outRead, &outWrite, nil, 0); err != nil {
		return nil, err
	}
	opened = append(opened, outRead, outWrite)

	var console windows.Handle
	if err := windows.CreatePseudoConsole(windows.Coord{X: int16(cols), Y: int16(rows)}, inRead, outWrite, 0, &console); err != nil {
		return nil, err
	}
	defer func() {
		if !ok {
			// no process is attached, but it may still write to the pipe nobody reads: not on this goroutine
			go windows.ClosePseudoConsole(console)
		}
	}()

	attrs, err := windows.NewProcThreadAttributeList(1)
	if err != nil {
		return nil, err
	}
	defer attrs.Delete()
	// the attribute's value is the handle itself, not a pointer to it
	if err := attrs.Update(windows.PROC_THREAD_ATTRIBUTE_PSEUDOCONSOLE, *(*unsafe.Pointer)(unsafe.Pointer(&console)), unsafe.Sizeof(console)); err != nil {
		return nil, err
	}
	si := windows.StartupInfoEx{ProcThreadAttributeList: attrs.List()}
	si.Cb = uint32(unsafe.Sizeof(si))
	// empty standard handles: otherwise the shell takes HobStack's own (its log), not the pseudo console
	si.Flags = windows.STARTF_USESTDHANDLES

	cmdline, err := windows.UTF16PtrFromString(windows.ComposeCommandLine(userShell()))
	if err != nil {
		return nil, err
	}
	cwd, err := windows.UTF16PtrFromString(dir)
	if err != nil {
		return nil, err
	}
	env, err := envBlock(shellEnv())
	if err != nil {
		return nil, err
	}
	var pi windows.ProcessInformation
	if err := windows.CreateProcess(nil, cmdline, nil, nil, false,
		windows.EXTENDED_STARTUPINFO_PRESENT|windows.CREATE_UNICODE_ENVIRONMENT, env, cwd, &si.StartupInfo, &pi); err != nil {
		return nil, err
	}
	ok = true
	windows.CloseHandle(pi.Thread)
	// the console has its own copies of these ends
	windows.CloseHandle(inRead)
	windows.CloseHandle(outWrite)
	return &conPTY{console: console, process: pi.Process, pid: pi.ProcessId, gone: make(chan struct{}),
		in: os.NewFile(uintptr(inWrite), "conpty-in"), out: os.NewFile(uintptr(outRead), "conpty-out")}, nil
}

func (p *conPTY) Read(b []byte) (int, error)  { return p.out.Read(b) }
func (p *conPTY) Write(b []byte) (int, error) { return p.in.Write(b) }

func (p *conPTY) Resize(cols, rows uint16) error {
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.closed {
		return errors.New("the terminal is closed")
	}
	return windows.ResizePseudoConsole(p.console, windows.Coord{X: int16(cols), Y: int16(rows)})
}

// Busy: the shell has a child process (conhost.exe is the console's own, not a command).
func (p *conPTY) Busy() bool {
	snap, err := windows.CreateToolhelp32Snapshot(windows.TH32CS_SNAPPROCESS, 0)
	if err != nil {
		return false
	}
	defer windows.CloseHandle(snap)
	e := windows.ProcessEntry32{}
	e.Size = uint32(unsafe.Sizeof(e))
	for err = windows.Process32First(snap, &e); err == nil; err = windows.Process32Next(snap, &e) {
		if e.ParentProcessID == p.pid && !strings.EqualFold(windows.UTF16ToString(e.ExeFile[:]), "conhost.exe") {
			return true
		}
	}
	return false
}

func (p *conPTY) Wait() { windows.WaitForSingleObject(p.process, windows.INFINITE) }

// Hangup closes the console: every program attached to it is told to end, like when a console window closes. Before
// Windows 11 24H2 the call returns only after they ended and the output was read, so it has its own goroutine.
func (p *conPTY) Hangup() {
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.closed {
		return
	}
	p.closed = true
	go func() {
		windows.ClosePseudoConsole(p.console)
		close(p.gone)
	}()
}

func (p *conPTY) Kill() { windows.TerminateProcess(p.process, 1) }

// Close: after the shell ended (Wait). The output pipe stays open until the console is closed: it may still write.
func (p *conPTY) Close() error {
	p.Hangup()
	go func() {
		<-p.gone
		p.in.Close()
		p.out.Close()
		p.mu.Lock() // Kill and Busy are not called anymore; Wait has returned
		defer p.mu.Unlock()
		windows.CloseHandle(p.process)
	}()
	return nil
}
