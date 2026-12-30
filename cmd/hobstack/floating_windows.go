//go:build windows

package main

import (
	"fmt"
	"log"
	"math"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"sync/atomic"
	"syscall"
	"time"
	"unsafe"

	"github.com/wailsapp/go-webview2/pkg/edge"

	"hobstack/internal/appprefs"
)

// The assistant's icon on the desktop, on Windows (Settings > General; floating_darwin.go is the macOS one, and says how it behaves).
// Three windows, always on top, none ever takes the focus from the app the user is in, all on one thread with its own message loop:
//   - icon: /float.html in a WebView2 with a clear background (the same data folder as HobStack's window, so one browser process);
//   - glass: over it, as good as invisible, takes the mouse: WebView2 would take the focus at a click;
//   - bubble: the words beside the icon, drawn here (bubblePixels), see-through for the mouse where it is clear.
//
// The cursor anywhere on the screens is heard through raw input (no hook in the way of the system's mouse), then looked at 30 times a
// second until it rests. Where things go is decided in floating_desk.go (pixels; tested). Not here yet: Quick Chat, and hiding
// while a video plays on the whole screen.

var (
	gdi32  = syscall.NewLazyDLL("gdi32.dll")
	dwmapi = syscall.NewLazyDLL("dwmapi.dll")
	shcore = syscall.NewLazyDLL("shcore.dll")

	pSetLayeredWindowAttributes = user32.NewProc("SetLayeredWindowAttributes")
	pUpdateLayeredWindow        = user32.NewProc("UpdateLayeredWindow")
	pRegisterRawInputDevices    = user32.NewProc("RegisterRawInputDevices")
	pEnumDisplayMonitors        = user32.NewProc("EnumDisplayMonitors")
	pGetForegroundWindow        = user32.NewProc("GetForegroundWindow")
	pSetCapture                 = user32.NewProc("SetCapture")
	pReleaseCapture             = user32.NewProc("ReleaseCapture")
	pSetTimer                   = user32.NewProc("SetTimer")
	pKillTimer                  = user32.NewProc("KillTimer")
	pDrawText                   = user32.NewProc("DrawTextW")
	pSystemParametersInfo       = user32.NewProc("SystemParametersInfoW")
	pGetDpiForMonitor           = shcore.NewProc("GetDpiForMonitor") // Windows 8.1+
	pDwmFlush                   = dwmapi.NewProc("DwmFlush")
	pCreateCompatibleDC         = gdi32.NewProc("CreateCompatibleDC")
	pDeleteDC                   = gdi32.NewProc("DeleteDC")
	pCreateDIBSection           = gdi32.NewProc("CreateDIBSection")
	pCreateFont                 = gdi32.NewProc("CreateFontW")
	pSelectObject               = gdi32.NewProc("SelectObject")
	pDeleteObject               = gdi32.NewProc("DeleteObject")
	pSetTextColor               = gdi32.NewProc("SetTextColor")
	pSetBkMode                  = gdi32.NewProc("SetBkMode")
	pGdiFlush                   = gdi32.NewProc("GdiFlush")
)

const (
	wmMouseActivate  = 0x0021
	wmDisplayChange  = 0x007E
	wmSettingChange  = 0x001A
	wmInput          = 0x00FF
	wmTimer          = 0x0113
	wmMouseMove      = 0x0200
	wmLButtonDown    = 0x0201
	wmCaptureChanged = 0x0215
	wmFloatEnd       = wmApp + 10 // the icon goes, with its thread
	wmFloatFront     = wmApp + 11 // HobStack's window became the active one (wparam 1) or no longer is (0)
	wmFloatStep      = wmApp + 12 // one more step of a throw

	wsPopup              = 0x80000000
	wsExTopmost          = 0x00000008
	wsExToolWindow       = 0x00000080 // not in the taskbar nor in Alt+Tab
	wsExLayered          = 0x00080000
	wsExNoRedirectionBmp = 0x00200000 // no surface of its own: what the page leaves clear shows the desktop
	wsExNoActivate       = 0x08000000

	swpNoSize     = 0x0001
	swpNoMove     = 0x0002
	swpShowWindow = 0x0040
	swpHideWindow = 0x0080
	hwndTopmost   = ^uintptr(0) // (HWND)-1

	maNoActivate = 3

	timerLook   = 1 // where the cursor is
	timerFade   = 2 // the bubble comes in or goes
	timerGone   = 3 // a lead's words had their time
	timerQuiet  = 4 // Quiet for 1 Hour is over
	timerLoad   = 5 // the page has not answered: load it again
	floatClickP = 4 // a press that moves less than this (points) is a click, not a drag
)

// floatHooks: set by main before the icon is shown.
var floatHooks struct {
	sync.Mutex
	root, page string
	open       func(chat bool)    // chat = on the newest unread lead's chat, else the assistant's
	openRoute  func(route string) // on a page ("#/p/3"), "" = as it was left
	closed     bool               // Close until Next Start; the setting stays on
}

// theFloat: the icon on screen, for the other goroutines.
var theFloat struct {
	sync.Mutex
	cur   *floatIcon
	fails int       // in a row: after 3 it is left alone until the next start
	quiet time.Time // Quiet for 1 Hour: until then no bubble but the reminders the user asked for
}

func floatingSupported() bool {
	ok, _ := windowAvailable()
	return ok
}

