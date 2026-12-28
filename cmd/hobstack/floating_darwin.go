//go:build darwin && cgo

package main

// The floating button on the desktop (Settings > App): the assistant's icon, alive (a small page of the app, /float.html, in a
// transparent web view; HobStack's own icon until that page is ready) above all windows, on every Space
// and over full-screen apps. A borderless, non-activating NSPanel: clicking it does not take the focus from the
// app the user is in (openUI brings HobStack forward afterwards). A press that moves less than 4 pt is a click
// (goFloatClick); a longer one drags the panel and saves its origin when released (goFloatMoved). The exported
// functions are in floating_exports_darwin.go; where the button goes is decided by floatOrigin (floating_logic.go).
// While HobStack itself is the active app (its window in front) the button is hidden: it is there to reach HobStack
// from the other apps. It comes back when another app becomes active.

/*
#cgo CFLAGS: -x objective-c -fobjc-arc
#cgo LDFLAGS: -framework Cocoa -framework WebKit
#import <Cocoa/Cocoa.h>
#import <WebKit/WebKit.h>
#include <stdlib.h>

extern void goFloatClick(int);
extern void goFloatMoved(double x, double y);

#define HS_FLOAT_SIZE 90.0 // floatSize in floating_logic.go
#define HS_FLOAT_ICON 60.0 // HobStack's own icon, in the middle
#define HS_FLOAT_CLICK 4.0 // a press that moves less than this is a click, not a drag

@interface HSFloatPanel : NSPanel
@end
@implementation HSFloatPanel
- (BOOL)canBecomeKeyWindow { return NO; }
- (BOOL)canBecomeMainWindow { return NO; }
@end

@interface HSFloatView : NSView <WKNavigationDelegate, WKScriptMessageHandler>
@property (strong) NSImage *image;
@property (strong) NSURL *page;
@property (strong) WKWebView *web;
@property BOOL news;            // it said something unread: a click opens its chat
@property BOOL following;       // look runs
@property NSPoint cursor;       // where the page last heard the cursor is
@property NSTimeInterval moved; // when it last moved
@property (nonatomic) BOOL live; // the page draws the assistant
@end

// the user content controller keeps its handler: through this one it does not keep the view
@interface HSFloatRelay : NSObject <WKScriptMessageHandler>
@property (weak) id<WKScriptMessageHandler> to;
@end
@implementation HSFloatRelay
- (void)userContentController:(WKUserContentController *)c didReceiveScriptMessage:(WKScriptMessage *)m {
	[self.to userContentController:c didReceiveScriptMessage:m];
}
@end
@implementation HSFloatView {
	NSPoint startMouse;  // screen coordinates of the press
	NSPoint startOrigin; // the panel's origin at the press
	BOOL dragging;
}
- (BOOL)acceptsFirstMouse:(NSEvent *)e { return YES; } // the first click works without activating HobStack
- (void)resetCursorRects { [self addCursorRect:self.bounds cursor:[NSCursor pointingHandCursor]]; }
// every event is this view's: the page under it never gets the mouse
- (NSView *)hitTest:(NSPoint)p { return NSPointInRect(p, self.frame) ? self : nil; }
- (void)loadPage {
	if (self.page == nil) return;
	if (self.web == nil) {
		WKWebViewConfiguration *cfg = [WKWebViewConfiguration new];
		cfg.websiteDataStore = [WKWebsiteDataStore nonPersistentDataStore]; // apart from the window's page and its connections
		HSFloatRelay *relay = [HSFloatRelay new];
		relay.to = self;
		[cfg.userContentController addScriptMessageHandler:relay name:@"float"];
		self.web = [[WKWebView alloc] initWithFrame:self.bounds configuration:cfg];
		[self.web setValue:@NO forKey:@"drawsBackground"];
		self.web.navigationDelegate = self;
		[self addSubview:self.web];
	}
	[self.web loadRequest:[NSURLRequest requestWithURL:self.page]];
}
- (void)setLive:(BOOL)on {
	_live = on;
	self.web.hidden = !on;
	self.needsDisplay = YES;
}
- (void)userContentController:(WKUserContentController *)c didReceiveScriptMessage:(WKScriptMessage *)m {
	if ([m.body isEqual:@"news"] || [m.body isEqual:@"read"]) self.news = [m.body isEqual:@"news"];
	else self.live = [m.body isEqual:@"ready"];
}
- (void)retry {
	self.live = NO;
	__weak HSFloatView *me = self;
	dispatch_after(dispatch_time(DISPATCH_TIME_NOW, 5 * NSEC_PER_SEC), dispatch_get_main_queue(), ^{ [me loadPage]; });
}
- (void)webView:(WKWebView *)w didFailProvisionalNavigation:(WKNavigation *)n withError:(NSError *)e { [self retry]; }
- (void)webView:(WKWebView *)w didFailNavigation:(WKNavigation *)n withError:(NSError *)e { [self retry]; }
- (void)webViewWebContentProcessDidTerminate:(WKWebView *)w { [self retry]; }

// follow: the cursor anywhere on the screens, told to the page (its y goes down). A mouse move starts it, over the button
// (the tracking area) or over the other apps (hsFloatFollow's monitor); it then looks 30 times a second until the cursor
// has not moved for a second: the system does not report every move, and the last one is the one that counts.
- (void)follow {
	if (self.following || !self.live || !self.window.visible) return;
	self.following = YES;
	self.moved = NSProcessInfo.processInfo.systemUptime;
	[self look];
}
- (void)look {
	NSTimeInterval now = NSProcessInfo.processInfo.systemUptime;
	NSPoint p = NSEvent.mouseLocation;
	if (!NSEqualPoints(p, self.cursor)) {
		self.cursor = p;
		self.moved = now;
		NSRect f = self.window.frame;
		[self tell:[NSString stringWithFormat:@"hsFloatButton.move(%.1f, %.1f)", p.x - f.origin.x, NSMaxY(f) - p.y]];
	}
	if (!self.live || !self.window.visible || now - self.moved > 1) { self.following = NO; return; }
	__weak HSFloatView *me = self;
	dispatch_after(dispatch_time(DISPATCH_TIME_NOW, NSEC_PER_SEC / 30), dispatch_get_main_queue(), ^{ [me look]; });
}
- (void)tell:(NSString *)js { if (self.live) [self.web evaluateJavaScript:js completionHandler:nil]; }
- (void)mouseMoved:(NSEvent *)e { [self follow]; }
- (void)mouseEntered:(NSEvent *)e { [self follow]; }
- (void)drawRect:(NSRect)r {
	if (self.live) return;
	CGFloat pad = (HS_FLOAT_SIZE - HS_FLOAT_ICON) / 2 + 1;
	NSRect b = NSInsetRect(self.bounds, pad, pad);
	NSBezierPath *circle = [NSBezierPath bezierPathWithOvalInRect:b];
	[NSGraphicsContext saveGraphicsState];
	[circle addClip];
	// the icon is a rounded square: scaled a little so its corners fall outside the circle
	NSRect img = NSInsetRect(b, -b.size.width * 0.06, -b.size.height * 0.06);
	[self.image drawInRect:img fromRect:NSZeroRect operation:NSCompositingOperationSourceOver fraction:1.0];
	[NSGraphicsContext restoreGraphicsState];
	[[NSColor colorWithWhite:0 alpha:0.18] setStroke];
	circle.lineWidth = 1;
	[circle stroke];
}
- (void)mouseDown:(NSEvent *)e {
	startMouse = [NSEvent mouseLocation];
	startOrigin = self.window.frame.origin;
	dragging = NO;
}
- (void)mouseDragged:(NSEvent *)e {
	NSPoint p = [NSEvent mouseLocation];
	CGFloat dx = p.x - startMouse.x, dy = p.y - startMouse.y;
	if (!dragging && hypot(dx, dy) < HS_FLOAT_CLICK) return;
	dragging = YES;
	[self.window setFrameOrigin:NSMakePoint(startOrigin.x + dx, startOrigin.y + dy)];
}
- (void)mouseUp:(NSEvent *)e {
	if (!dragging) {
		[self tell:@"hsFloatButton.press()"];
		goFloatClick(self.live && self.news);
		return;
	}
	dragging = NO;
	NSPoint o = self.window.frame.origin;
	goFloatMoved(o.x, o.y);
}
@end

static HSFloatPanel *hsFloat;
static BOOL hsFloatWanted; // the switch in Settings > App; the panel is on screen only when HobStack is not active

// hsFloatFollow: the mouse moves over the other apps, while the button is on (mouse events need no permission)
static id hsFloatMonitor;
static void hsFloatFollow(BOOL on) {
	if (on && hsFloatMonitor == nil) {
		hsFloatMonitor = [NSEvent addGlobalMonitorForEventsMatchingMask:NSEventMaskMouseMoved | NSEventMaskLeftMouseDragged | NSEventMaskRightMouseDragged | NSEventMaskOtherMouseDragged
			handler:^(NSEvent *e) { [(HSFloatView *)hsFloat.contentView follow]; }];
	} else if (!on && hsFloatMonitor != nil) {
		[NSEvent removeMonitor:hsFloatMonitor];
		hsFloatMonitor = nil;
	}
}

// hsFloatWatchActive: once, hide the button while HobStack is the active app and bring it back when it is not
// (main thread).
static void hsFloatWatchActive(void) {
	static BOOL watching;
	if (watching) return;
	watching = YES;
	NSNotificationCenter *nc = [NSNotificationCenter defaultCenter];
	[nc addObserverForName:NSApplicationDidBecomeActiveNotification object:nil queue:nil usingBlock:^(NSNotification *n) {
		[hsFloat orderOut:nil];
	}];
	[nc addObserverForName:NSApplicationDidResignActiveNotification object:nil queue:nil usingBlock:^(NSNotification *n) {
		if (hsFloatWanted) [hsFloat orderFrontRegardless];
	}];
}

// hsFloatScreens writes the visible frames of the screens (x, y, w, h; the main screen first) into out and returns
// how many; NSScreen is read on the main thread.
static int hsFloatScreens(double *out, int max) {
	__block int n = 0;
	void (^read)(void) = ^{
		for (NSScreen *s in [NSScreen screens]) {
			if (n >= max) break;
			NSRect f = s.visibleFrame;
			out[n*4] = f.origin.x;
			out[n*4+1] = f.origin.y;
			out[n*4+2] = f.size.width;
			out[n*4+3] = f.size.height;
			n++;
		}
	};
	if ([NSThread isMainThread]) read();
	else dispatch_sync(dispatch_get_main_queue(), read);
	return n;
}

// hsFloatShow creates the panel the first time, then moves it to (x, y) and shows it.
static void hsFloatShow(double x, double y, const void *png, int len, const char *page) {
	NSString *address = [NSString stringWithUTF8String:page];
	NSData *data = [NSData dataWithBytes:png length:len]; // the copy, before dispatch
	dispatch_async(dispatch_get_main_queue(), ^{
		if (hsFloat == nil) {
			NSRect r = NSMakeRect(x, y, HS_FLOAT_SIZE, HS_FLOAT_SIZE);
			hsFloat = [[HSFloatPanel alloc] initWithContentRect:r
				styleMask:NSWindowStyleMaskBorderless | NSWindowStyleMaskNonactivatingPanel
				backing:NSBackingStoreBuffered defer:NO];
			hsFloat.level = NSStatusWindowLevel;
			hsFloat.collectionBehavior = NSWindowCollectionBehaviorCanJoinAllSpaces |
				NSWindowCollectionBehaviorFullScreenAuxiliary | NSWindowCollectionBehaviorStationary;
			hsFloat.opaque = NO;
			hsFloat.backgroundColor = [NSColor clearColor];
			hsFloat.hasShadow = NO; // the page draws its own: the window's would not follow what moves
			hsFloat.ignoresMouseEvents = NO; // set on purpose: also where the icon is see-through
			hsFloat.hidesOnDeactivate = NO; // HobStack is usually not the active app
			hsFloat.releasedWhenClosed = NO;
			hsFloat.floatingPanel = YES;
			hsFloat.becomesKeyOnlyIfNeeded = YES;
			HSFloatView *v = [[HSFloatView alloc] initWithFrame:NSMakeRect(0, 0, HS_FLOAT_SIZE, HS_FLOAT_SIZE)];
			v.image = [[NSImage alloc] initWithData:data];
			v.toolTip = @"Open HobStack";
			hsFloat.contentView = v;
			v.page = [NSURL URLWithString:address];
			[v loadPage];
		}
		[hsFloat setFrameOrigin:NSMakePoint(x, y)];
		hsFloatWanted = YES;
		hsFloatWatchActive();
		hsFloatFollow(YES);
		if (![NSApp isActive]) [hsFloat orderFrontRegardless];
	});
}

// hsFloatMove: after a drag, the button settles inside the screen's visible frame (floatClamp).
static void hsFloatMove(double x, double y) {
	dispatch_async(dispatch_get_main_queue(), ^{
		if (hsFloat == nil) return;
		NSRect f = hsFloat.frame;
		if (f.origin.x == x && f.origin.y == y) return;
		f.origin = NSMakePoint(x, y);
		[hsFloat setFrame:f display:YES animate:YES];
	});
}

static void hsFloatHide(void) {
	dispatch_async(dispatch_get_main_queue(), ^{
		hsFloatWanted = NO;
		hsFloatFollow(NO);
		[hsFloat orderOut:nil];
		hsFloat = nil; // its page goes too
	});
}
*/
import "C"

