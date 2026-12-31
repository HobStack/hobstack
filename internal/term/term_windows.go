package term

// Supported: Windows needs ConPTY, not written yet; the UI hides the button.
const Supported = false

func startShell(dir string, cols, rows uint16) (ptyProc, error) { return nil, ErrUnsupported }