// the small window (quick) is only on macOS for now
func setFloatingHooks(root, page, quick string, open func(chat bool), openRoute func(route string)) {
	floatHooks.Lock()
	floatHooks.root, floatHooks.page, floatHooks.open, floatHooks.openRoute = root, page, open, openRoute
	floatHooks.Unlock()
}

// showFloating shows the icon at its saved place (or in the corner) or takes it away.
func showFloating(on bool) {
	floatHooks.Lock()
	floatHooks.closed = false
	floatHooks.Unlock()
	if !on {
		endFloating()
		return
	}
	theFloat.Lock()
	theFloat.fails = 0
	theFloat.Unlock()
	startFloating()
}

func startFloating() {
	theFloat.Lock()
	defer theFloat.Unlock()
	if theFloat.cur != nil {
		return
	}
	f := &floatIcon{done: make(chan struct{})}
	theFloat.cur = f
	go f.run()
}

// endFloating takes the icon away and waits until its page is closed (at most 3 s): before a restart the data folder must be free.
func endFloating() {
	theFloat.Lock()
	f := theFloat.cur
	theFloat.cur = nil
	theFloat.Unlock()
	if f == nil {
		return
	}
	f.quit.Store(true)
	if h := f.handle.Load(); h != 0 {
		pPostMessage.Call(h, wmFloatEnd, 0, 0)
	}
	select {
	case <-f.done:
	case <-time.After(3 * time.Second):
	}
}

func floatClosed() bool {
	floatHooks.Lock()
	defer floatHooks.Unlock()
	return floatHooks.closed
}

// closeFloating: Close until Next Start. The menu next to the clock gets a row that brings it back.
func closeFloating() {
	floatHooks.Lock()
	floatHooks.closed = true
	floatHooks.Unlock()
	endFloating()
}

// floatAppActive: HobStack's own window came forward (the icon hides: it is there to reach HobStack from the other apps) or went back.
func floatAppActive(on bool) {
	theFloat.Lock()
	f := theFloat.cur
	theFloat.Unlock()
	if f == nil {
		return
	}
	front := uintptr(0)
	if on {
		front = 1
	}
	if h := f.handle.Load(); h != 0 {
		pPostMessage.Call(h, wmFloatFront, front, 0)
	}
}

// floatIcon: one showing of the icon. Everything but the first fields belongs to its thread.
type floatIcon struct {
	quit   atomic.Bool
	handle atomic.Uintptr // glass, once the windows exist
	done   chan struct{}  // closed when its windows and page are gone

	icon, glass, bubble uintptr
	web                 *edge.Chromium
	embedding, ended    bool
	page                string

	x, y    int // the icon's top left corner
	scale   float64
	heard   bool // the page answered: there is something to show
	live    bool // it draws the assistant
	front   bool // HobStack's window is the active one
	shown   bool
	menuing bool // its menu is open: the eyes rest

	following bool // timerLook runs
	cursor    point
	moved     time.Time // when the cursor last moved

	pressed, dragging, caught bool
	start                     point    // the cursor at the press
	grabX, grabY              float64  // where on the icon it was pressed, in points
	hand                      [4]point // the last places of the drag and when, the newest first: the speed it is let go with
	handAt                    [4]time.Time
	flight                    *floatFlight

	words              floatMessage
	bubbleOn           bool
	bubbleW, bubbleH   int
	bubblePad          int
	bubbleMask         []byte // the text, as bubblePixels takes it
	bubbleScale        float64
	spot               bubbleSpot
	bubblePx           []byte
	bubbleAt, bubbleTo float64 // how visible it is, and is to become
}

type floatFlight struct {
	way   []deskPoint
	start time.Time
	over  atomic.Bool
}

var floats sync.Map // HWND -> *floatIcon

var registerFloatClass = sync.OnceValue(func() error {
	inst, _, _ := pGetModuleHandle.Call(0)
	hand, _, _ := pLoadCursor.Call(0, 32649) // IDC_HAND
	wc := wndClassEx{LpfnWndProc: syscall.NewCallback(floatWndProc), HInstance: inst, HCursor: hand, LpszClassName: utf16("HobStackFloat")}
	wc.CbSize = uint32(unsafe.Sizeof(wc))
	if r, _, err := pRegisterClassEx.Call(uintptr(unsafe.Pointer(&wc))); r == 0 && err != syscall.Errno(errClassAlreadyExists) {
		return fmt.Errorf("RegisterClassEx: %v", err)
	}
	return nil
})

func (f *floatIcon) run() {
	runtime.LockOSThread() // never unlocked: the thread ends with the icon
	pCoInitializeEx.Call(0, coinitApartmentThreaded)
	if pSetThreadDpiAwarenessCtx.Find() == nil {
		pSetThreadDpiAwarenessCtx.Call(dpiPerMonitorAwareV2)
	}
	floatHooks.Lock()
	root := floatHooks.root
	f.page = floatHooks.page
	floatHooks.Unlock()

	screens := deskScreens()
	f.x, f.y = deskOrigin(appprefs.Load(root).FloatPos, screens)
	f.scale = 1
	if len(screens) > 0 {
		f.scale = deskScreenAt(f.x, f.y, screens).Scale
	}
	if err := f.create(); err != nil {
		f.fail(err)
		return
	}
	f.handle.Store(f.glass)

	web := edge.NewChromium()
	web.DataPath = filepath.Join(root, "webview2")
	web.SetErrorCallback(func(err error) {
		if err == nil {
			return
		}
		f.fail(err)
		// the library would stop the whole process after this callback: it never returns
		(&winThread{}).pump()
		select {}
	})
	web.MessageCallback = func(raw string, _ *edge.ICoreWebView2, _ *edge.ICoreWebView2WebMessageReceivedEventArgs) {
		f.onMessage(parseFloatMessage(raw))
	}
	web.ProcessFailedCallback = f.onProcessFailed
	f.web = web
	f.embedding = true
	web.Embed(f.icon) // pumps messages until the page can load
	f.embedding = false
	clearWebView2Env()
	if f.quit.Load() || f.ended {
		f.end()
		return
	}
	web.SetBackgroundColour(0, 0, 0, 0)
	f.pageScale()
	web.Resize()
	f.load()

	front, _, _ := pGetForegroundWindow.Call()
	theWindow.mu.Lock()
	f.front = front != 0 && front == theWindow.ready
	theWindow.mu.Unlock()
	theFloat.Lock()
	quiet := time.Until(theFloat.quiet)
	theFloat.Unlock()
	if quiet > 0 {
		f.timer(timerQuiet, quiet)
	}
	(&winThread{}).pump() // until end's PostQuitMessage
}