import (
	_ "embed"
	"log"
	"sync"
	"unsafe"

	"hobstack/internal/appprefs"
)

//go:embed appicon.png
var floatIconPNG []byte

// floatHooks: the data folder (for floatPos), the page it shows and what a click does; set by main before the button is shown.
var floatHooks struct {
	sync.Mutex
	root, page string
	open       func(chat bool)
}

func floatingSupported() bool { return true }

func setFloatingHooks(root, page string, open func(chat bool)) {
	floatHooks.Lock()
	floatHooks.root, floatHooks.page, floatHooks.open = root, page, open
	floatHooks.Unlock()
}

// showFloating shows the button at its saved position (or the default corner) or hides it.
func showFloating(on bool) {
	if !on {
		C.hsFloatHide()
		return
	}
	floatHooks.Lock()
	root, page := floatHooks.root, C.CString(floatHooks.page)
	floatHooks.Unlock()
	defer C.free(unsafe.Pointer(page)) // hsFloatShow copies it before it returns
	o := floatOrigin(appprefs.Load(root).FloatPos, floatScreens())
	C.hsFloatShow(C.double(o.X), C.double(o.Y), unsafe.Pointer(&floatIconPNG[0]), C.int(len(floatIconPNG)), page)
}

// floatScreens: the visible frames of the screens, the main screen first.
func floatScreens() []rect {
	const maxScreens = 8
	var buf [maxScreens * 4]C.double
	n := int(C.hsFloatScreens(&buf[0], maxScreens))
	screens := make([]rect, n)
	for i := range screens {
		screens[i] = rect{float64(buf[i*4]), float64(buf[i*4+1]), float64(buf[i*4+2]), float64(buf[i*4+3])}
	}
	return screens
}

// floatMoved: the user dropped the button at (x, y); it settles fully inside a screen (over the Dock or the menu
// bar it would not be restored at the next start) and that position is saved.
func floatMoved(x, y float64) {
	floatHooks.Lock()
	root := floatHooks.root
	floatHooks.Unlock()
	p := floatClamp(appprefs.Point{X: x, Y: y}, floatScreens())
	C.hsFloatMove(C.double(p.X), C.double(p.Y))
	if root == "" {
		return
	}
	if err := appprefs.Update(root, func(pr *appprefs.Prefs) { pr.FloatPos = &p }); err != nil {
		log.Printf("floating button: save position: %v", err)
	}
}