func (f *floatIcon) create() error {
	if err := registerFloatClass(); err != nil {
		return err
	}
	inst, _, _ := pGetModuleHandle.Call(0)
	size := f.size()
	window := func(ex, owner uintptr) (uintptr, error) {
		h, _, err := pCreateWindowEx.Call(ex|wsExTopmost|wsExToolWindow|wsExNoActivate, uintptr(unsafe.Pointer(utf16("HobStackFloat"))),
			uintptr(unsafe.Pointer(utf16("HobStack icon"))), wsPopup, uintptr(f.x), uintptr(f.y), uintptr(size), uintptr(size), owner, 0, inst, 0)
		if h == 0 {
			return 0, fmt.Errorf("CreateWindowEx: %v", err)
		}
		floats.Store(h, f)
		return h, nil
	}
	var err error
	if f.icon, err = window(wsExNoRedirectionBmp, 0); err != nil {
		return err
	}
	// an owned window stays above its owner and goes with it
	if f.glass, err = window(wsExLayered, f.icon); err != nil {
		return err
	}
	pSetLayeredWindowAttributes.Call(f.glass, 0, 1, 2 /* LWA_ALPHA */) // 1 of 255: not seen, but the mouse finds it
	f.bubble, err = window(wsExLayered, f.icon)
	return err
}

// end: on its thread. The windows, the page and the thread go.
func (f *floatIcon) end() {
	f.ended = true
	if f.embedding {
		return // run goes on with it, as Embed returns: without its loop's messages it would not
	}
	f.destroy()
	pPostQuitMessage.Call(0)
}

func (f *floatIcon) destroy() {
	f.stopFlight()
	f.handle.Store(0)
	if f.glass != 0 {
		f.rawInput(false)
	}
	if f.web != nil {
		if ctl := f.web.GetController(); ctl != nil {
			closeController(ctl)
		}
		f.web = nil
	}
	for _, h := range []uintptr{f.bubble, f.glass, f.icon} {
		if h != 0 {
			floats.Delete(h)
			pDestroyWindow.Call(h)
		}
	}
	f.bubble, f.glass, f.icon = 0, 0, 0
	select {
	case <-f.done:
	default:
		close(f.done)
	}
}

// fail: WebView2 did not start, or stopped. Another try after 5 s, 3 at most in a row.
func (f *floatIcon) fail(err error) {
	if f.icon == 0 && f.ended {
		return
	}
	f.ended = true
	f.destroy()
	theFloat.Lock()
	mine := theFloat.cur == f
	if mine {
		theFloat.cur = nil
		theFloat.fails++
	}
	again := mine && theFloat.fails < 3
	theFloat.Unlock()
	log.Printf("desktop icon: %v", err)
	if !again {
		return
	}
	time.AfterFunc(5*time.Second, func() {
		if floatClosed() {
			return
		}
		floatHooks.Lock()
		root := floatHooks.root
		floatHooks.Unlock()
		if appprefs.Load(root).FloatingOn() { // not turned off meanwhile
			startFloating()
		}
	})
}

func (f *floatIcon) onProcessFailed(_ *edge.ICoreWebView2, args *edge.ICoreWebView2ProcessFailedEventArgs) {
	kind, err := args.GetProcessFailedKind()
	if err != nil {
		return
	}
	switch kind {
	case edge.COREWEBVIEW2_PROCESS_FAILED_KIND_BROWSER_PROCESS_EXITED:
		f.fail(fmt.Errorf("the WebView2 browser process exited"))
		pPostQuitMessage.Call(0)
	case edge.COREWEBVIEW2_PROCESS_FAILED_KIND_RENDER_PROCESS_EXITED:
		f.heard, f.live = false, false
		f.look()
		f.timer(timerLoad, 5*time.Second)
	}
}

// load: the page, and once more every 10 s until it answers.
func (f *floatIcon) load() {
	f.web.Navigate(f.page)
	f.timer(timerLoad, 10*time.Second)
}

func (f *floatIcon) timer(id uintptr, after time.Duration) {
	pSetTimer.Call(f.glass, id, uintptr(max(after.Milliseconds(), 1)), 0)
}
func (f *floatIcon) stopTimer(id uintptr) { pKillTimer.Call(f.glass, id) }

func (f *floatIcon) tell(js string) {
	if f.live && f.web != nil {
		f.web.Eval("window.hsFloatButton && hsFloatButton." + js)
	}
}

func (f *floatIcon) onMessage(m floatMessage) {
	switch m.Kind {
	case "ready", "none":
		f.stopTimer(timerLoad)
		theFloat.Lock()
		theFloat.fails = 0
		theFloat.Unlock()
		f.heard, f.live = true, m.Kind == "ready"
		f.look()
	case "bubble":
		if m.Line == "" {
			f.hideBubble()
		} else {
			f.say(m)
		}
	}
}

// look: the icon is on screen when its page has something to draw and HobStack itself is not in front.
func (f *floatIcon) look() {
	show := f.heard && !f.front
	if show == f.shown || f.web == nil {
		return
	}
	f.shown = show
	if ctl := f.web.GetController(); ctl != nil {
		_ = ctl.PutIsVisible(show) // a page not on screen draws nothing
	}
	if !show {
		f.stopFlight()
		f.hideBubble()
		f.stopFollowing()
		f.rawInput(false)
		for _, h := range []uintptr{f.glass, f.icon} {
			pSetWindowPos.Call(h, 0, 0, 0, 0, 0, swpNoSize|swpNoMove|swpNoZOrder|swpNoActivate|swpHideWindow)
		}
		return
	}
	for _, h := range []uintptr{f.icon, f.glass} {
		pSetWindowPos.Call(h, hwndTopmost, 0, 0, 0, 0, swpNoSize|swpNoMove|swpNoActivate|swpShowWindow)
	}
	f.rawInput(true)
	f.tell("back()") // what is still unread is said again
}

// ---------- its place ----------

func (f *floatIcon) size() int { return deskScreen{Scale: f.scale}.iconSize() }

func (f *floatIcon) screen() (deskScreen, bool) {
	screens := deskScreens()
	if len(screens) == 0 {
		return deskScreen{}, false
	}
	half := f.size() / 2
	return deskScreenAt(f.x+half, f.y+half, screens), true
}

func (f *floatIcon) moveTo(x, y int) {
	f.x, f.y = x, y
	size := uintptr(f.size())
	for _, h := range []uintptr{f.icon, f.glass} { // on a screen with another scale the first one brings WM_DPICHANGED
		pSetWindowPos.Call(h, 0, uintptr(x), uintptr(y), size, size, swpNoZOrder|swpNoActivate)
	}
	f.moveBubble()
}

// rescale: the icon came on a screen with another scale.
func (f *floatIcon) rescale(scale float64) {
	if scale == f.scale {
		return
	}
	f.scale = scale
	f.pageScale()
	f.moveTo(f.x, f.y)
}

func (f *floatIcon) pageScale() {
	if f.web == nil {
		return
	}
	if ctl := f.web.GetController(); ctl != nil {
		if c3 := ctl.GetICoreWebView2Controller3(); c3 != nil {
			if err := putRasterScale(c3, f.scale); err != nil {
				log.Printf("desktop icon: %v", err)
			}
		}
	}
}

// settle: after a drag it is pulled fully inside its screen, and the place is kept (keep).
func (f *floatIcon) settle(keep bool) {
	s, ok := f.screen()
	if !ok {
		return
	}
	if p := deskClamp(f.x, f.y, s); p.X != f.x || p.Y != f.y {
		f.moveTo(p.X, p.Y)
	}
	if !keep {
		return
	}
	at := appprefs.Point{X: float64(f.x), Y: float64(f.y)}
	floatHooks.Lock()
	root := floatHooks.root
	floatHooks.Unlock()
	go func() {
		if err := appprefs.Update(root, func(p *appprefs.Prefs) { p.FloatPos = &at }); err != nil {
			log.Printf("desktop icon: save position: %v", err)
		}
	}()
}

var deskFound struct {
	sync.Mutex
	screens []deskScreen
}

var deskMonitor = sync.OnceValue(func() uintptr {
	return syscall.NewCallback(func(mon, dc, rc, param uintptr) uintptr {
		mi := monitorInfo{}
		mi.CbSize = uint32(unsafe.Sizeof(mi))
		if r, _, _ := pGetMonitorInfo.Call(mon, uintptr(unsafe.Pointer(&mi))); r == 0 {
			return 1
		}
		scale := 1.0
		if pGetDpiForMonitor.Find() == nil {
			var dx, dy uint32
			if hr, _, _ := pGetDpiForMonitor.Call(mon, 0 /* MDT_EFFECTIVE_DPI */, uintptr(unsafe.Pointer(&dx)), uintptr(unsafe.Pointer(&dy))); hr == 0 {
				scale = scaleFromDPI(dy)
			}
		}
		w := mi.RcWork
		s := deskScreen{int(w.Left), int(w.Top), int(w.Right - w.Left), int(w.Bottom - w.Top), scale}
		if mi.DwFlags&1 != 0 { // MONITORINFOF_PRIMARY: the first
			deskFound.screens = append([]deskScreen{s}, deskFound.screens...)
		} else {
			deskFound.screens = append(deskFound.screens, s)
		}
		return 1
	})
})

// deskScreens: the monitors' work areas, the main one first (on the icon's thread, which sees real pixels).
func deskScreens() []deskScreen {
	deskFound.Lock()
	defer deskFound.Unlock()
	deskFound.screens = nil
	pEnumDisplayMonitors.Call(0, 0, deskMonitor(), 0)
	return deskFound.screens
}

func cursorPos() point {
	var p point
	pGetCursorPos.Call(uintptr(unsafe.Pointer(&p)))
	return p
}

// ---------- the cursor ----------

type rawInputDevice struct {
	UsagePage, Usage uint16
	Flags            uint32
	Target           uintptr
}

// rawInput: hear that the mouse moves, over any app. Off while the look timer runs: a fast mouse sends a thousand messages a second.
func (f *floatIcon) rawInput(on bool) {
	d := rawInputDevice{UsagePage: 1, Usage: 2, Flags: 0x1 /* RIDEV_REMOVE */}
	if on {
		d.Flags, d.Target = 0x100 /* RIDEV_INPUTSINK */, f.glass
	}
	pRegisterRawInputDevices.Call(uintptr(unsafe.Pointer(&d)), 1, unsafe.Sizeof(d))
}

func (f *floatIcon) follow() {
	if f.following || f.menuing || !f.live || !f.shown {
		return
	}
	f.following = true
	f.moved = time.Now()
	f.rawInput(false)
	f.timer(timerLook, time.Second/30)
	f.watch()
}

func (f *floatIcon) stopFollowing() {
	if !f.following {
		return
	}
	f.following = false
	f.stopTimer(timerLook)
	if f.shown {
		f.rawInput(true)
	}
}

func (f *floatIcon) watch() {
	if p := cursorPos(); p != f.cursor {
		f.cursor = p
		f.moved = time.Now()
		f.tell(fmt.Sprintf("move(%.1f, %.1f)", float64(int(p.X)-f.x)/f.scale, float64(int(p.Y)-f.y)/f.scale))
	}
	if f.menuing || time.Since(f.moved) > time.Second {
		f.stopFollowing()
	}
}

// ---------- the mouse ----------

func (f *floatIcon) press() {
	f.caught = f.flight != nil
	f.stopFlight()
	p, now := cursorPos(), time.Now()
	f.pressed, f.dragging, f.start = true, false, p
	f.grabX, f.grabY = float64(int(p.X)-f.x)/f.scale, float64(int(p.Y)-f.y)/f.scale
	for i := range f.hand {
		f.hand[i], f.handAt[i] = p, now
	}
	pSetCapture.Call(f.glass)
}

func (f *floatIcon) drag() {
	if !f.pressed {
		f.follow()
		return
	}
	p, now := cursorPos(), time.Now()
	if !f.dragging && math.Hypot(float64(p.X-f.start.X), float64(p.Y-f.start.Y)) < floatClickP*f.scale {
		return
	}
	f.dragging = true
	if now.Sub(f.handAt[0]) > 15*time.Millisecond { // 4 of them: the last 60 ms or so
		copy(f.hand[1:], f.hand[:3])
		copy(f.handAt[1:], f.handAt[:3])
		f.hand[0], f.handAt[0] = p, now
	}
	f.moveTo(int(p.X)-int(math.Round(f.grabX*f.scale)), int(p.Y)-int(math.Round(f.grabY*f.scale)))
	f.tell(fmt.Sprintf("drag(%.1f, %.1f)", float64(p.X)/f.scale, float64(p.Y)/f.scale)) // in circles: it gets dizzy
}

// release: let go, or the press was taken from it (lost: another window took the mouse).
func (f *floatIcon) release(lost bool) {
	if !f.pressed {
		return
	}
	dragging := f.dragging
	f.pressed, f.dragging = false, false
	pReleaseCapture.Call()
	if !dragging {
		if f.caught {
			f.settle(true)
		}
		switch {
		case lost:
		case f.live:
			f.tell("press()")
		default: // no assistant: the icon is HobStack's
			f.openApp("")
		}
		return
	}
	f.tell("drop()")
	if lost || !f.throw() {
		f.settle(true)
	}
}

// throw: let go while the hand moves fast, it flies on to the edge of its screen; false = a plain drop (also when the hand had stopped).
func (f *floatIcon) throw() bool {
	now := time.Now()
	took := now.Sub(f.handAt[3]).Seconds()
	if now.Sub(f.handAt[0]) > 60*time.Millisecond || took < 0.01 {
		return false
	}
	s, ok := f.screen()
	if !ok {
		return false
	}
	p := cursorPos()
	vx, vy := float64(p.X-f.hand[3].X)/took, float64(p.Y-f.hand[3].Y)/took
	way, ms := deskThrow(f.x, f.y, vx, vy, s)
	if len(way) == 0 {
		return false
	}
	end := way[len(way)-1]
	var animate int32 = 1
	pSystemParametersInfo.Call(0x1042 /* SPI_GETCLIENTAREAANIMATION */, 0, uintptr(unsafe.Pointer(&animate)), 0)
	if animate == 0 {
		f.moveTo(end.X, end.Y)
		f.settle(true)
		return true
	}
	dir := 1
	if vx < 0 {
		dir = -1
	}
	wall := end.X <= s.X+1 || end.X+s.iconSize() >= s.X+s.W-1
	f.tell(fmt.Sprintf("fly(%d, %.0f, %t)", dir, ms, wall))
	fl := &floatFlight{way: way, start: now}
	f.flight = fl
	glass := f.glass
	go func() { // a step for every picture the screen draws
		for !fl.over.Load() {
			if hr, _, _ := pDwmFlush.Call(); hr != 0 {
				time.Sleep(8 * time.Millisecond)
			}
			pPostMessage.Call(glass, wmFloatStep, 0, 0)
		}
	}()
	return true
}

func (f *floatIcon) step() {
	fl := f.flight
	if fl == nil {
		return
	}
	i := min(int(time.Since(fl.start).Seconds()*floatRate), len(fl.way)-1)
	f.moveTo(fl.way[i].X, fl.way[i].Y)
	if i == len(fl.way)-1 {
		f.stopFlight()
		f.settle(true)
	}
}

func (f *floatIcon) stopFlight() {
	if f.flight != nil {
		f.flight.over.Store(true)
		f.flight = nil
	}
}

// ---------- the bubble ----------

func (f *floatIcon) say(m floatMessage) {
	theFloat.Lock()
	quiet := time.Now().Before(theFloat.quiet)
	theFloat.Unlock()
	if !f.shown || quiet && !m.Asked {
		return // said again as the icon comes back
	}
	f.words = m
	if !f.writeBubble() {
		return
	}
	f.stopTimer(timerGone)
	f.bubbleOn = true
	f.bubbleAt, f.bubbleTo = 0, 1
	f.moveBubble()
	pSetWindowPos.Call(f.bubble, hwndTopmost, 0, 0, 0, 0, swpNoSize|swpNoMove|swpNoActivate|swpShowWindow)
	f.timer(timerFade, 16*time.Millisecond)
	if m.Fade > 0 {
		f.timer(timerGone, time.Duration(m.Fade)*time.Millisecond)
	}
}

func (f *floatIcon) hideBubble() {
	if !f.bubbleOn {
		return
	}
	f.bubbleOn = false
	f.stopTimer(timerGone)
	f.bubbleTo = 0
	f.timer(timerFade, 16*time.Millisecond)
}

// fade: 180 ms in or out.
func (f *floatIcon) fade() {
	if f.bubbleAt < f.bubbleTo {
		f.bubbleAt = min(f.bubbleAt+0.09, f.bubbleTo)
	} else {
		f.bubbleAt = max(f.bubbleAt-0.09, f.bubbleTo)
	}
	f.paintBubble()
	if f.bubbleAt != f.bubbleTo {
		return
	}
	f.stopTimer(timerFade)
	if f.bubbleTo == 0 {
		pShowWindow.Call(f.bubble, swHide)
	}
}

// gone: a lead's words go by themselves, but not from under the cursor.
func (f *floatIcon) gone() {
	if !f.bubbleOn {
		f.stopTimer(timerGone)
		return
	}
	p := cursorPos()
	x, y := int(p.X)-f.spot.X, int(p.Y)-f.spot.Y
	if x >= 0 && y >= 0 && x < f.bubbleW && y < f.bubbleH {
		f.timer(timerGone, time.Second)
		return
	}
	f.hideBubble()
	f.tell("gone()")
}

// moveBubble: beside the icon; drawn again only when its side or its tail changes.
func (f *floatIcon) moveBubble() {
	if !f.bubbleOn {
		return
	}
	s, ok := f.screen()
	if !ok {
		return
	}
	if s.Scale != f.bubbleScale && !f.writeBubble() {
		return
	}
	was := f.spot
	f.spot = placeBubble(f.x, f.y, f.bubbleW, f.bubbleH, s)
	if f.bubblePx == nil || f.spot.Left != was.Left || f.spot.Tail != was.Tail {
		f.bubblePx = bubblePixels(f.bubbleW, f.bubbleH, f.bubblePad, f.spot.Left, f.spot.Tail, f.bubbleScale, f.textMask())
		f.paintBubble()
		return
	}
	pSetWindowPos.Call(f.bubble, 0, uintptr(f.spot.X-f.bubblePad), uintptr(f.spot.Y-f.bubblePad), 0, 0, swpNoSize|swpNoZOrder|swpNoActivate)
}

// textMask: the letters where they are in the bubble; the tail takes its room on one side or the other.
func (f *floatIcon) textMask() []byte {
	tail := int(math.Round(bubbleTail * f.bubbleScale))
	bodyW := f.bubbleW - tail
	at := tail
	if f.spot.Left {
		at = 0
	}
	out := make([]byte, f.bubbleW*f.bubbleH)
	for y := 0; y < f.bubbleH; y++ {
		copy(out[y*f.bubbleW+at:], f.bubbleMask[y*bodyW:(y+1)*bodyW])
	}
	return out
}

type bitmapInfoHeader struct {
	Size                     uint32
	Width, Height            int32
	Planes, BitCount         uint16
	Compression, SizeImage   uint32
	XPelsPerMeter, YPelsPerM int32
	ClrUsed, ClrImportant    uint32
	colors                   [4]byte
}

// memoryPicture: a picture of w x h pixels (B G R A, rows from the top) that Windows can draw in, for the time of draw.
func memoryPicture(w, h int, draw func(dc uintptr, px []byte)) bool {
	dc, _, _ := pCreateCompatibleDC.Call(0)
	if dc == 0 {
		return false
	}
	defer pDeleteDC.Call(dc)
	bi := bitmapInfoHeader{Width: int32(w), Height: -int32(h), Planes: 1, BitCount: 32}
	bi.Size = 40 // without colors
	var bits unsafe.Pointer
	bmp, _, _ := pCreateDIBSection.Call(dc, uintptr(unsafe.Pointer(&bi)), 0, uintptr(unsafe.Pointer(&bits)), 0, 0)
	if bmp == 0 || bits == nil {
		return false
	}
	defer pDeleteObject.Call(bmp)
	old, _, _ := pSelectObject.Call(dc, bmp)
	defer pSelectObject.Call(dc, old)
	draw(dc, unsafe.Slice((*byte)(bits), w*h*4))
	return true
}

// writeBubble: the words set in lines, for the scale of the icon's screen: the bubble's size and its letters.
func (f *floatIcon) writeBubble() bool {
	s, ok := f.screen()
	text := utf16(f.words.Line)
	if !ok || text == nil {
		return false
	}
	k := s.Scale
	px := func(v float64) int { return int(math.Round(v * k)) }
	font, _, _ := pCreateFont.Call(uintptr(-px(14)), 0, 0, 0, 600, 0, 0, 0, 1 /* DEFAULT_CHARSET */, 0, 0, 4 /* ANTIALIASED_QUALITY */, 0,
		uintptr(unsafe.Pointer(utf16("Segoe UI"))))
	if font == 0 {
		return false
	}
	defer pDeleteObject.Call(font)
	const format = 0x10 | 0x800 | 0x2000 // DT_WORDBREAK | DT_NOPREFIX | DT_EDITCONTROL (a long word breaks too)
	rc := rect32{Right: int32(px(bubbleText))}
	memoryPicture(1, 1, func(dc uintptr, _ []byte) {
		old, _, _ := pSelectObject.Call(dc, font)
		pDrawText.Call(dc, uintptr(unsafe.Pointer(text)), ^uintptr(0), uintptr(unsafe.Pointer(&rc)), format|0x400 /* DT_CALCRECT */)
		pSelectObject.Call(dc, old)
	})
	if rc.Right <= 0 || rc.Bottom <= 0 {
		return false
	}
	bodyW, h := int(rc.Right)+px(28), min(int(rc.Bottom), px(200))+px(20)
	mask := make([]byte, bodyW*h)
	ok = memoryPicture(bodyW, h, func(dc uintptr, pic []byte) {
		old, _, _ := pSelectObject.Call(dc, font)
		pSetBkMode.Call(dc, 1 /* TRANSPARENT */)
		pSetTextColor.Call(dc, 0xFFFFFF) // white on black: how white a pixel is = how much of it the letters cover
		in := rect32{int32(px(14)), int32(px(10)), int32(px(14)) + rc.Right, int32(h - px(10))}
		pDrawText.Call(dc, uintptr(unsafe.Pointer(text)), ^uintptr(0), uintptr(unsafe.Pointer(&in)), format)
		pGdiFlush.Call()
		pSelectObject.Call(dc, old)
		for i := range mask {
			mask[i] = pic[4*i+1]
		}
	})
	if !ok {
		return false
	}
	f.bubbleW, f.bubbleH, f.bubblePad = bodyW+px(bubbleTail), h, px(bubbleShadow)
	f.bubbleMask, f.bubbleScale, f.bubblePx = mask, k, nil
	return true
}

// paintBubble gives Windows the picture, as visible as bubbleAt says.
func (f *floatIcon) paintBubble() {
	w, h := f.bubbleW+2*f.bubblePad, f.bubbleH+2*f.bubblePad
	if len(f.bubblePx) != w*h*4 {
		return
	}
	memoryPicture(w, h, func(dc uintptr, pic []byte) {
		copy(pic, f.bubblePx)
		at := point{int32(f.spot.X - f.bubblePad), int32(f.spot.Y - f.bubblePad)}
		size, from := point{int32(w), int32(h)}, point{}
		blend := [4]byte{0 /* AC_SRC_OVER */, 0, byte(math.Round(255 * f.bubbleAt)), 1 /* AC_SRC_ALPHA */}
		pUpdateLayeredWindow.Call(f.bubble, 0, uintptr(unsafe.Pointer(&at)), uintptr(unsafe.Pointer(&size)), dc,
			uintptr(unsafe.Pointer(&from)), 0, uintptr(unsafe.Pointer(&blend)), 2 /* ULW_ALPHA */)
	})
}

// ---------- its menu ----------

// deskMenu: what works and what waits on the user (menubar_logic.go buildMenu), as the notification loop last saw it.
var deskMenu struct {
	sync.Mutex
	state menuState
	open  func(url string)
}

func setMenuState(m menuState, openURL func(url string)) {
	deskMenu.Lock()
	deskMenu.state, deskMenu.open = m, openURL
	deskMenu.Unlock()
}

func (f *floatIcon) menu() {
	m, _, _ := pCreatePopupMenu.Call()
	if m == 0 {
		return
	}
	defer pDestroyMenu.Call(m)
	const (
		cmdQuiet = iota + 1
		cmdSettings
		cmdClose
		cmdApp
		cmdRows        // the first of the rows
		grayed   = 0x1 // MF_GRAYED
		checked  = 0x8 // MF_CHECKED
		quietFor = 1 * time.Hour
	)
	add := func(flags, id uintptr, text string) {
		pAppendMenu.Call(m, flags, id, uintptr(unsafe.Pointer(utf16(text))))
	}
	line := func() { pAppendMenu.Call(m, mfSeparator, 0, 0) }
	add(mfString, cmdApp, "Open HobStack")
	line()

	deskMenu.Lock()
	st, openURL := deskMenu.state, deskMenu.open
	deskMenu.Unlock()
	var urls []string
	section := func(title string, rows []menuRow, more int) {
		if len(rows) == 0 {
			return
		}
		add(grayed, 0, title)
		row := func(text, right, url string) {
			text = strings.ReplaceAll(strings.ReplaceAll(text, "\x00", ""), "&", "&&") // a single & would underline the next letter
			if right != "" {
				text += "\t" + right
			}
			add(mfString, uintptr(cmdRows+len(urls)), text)
			urls = append(urls, url)
		}
		for _, r := range rows {
			row(r.Text, r.Right, r.URL)
		}
		if more > 0 {
			row(fmt.Sprintf("+%d more", more), "", st.OpenURL)
		}
		line()
	}
	section("Running", st.Run, st.MoreRun)
	section("Waiting on you", st.Wait, st.MoreWait)

	theFloat.Lock()
	until := theFloat.quiet
	theFloat.Unlock()
	quiet := time.Now().Before(until)
	if f.live {
		if quiet {
			add(checked, cmdQuiet, "Quiet until "+until.Format("15:04"))
		} else {
			add(mfString, cmdQuiet, "Quiet for 1 Hour")
		}
		add(mfString, cmdSettings, "Settings…")
		line()
	}
	add(mfString, cmdClose, "Close until Next Start")

	f.menuing = true
	f.tell("rest()")
	before, _, _ := pGetForegroundWindow.Call()
	pSetForegroundWindow.Call(f.glass) // without it the menu does not close when you click elsewhere
	p := cursorPos()
	cmd, _, _ := pTrackPopupMenu.Call(m, tpmFlags, uintptr(p.X), uintptr(p.Y), 0, f.glass, 0)
	pPostMessage.Call(f.glass, wmNull, 0, 0)
	f.menuing = false
	if f.ended {
		return // taken away while the menu was open
	}
	if now, _, _ := pGetForegroundWindow.Call(); before != 0 && now == f.glass && cmd < cmdSettings {
		pSetForegroundWindow.Call(before) // nothing opens: the app the user was in goes on
	}
	switch {
	case cmd == cmdQuiet:
		f.setQuiet(quiet, quietFor)
	case cmd == cmdSettings:
		f.openApp("#/kai/settings")
	case cmd == cmdClose:
		pSetForegroundWindow.Call(before)
		go closeFloating()
	case cmd == cmdApp:
		f.openApp("")
	case cmd >= cmdRows && int(cmd)-cmdRows < len(urls) && openURL != nil:
		go openURL(urls[int(cmd)-cmdRows])
	}
}

// setQuiet turns the quiet off (was) or on for this long.
func (f *floatIcon) setQuiet(was bool, long time.Duration) {
	until := time.Time{}
	if !was {
		until = time.Now().Add(long)
	}
	theFloat.Lock()
	theFloat.quiet = until
	theFloat.Unlock()
	if was {
		f.stopTimer(timerQuiet)
		f.tell("back()")
		return
	}
	f.hideBubble()
	f.timer(timerQuiet, long)
}

func (f *floatIcon) openApp(route string) {
	floatHooks.Lock()
	open := floatHooks.openRoute
	floatHooks.Unlock()
	if open != nil {
		go open(route)
	}
}

// bubbleClick: what is unread is read in HobStack: the lead's chat, or the assistant's.
func (f *floatIcon) bubbleClick() {
	if !f.words.Lead {
		f.openApp("#/kai")
		return
	}
	floatHooks.Lock()
	open := floatHooks.open
	floatHooks.Unlock()
	if open != nil {
		go open(true)
	}
}

// ---------- the messages ----------

func floatWndProc(hwnd, message, wparam, lparam uintptr) uintptr {
	v, _ := floats.Load(hwnd)
	f, _ := v.(*floatIcon)
	if f != nil {
		if r, ok := f.on(hwnd, uint32(message), wparam); ok {
			return r
		}
	}
	r, _, _ := pDefWindowProc.Call(hwnd, message, wparam, lparam)
	return r
}

// on: a message of one of the three windows; false = Windows does what it usually does.
func (f *floatIcon) on(hwnd uintptr, message uint32, wparam uintptr) (uintptr, bool) {
	switch message {
	case wmMouseActivate:
		return maNoActivate, true
	case wmDpiChanged:
		if hwnd == f.icon {
			f.rescale(scaleFromDPI(uint32(wparam >> 16 & 0xffff)))
		}
		return 0, true
	case wmSize:
		if hwnd == f.icon && f.web != nil && !f.embedding {
			f.web.Resize()
		}
		return 0, true
	case wmClose: // Alt+F4 while its menu is open: it is not a window to close
		return 0, true
	}
	if hwnd == f.bubble && message == wmLButtonUp && f.bubbleOn {
		f.bubbleClick()
		return 0, true
	}
	if hwnd != f.glass {
		return 0, false
	}
	switch message {
	case wmInput:
		f.follow()
		return 0, false // Windows frees the input's data
	case wmMouseMove:
		f.drag()
	case wmLButtonDown:
		f.press()
	case wmLButtonUp:
		f.release(false)
	case wmCaptureChanged:
		f.release(true)
	case wmRButtonUp:
		if !f.pressed {
			f.menu()
		}
	case wmTimer:
		switch wparam {
		case timerLook:
			f.watch()
		case timerFade:
			f.fade()
		case timerGone:
			f.gone()
		case timerQuiet:
			f.stopTimer(timerQuiet)
			f.tell("back()") // what is still unread is said again
		case timerLoad:
			if !f.heard && f.web != nil {
				f.load()
			}
		}
	case wmFloatStep:
		f.step()
	case wmFloatFront:
		f.front = wparam != 0
		f.look()
	case wmFloatEnd:
		f.end()
	case wmDisplayChange, wmSettingChange: // a monitor came or went, the taskbar moved
		if !f.pressed && f.flight == nil {
			f.settle(false)
		}
		return 0, false
	default:
		return 0, false
	}
	return 0, true
}
