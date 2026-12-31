//go:build darwin && cgo

package main

// The floating button on the desktop (Settings > App): the assistant's icon, alive (a small page of the app, /float.html, in a
// transparent web view; HobStack's own icon until that page is ready) above all windows, on every Space
// and over full-screen apps. A borderless, non-activating NSPanel: clicking it does not take the focus from the
// app the user is in. A press that moves less than 4 pt is a click: the icon reacts, and
// when it has something to say HobStack opens on it (without an assistant it always opens HobStack). A right click opens its menu (HSFloatView menu): Quick chat (the small window
// beside the button, HSQuickPanel, /quick.html), HobStack, what works and what waits, Quiet, Close (until the next start; the menu bar's
// menu brings it back). A longer press drags the panel and saves its origin when released (goFloatMoved). The exported
// functions are in floating_exports_darwin.go. Let go while the hand moves fast it is thrown: it flies to the edge it was aimed at
// (floatThrow; fly), and a press catches it; where the button goes is decided by floatOrigin (floating_logic.go).
// While HobStack itself is the active app (its window in front) the button is hidden: it is there to reach HobStack
// from the other apps. It comes back when another app becomes active.

/*
#cgo CFLAGS: -x objective-c -fobjc-arc
#cgo LDFLAGS: -framework Cocoa -framework WebKit
#import <Cocoa/Cocoa.h>
#import <WebKit/WebKit.h>
#include <stdlib.h>

extern void goFloatOpen(char *route); // HobStack on a page, "" = as it was left
extern void goFloatMoved(double x, double y);
extern void goFloatSized(double w, double h);
extern int goFloatThrow(double x, double y, double vx, double vy, double *out, int max, double *ms);
extern void goFloatClose(void);
extern void goFloatMenuOpened(double ms);
extern int hsMediaState(NSScreen *s); // media_darwin.go
extern void hsAddWork(NSMenu *menu); // menubar_darwin.go: RUNNING and WAITING ON YOU

extern void hsSetFloatClosed(int closed); // menubar_darwin.go

#define HS_FLOAT_SIZE 90.0 // floatSize in floating_logic.go
#define HS_FLOAT_ICON 60.0 // HobStack's own icon, in the middle
#define HS_FLOAT_RATE 120.0 // floatRate in floating_logic.go
#define HS_FLOAT_STEPS 240 // the longest throw takes 135
#define HS_FLOAT_CLICK 4.0 // a press that moves less than this is a click, not a drag

@interface HSFloatPanel : NSPanel
@end
@implementation HSFloatPanel
- (BOOL)canBecomeKeyWindow { return NO; }
- (BOOL)canBecomeMainWindow { return NO; }
@end

// hsBubble: a few words beside the button, until the page takes them back. A click on it is a click on the button.
#define HS_BUBBLE_WIDTH 230.0 // the text's; longer text goes on more lines
#define HS_BUBBLE_TAIL 8.0
static HSFloatPanel *hsBubble;
static void hsBubbleHide(void);
static BOOL hsMedia; // a video plays on the whole screen: the button is off it until that ends
static BOOL hsBubbleAsked; // the bubble on screen is a reminder the user asked for, which shows over a video too
static void hsFloatFront(void);
static void hsFloatMediaLook(void);
static void hsBubbleShow(NSString *line, BOOL asked, double fade); // fade: ms until it goes by itself, 0 = stays; nothing while the button is not on screen
static NSDate *hsQuiet; // Quiet for 1 hour: until then no bubble but the reminders the user asked for
static BOOL hsIsQuiet(void) { return hsQuiet != nil && hsQuiet.timeIntervalSinceNow > 0; }
static void hsBubblePlace(void);
static void hsBubbleClick(void);
static void hsQuickToggle(void); // the small window with the assistant's chat, further down
static BOOL hsQuickShown(void);
static void hsQuickPlace(void);

@interface HSBubbleView : NSView
@property (strong) NSAttributedString *text;
@property BOOL left;      // the bubble is at the button's left: the tail is on its right edge
@property CGFloat tailY;
@end
@implementation HSBubbleView
- (BOOL)acceptsFirstMouse:(NSEvent *)e { return YES; }
- (void)resetCursorRects { [self addCursorRect:self.bounds cursor:[NSCursor pointingHandCursor]]; }
- (void)mouseUp:(NSEvent *)e { hsBubbleClick(); }
- (void)drawRect:(NSRect)r {
	NSRect b = NSInsetRect(self.bounds, 1, 1);
	b.size.width -= HS_BUBBLE_TAIL;
	if (!self.left) b.origin.x += HS_BUBBLE_TAIL;
	CGFloat edge = self.left ? NSMaxX(b) : NSMinX(b), tip = self.left ? edge + HS_BUBBLE_TAIL : edge - HS_BUBBLE_TAIL;
	CGFloat in = self.left ? edge - 2 : edge + 2;
	NSBezierPath *shape = [NSBezierPath bezierPathWithRoundedRect:b xRadius:14 yRadius:14];
	NSBezierPath *tail = [NSBezierPath bezierPath];
	[tail moveToPoint:NSMakePoint(in, self.tailY + 6)];
	[tail lineToPoint:NSMakePoint(tip, self.tailY)];
	[tail lineToPoint:NSMakePoint(in, self.tailY - 6)];
	[tail closePath];
	[[NSColor colorWithSRGBRed:0.13 green:0.15 blue:0.18 alpha:1] setFill];
	[shape fill];
	[tail fill];
	[self.text drawWithRect:NSInsetRect(b, 14, 9) options:NSStringDrawingUsesLineFragmentOrigin];
}
@end

static HSFloatPanel *hsFloat;

@interface HSFloatView : NSView <WKNavigationDelegate, WKScriptMessageHandler, NSMenuDelegate>
@property BOOL choosing;        // its menu is open: the eyes rest, so nothing is drawn beside the menu while the cursor moves in it
@property (strong) NSImage *image;
@property (strong) NSURL *page;
@property (strong) WKWebView *web;
@property BOOL following;       // look runs
@property NSPoint cursor;       // where the page last heard the cursor is
@property NSTimeInterval moved; // when it last moved
@property (nonatomic) BOOL live; // the page draws the assistant
- (void)tell:(NSString *)js;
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
	BOOL pressed;        // not a Ctrl + click
	NSTimeInterval pressedAt; // the right click
	BOOL dragging;
	NSPoint hand[4];            // the last places of the drag and when, the newest first: the speed it is let go with
	NSTimeInterval handAt[4];
	NSTimer *flight;            // it was thrown
	BOOL caught;                // pressed in flight: it stays here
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
	self.toolTip = on ? nil : @"Open HobStack";
	self.web.hidden = !on;
	self.needsDisplay = YES;
}
- (void)userContentController:(WKUserContentController *)c didReceiveScriptMessage:(WKScriptMessage *)m {
	if ([m.body isKindOfClass:[NSDictionary class]]) {
		// a click while it has something to say (float.js goTo): there; a mere message is read in the small window
		NSString *route = ((NSDictionary *)m.body)[@"open"];
		if ([route isKindOfClass:[NSString class]]) {
			if (![route isEqual:@"#/quick"]) goFloatOpen((char *)route.UTF8String);
			else if (!hsQuickShown()) hsQuickToggle();
			return;
		}
		NSString *line = ((NSDictionary *)m.body)[@"bubble"];
		if (![line isKindOfClass:[NSString class]] || line.length == 0) hsBubbleHide();
		else hsBubbleShow(line, [((NSDictionary *)m.body)[@"asked"] isEqual:@YES],
			[((NSDictionary *)m.body)[@"fade"] isKindOfClass:[NSNumber class]] ? [((NSDictionary *)m.body)[@"fade"] doubleValue] : 0);
		return;
	}
	self.live = [m.body isEqual:@"ready"];
	// the first menu of a process takes a moment to build (its fonts): done now, not at the first right click
	static dispatch_once_t once;
	if (self.live) dispatch_once(&once, ^{ (void)[self menuForEvent:[NSEvent new]].size; });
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
	if (self.choosing || self.following || !self.live || !self.window.visible) return;
	self.following = YES;
	self.moved = NSProcessInfo.processInfo.systemUptime;
	[self look];
}
- (void)look {
	if (self.choosing) { self.following = NO; return; }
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
// the menu of a right click (or Ctrl + click)
- (NSMenu *)menuForEvent:(NSEvent *)e {
	NSMenu *menu = [NSMenu new];
	menu.allowsContextMenuPlugIns = NO; // the system would look for the other apps' extensions first
	menu.delegate = self;
	NSMenuItem *(^add)(NSString *, SEL) = ^(NSString *title, SEL what) {
		NSMenuItem *it = [menu addItemWithTitle:title action:what keyEquivalent:@""];
		it.target = self;
		return it;
	};
	if (self.live) add(hsQuickShown() ? @"Close Quick Chat" : @"Quick Chat", @selector(chat:));
	add(@"Open HobStack", @selector(openApp:));
	[menu addItem:[NSMenuItem separatorItem]];
	hsAddWork(menu); // ends with a separator when there is something
	if (self.live) {
		NSString *title = @"Quiet for 1 Hour";
		if (hsIsQuiet()) title = [@"Quiet until " stringByAppendingString:[NSDateFormatter localizedStringFromDate:hsQuiet
			dateStyle:NSDateFormatterNoStyle timeStyle:NSDateFormatterShortStyle]];
		add(title, @selector(quiet:)).state = hsIsQuiet() ? NSControlStateValueOn : NSControlStateValueOff;
		add(@"Settings…", @selector(settings:));
		[menu addItem:[NSMenuItem separatorItem]];
	}
	add(@"Close until Next Start", @selector(closeIcon:));
	return menu;
}
- (void)rightMouseDown:(NSEvent *)e {
	pressedAt = e.timestamp;
	self.choosing = YES;
	[self tell:@"hsFloatButton.rest()"];
	[[self menuForEvent:e] popUpMenuPositioningItem:nil atLocation:NSEvent.mouseLocation inView:nil]; // returns once it is closed
	self.choosing = NO;
	[self follow];
}
- (void)menuWillOpen:(NSMenu *)menu { goFloatMenuOpened((NSProcessInfo.processInfo.systemUptime - pressedAt) * 1000); }
- (void)chat:(id)sender { hsQuickToggle(); }
- (void)openApp:(id)sender { goFloatOpen(""); }
- (void)settings:(id)sender { goFloatOpen("#/kai/settings"); }
- (void)closeIcon:(id)sender { goFloatClose(); }
- (void)quiet:(id)sender {
	if (hsIsQuiet()) hsQuiet = nil;
	else {
		NSDate *until = hsQuiet = [NSDate dateWithTimeIntervalSinceNow:3600];
		hsBubbleHide();
		dispatch_after(dispatch_walltime(NULL, 3601 * NSEC_PER_SEC), dispatch_get_main_queue(), ^{
			if (hsQuiet != until) return; // turned off, or on again, in the meantime
			hsQuiet = nil;
			[(HSFloatView *)hsFloat.contentView tell:@"hsFloatButton.back()"];
		});
		return;
	}
	[self tell:@"hsFloatButton.back()"]; // what is still unread is said again
}
- (void)mouseDown:(NSEvent *)e {
	pressed = !(e.modifierFlags & NSEventModifierFlagControl);
	if (!pressed) { [self rightMouseDown:e]; return; }
	caught = flight.valid;
	[flight invalidate];
	startMouse = [NSEvent mouseLocation];
	for (int i = 0; i < 4; i++) { hand[i] = startMouse; handAt[i] = e.timestamp; }
	startOrigin = self.window.frame.origin;
	dragging = NO;
}
- (void)mouseDragged:(NSEvent *)e {
	if (!pressed) return;
	NSPoint p = [NSEvent mouseLocation];
	CGFloat dx = p.x - startMouse.x, dy = p.y - startMouse.y;
	if (!dragging && hypot(dx, dy) < HS_FLOAT_CLICK) return;
	dragging = YES;
	if (e.timestamp - handAt[0] > 0.015) { // 4 of them: the last 60 ms or so
		for (int i = 3; i > 0; i--) { hand[i] = hand[i - 1]; handAt[i] = handAt[i - 1]; }
		hand[0] = p;
		handAt[0] = e.timestamp;
	}
	[self.window setFrameOrigin:NSMakePoint(startOrigin.x + dx, startOrigin.y + dy)];
	hsBubblePlace();
	hsQuickPlace();
	[self tell:[NSString stringWithFormat:@"hsFloatButton.drag(%.1f, %.1f)", p.x, -p.y]]; // in circles: it gets dizzy
}
- (void)mouseUp:(NSEvent *)e {
	if (!pressed) return;
	if (!dragging) {
		if (caught) goFloatMoved(self.window.frame.origin.x, self.window.frame.origin.y);
		if (self.live) [self tell:caught ? @"hsFloatButton.press()" : @"hsFloatButton.click()"]; // caught in flight: only stopped
		else goFloatOpen("");
		return;
	}
	dragging = NO;
	[self tell:@"hsFloatButton.drop()"];
	if ([self throwAt:e.timestamp]) return;
	NSPoint o = self.window.frame.origin;
	goFloatMoved(o.x, o.y);
}
// throwAt: let go while the hand moves fast, it flies on, to the edge of the screen; NO = a plain drop (also when the hand
// had stopped)
- (BOOL)throwAt:(NSTimeInterval)now {
	NSTimeInterval took = now - handAt[3];
	if (now - handAt[0] > 0.06 || took < 0.01) return NO;
	NSPoint p = NSEvent.mouseLocation, o = self.window.frame.origin;
	CGFloat vx = (p.x - hand[3].x) / took, vy = (p.y - hand[3].y) / took;
	NSMutableData *way = [NSMutableData dataWithLength:HS_FLOAT_STEPS * 2 * sizeof(double)];
	double ms = 0;
	int n = goFloatThrow(o.x, o.y, vx, vy, way.mutableBytes, HS_FLOAT_STEPS, &ms);
	if (n == 0) return NO;
	const double *at = way.bytes;
	NSPoint end = NSMakePoint(at[2 * n - 2], at[2 * n - 1]);
	if (NSWorkspace.sharedWorkspace.accessibilityDisplayShouldReduceMotion) { [self goTo:end]; goFloatMoved(end.x, end.y); return YES; }
	BOOL wall = end.x <= NSMinX(self.window.screen.visibleFrame) + 1 || end.x + HS_FLOAT_SIZE >= NSMaxX(self.window.screen.visibleFrame) - 1;
	[self tell:[NSString stringWithFormat:@"hsFloatButton.fly(%d, %.0f, %@)", vx < 0 ? -1 : 1, ms, wall ? @"true" : @"false"]];
	NSTimeInterval start = NSProcessInfo.processInfo.systemUptime;
	__weak HSFloatView *me = self;
	flight = [NSTimer timerWithTimeInterval:1 / HS_FLOAT_RATE repeats:YES block:^(NSTimer *t) {
		int i = (int)((NSProcessInfo.processInfo.systemUptime - start) * HS_FLOAT_RATE);
		const double *step = way.bytes;
		i = MIN(i, n - 1);
		[me goTo:NSMakePoint(step[2 * i], step[2 * i + 1])];
		if (i < n - 1 && me != nil) return;
		[t invalidate];
		if (me != nil) goFloatMoved(end.x, end.y); // its place is kept
	}];
	[[NSRunLoop mainRunLoop] addTimer:flight forMode:NSRunLoopCommonModes];
	return YES;
}
- (void)goTo:(NSPoint)o {
	[self.window setFrameOrigin:o];
	hsBubblePlace();
	hsQuickPlace();
}
@end

static BOOL hsFloatWanted; // the switch in Settings > App; the panel is on screen only when HobStack is not active

static void hsBubbleHide(void) {
	NSPanel *old = hsBubble;
	hsBubble = nil;
	if (old == nil) return;
	[NSAnimationContext runAnimationGroup:^(NSAnimationContext *c) { c.duration = 0.18; old.animator.alphaValue = 0; }
		completionHandler:^{ [old orderOut:nil]; }];
}

// hsBubblePlace: beside the button, on the side with more room, inside its screen; again at every step of a drag
static void hsBubblePlace(void) {
	if (hsBubble == nil || hsFloat == nil) return;
	HSBubbleView *v = (HSBubbleView *)hsBubble.contentView;
	CGFloat w = hsBubble.frame.size.width, h = hsBubble.frame.size.height;
	NSRect f = hsFloat.frame, s = (hsFloat.screen ?: [NSScreen mainScreen]).visibleFrame;
	BOOL left = NSMidX(f) > NSMidX(s);
	CGFloat x = left ? NSMinX(f) - w + 8 : NSMaxX(f) - 8;
	CGFloat y = MIN(MAX(NSMidY(f) - h / 2 + 6, NSMinY(s) + 4), NSMaxY(s) - h - 4);
	CGFloat tail = MIN(MAX(NSMidY(f) - y, 14), h - 14);
	if (left != v.left || tail != v.tailY) {
		v.left = left;
		v.tailY = tail;
		v.needsDisplay = YES;
		[hsBubble invalidateShadow];
	}
	[hsBubble setFrameOrigin:NSMakePoint(x, y)];
}

// hsBubbleFade: the bubble b goes by itself after ms, but not from under the cursor; the page is told, so it is not said again.
// A bubble hidden earlier (HobStack came forward) is not counted: it is shown again as the button comes back.
static void hsBubbleFade(NSPanel *b, double ms) {
	dispatch_after(dispatch_time(DISPATCH_TIME_NOW, (int64_t)(ms * NSEC_PER_MSEC)), dispatch_get_main_queue(), ^{
		if (hsBubble != b) return;
		if (NSPointInRect(NSEvent.mouseLocation, b.frame)) { hsBubbleFade(b, 1000); return; }
		hsBubbleHide();
		[(HSFloatView *)hsFloat.contentView tell:@"hsFloatButton.gone()"];
	});
}

// its words clicked: where they lead, as a click on the button (float.js open)
static void hsBubbleClick(void) { [(HSFloatView *)hsFloat.contentView tell:@"hsFloatButton.open()"]; }

static void hsBubbleShow(NSString *line, BOOL asked, double fade) {
	if (hsIsQuiet() && !asked) return;
	if (hsMedia && asked && hsFloatWanted && ![NSApp isActive]) hsFloatFront();
	else if (hsMedia) return; // said again as the button comes back
	if (hsFloat == nil || !hsFloat.visible || hsQuickShown()) return; // the small window shows it itself
	hsBubbleHide();
	NSFont *font = [NSFont systemFontOfSize:13.5 weight:NSFontWeightSemibold];
	if (@available(macOS 10.15, *)) {
		NSFontDescriptor *round = [font.fontDescriptor fontDescriptorWithDesign:NSFontDescriptorSystemDesignRounded];
		if (round != nil) font = [NSFont fontWithDescriptor:round size:13.5] ?: font;
	}
	HSBubbleView *v = [HSBubbleView new];
	v.text = [[NSAttributedString alloc] initWithString:line attributes:@{ NSFontAttributeName: font,
		NSForegroundColorAttributeName: [NSColor colorWithWhite:0.95 alpha:1] }];
	NSSize t = [v.text boundingRectWithSize:NSMakeSize(HS_BUBBLE_WIDTH, 200) options:NSStringDrawingUsesLineFragmentOrigin].size;
	CGFloat w = ceil(t.width) + 32 + HS_BUBBLE_TAIL, h = ceil(t.height) + 20;
	hsBubble = [[HSFloatPanel alloc] initWithContentRect:NSMakeRect(0, 0, w, h)
		styleMask:NSWindowStyleMaskBorderless | NSWindowStyleMaskNonactivatingPanel backing:NSBackingStoreBuffered defer:NO];
	hsBubble.level = NSStatusWindowLevel;
	hsBubble.collectionBehavior = hsFloat.collectionBehavior;
	hsBubble.opaque = NO;
	hsBubble.backgroundColor = [NSColor clearColor];
	hsBubble.hasShadow = YES;
	hsBubble.hidesOnDeactivate = NO;
	hsBubble.releasedWhenClosed = NO;
	hsBubble.becomesKeyOnlyIfNeeded = YES;
	hsBubble.contentView = v;
	v.tailY = -1; // not placed yet
	hsBubblePlace();
	hsBubble.alphaValue = 0;
	hsBubbleAsked = asked;
	[hsBubble orderFrontRegardless];
	NSPanel *mine = hsBubble;
	[NSAnimationContext runAnimationGroup:^(NSAnimationContext *c) { c.duration = 0.18; mine.animator.alphaValue = 1; } completionHandler:nil];
	if (fade > 0) hsBubbleFade(mine, fade);
}

// ---------- the small window: a chat with the assistant, beside the button ----------
// It takes the keyboard without making HobStack the active app: the app the user is in stays in front, as with Spotlight.
// It stays open while the user works elsewhere (an answer may take a while); Esc, its x, the button's menu or
// HobStack itself coming forward closes it. The page stays loaded, so what was typed is still there the next time.
#define HS_QUICK_MIN 320.0 // quickMin in floating_logic.go
static NSSize hsQuickSize; // as the user left it (app.json floatChat)

static NSURL *hsQuickPage;
static BOOL hsQuickPicking; // choosing files makes HobStack active for a moment: nothing hides then

@interface HSQuickPanel : NSPanel <WKNavigationDelegate, WKUIDelegate, WKScriptMessageHandler>
@property (strong) WKWebView *web;
@property BOOL ready; // the page took the chat
- (void)shown;
- (void)resize:(NSString *)what;
@end
static HSQuickPanel *hsQuick;
static void hsQuickClose(void);
static BOOL hsQuickLeft; // it is at the button's left

// HSQuickGrip: the window's top (the page's head, without its two buttons): it drags the window and the button together,
// as one piece that stays inside the screen the cursor is on
@interface HSQuickGrip : NSView
@end
@implementation HSQuickGrip {
	NSPoint start; // the cursor at the press
	NSRect chat, icon;
	BOOL dragging;
}
- (BOOL)acceptsFirstMouse:(NSEvent *)e { return YES; }
- (void)mouseDown:(NSEvent *)e {
	start = NSEvent.mouseLocation;
	chat = self.window.frame;
	icon = hsFloat.frame;
	dragging = NO;
}
- (void)mouseDragged:(NSEvent *)e {
	NSPoint p = NSEvent.mouseLocation;
	CGFloat dx = p.x - start.x, dy = p.y - start.y;
	if (!dragging && hypot(dx, dy) < HS_FLOAT_CLICK) return;
	dragging = YES;
	NSRect s = (hsFloat.screen ?: [NSScreen mainScreen]).visibleFrame, both = NSUnionRect(chat, icon);
	for (NSScreen *one in [NSScreen screens]) if (NSPointInRect(p, one.frame)) s = one.visibleFrame;
	dx = MAX(MIN(dx, NSMaxX(s) - NSMaxX(both)), NSMinX(s) - NSMinX(both));
	dy = MAX(MIN(dy, NSMaxY(s) - NSMaxY(both)), NSMinY(s) - NSMinY(both));
	[self.window setFrameOrigin:NSMakePoint(chat.origin.x + dx, chat.origin.y + dy)];
	[hsFloat setFrameOrigin:NSMakePoint(icon.origin.x + dx, icon.origin.y + dy)];
}
- (void)mouseUp:(NSEvent *)e {
	if (!dragging) return;
	dragging = NO;
	goFloatMoved(hsFloat.frame.origin.x, hsFloat.frame.origin.y); // the place is kept, as after a drag of the button
}
@end

@implementation HSQuickPanel {
	NSString *edge; // being resized by: any of l r t b
	NSPoint from;   // the cursor at the press
	NSRect chat, icon;
}
- (BOOL)canBecomeKeyWindow { return YES; }
- (BOOL)canBecomeMainWindow { return NO; }
- (void)cancelOperation:(id)sender { hsQuickClose(); } // Esc, when the page did not take it
// the Edit menu exists only once HobStack's own window was opened
- (BOOL)performKeyEquivalent:(NSEvent *)e {
	NSEventModifierFlags mods = e.modifierFlags & (NSEventModifierFlagCommand | NSEventModifierFlagShift | NSEventModifierFlagOption | NSEventModifierFlagControl);
	NSString *k = e.charactersIgnoringModifiers.lowercaseString;
	SEL what = nil;
	if (mods == NSEventModifierFlagCommand) {
		if ([k isEqualToString:@"w"]) { hsQuickClose(); return YES; }
		if ([k isEqualToString:@"c"]) what = @selector(copy:);
		if ([k isEqualToString:@"v"]) what = @selector(paste:);
		if ([k isEqualToString:@"x"]) what = @selector(cut:);
		if ([k isEqualToString:@"a"]) what = @selector(selectAll:);
		if ([k isEqualToString:@"z"]) what = NSSelectorFromString(@"undo:");
	} else if (mods == (NSEventModifierFlagCommand | NSEventModifierFlagShift) && [k isEqualToString:@"z"]) what = NSSelectorFromString(@"redo:");
	if (what != nil && [NSApp sendAction:what to:nil from:self]) return YES;
	return [super performKeyEquivalent:e];
}
- (void)load {
	self.ready = NO;
	[self.web loadRequest:[NSURLRequest requestWithURL:hsQuickPage]];
}
- (void)shown {
	[self makeFirstResponder:self.web];
	if (self.ready) [self.web evaluateJavaScript:@"hsQuick.shown()" completionHandler:nil];
}
- (void)userContentController:(WKUserContentController *)c didReceiveScriptMessage:(WKScriptMessage *)m {
	if ([m.body isKindOfClass:[NSDictionary class]]) {
		NSString *route = ((NSDictionary *)m.body)[@"open"];
		NSString *size = ((NSDictionary *)m.body)[@"resize"];
		if ([size isKindOfClass:[NSString class]]) [self resize:size];
		if ([route isKindOfClass:[NSString class]]) goFloatOpen((char *)route.UTF8String); // HobStack comes forward: this one goes
	} else if ([m.body isEqual:@"close"]) hsQuickClose();
	else if ([m.body isEqual:@"ready"]) {
		self.ready = YES;
		if (self.visible) [self shown];
	}
}
// resize: the page's edges tell when one is pressed ("l", "tr"...), "move" and "end"; where the cursor is, is read here, so the
// moving window does not matter. The button stays at the window's corner: with that side it moves too. All inside the screen.
- (void)resize:(NSString *)what {
	if ([what isEqual:@"end"]) {
		if (edge == nil) return;
		edge = nil;
		if (NSEqualRects(self.frame, chat)) return;
		hsQuickSize = self.frame.size;
		goFloatSized(hsQuickSize.width, hsQuickSize.height);
		if (!NSEqualRects(hsFloat.frame, icon)) goFloatMoved(hsFloat.frame.origin.x, hsFloat.frame.origin.y);
		return;
	}
	if (![what isEqual:@"move"]) {
		edge = what;
		from = NSEvent.mouseLocation;
		chat = self.frame;
		icon = hsFloat.frame;
		return;
	}
	if (edge == nil || hsFloat == nil) return;
	NSPoint p = NSEvent.mouseLocation;
	NSRect s = (hsFloat.screen ?: [NSScreen mainScreen]).visibleFrame;
	CGFloat l = NSMinX(chat), r = NSMaxX(chat), b = NSMinY(chat), t = NSMaxY(chat);
	if ([edge containsString:@"l"]) l = MIN(MAX(l + p.x - from.x, NSMinX(s) + (hsQuickLeft ? 0 : l - NSMinX(icon))), r - HS_QUICK_MIN);
	if ([edge containsString:@"r"]) r = MAX(MIN(r + p.x - from.x, NSMaxX(s) - (hsQuickLeft ? NSMaxX(icon) - r : 0)), l + HS_QUICK_MIN);
	if ([edge containsString:@"b"]) b = MIN(MAX(b + p.y - from.y, NSMinY(s) + MAX(b - NSMinY(icon), 0)), t - HS_QUICK_MIN);
	if ([edge containsString:@"t"]) t = MAX(MIN(t + p.y - from.y, NSMaxY(s)), b + HS_QUICK_MIN);
	[self setFrame:NSMakeRect(l, b, r - l, t - b) display:YES];
	CGFloat dx = hsQuickLeft ? r - NSMaxX(chat) : l - NSMinX(chat), dy = b - NSMinY(chat);
	[hsFloat setFrameOrigin:NSMakePoint(icon.origin.x + dx, icon.origin.y + dy)];
}
// HobStack not answering (it restarts, it stops): the next time it opens it loads the page again
- (void)failed { hsQuickClose(); hsQuick = nil; }
- (void)webView:(WKWebView *)w didFailProvisionalNavigation:(WKNavigation *)n withError:(NSError *)e { [self failed]; }
- (void)webViewWebContentProcessDidTerminate:(WKWebView *)w { [self failed]; }
// only its own page opens here; the rest goes to the browser
- (void)webView:(WKWebView *)w decidePolicyForNavigationAction:(WKNavigationAction *)a decisionHandler:(void (^)(WKNavigationActionPolicy))decide {
	BOOL main = a.targetFrame == nil || a.targetFrame.isMainFrame;
	if (!main || [a.request.URL.path isEqualToString:hsQuickPage.path]) { decide(WKNavigationActionPolicyAllow); return; }
	[[NSWorkspace sharedWorkspace] openURL:a.request.URL];
	decide(WKNavigationActionPolicyCancel);
}
- (WKWebView *)webView:(WKWebView *)w createWebViewWithConfiguration:(WKWebViewConfiguration *)cfg forNavigationAction:(WKNavigationAction *)a windowFeatures:(WKWindowFeatures *)f {
	if (a.request.URL != nil) [[NSWorkspace sharedWorkspace] openURL:a.request.URL];
	return nil;
}
// the file dialog needs HobStack active; the app the user was in comes back after it
- (void)webView:(WKWebView *)w runOpenPanelWithParameters:(WKOpenPanelParameters *)p initiatedByFrame:(WKFrameInfo *)f completionHandler:(void (^)(NSArray<NSURL *> *))done {
	NSRunningApplication *before = [NSWorkspace sharedWorkspace].frontmostApplication;
	NSOpenPanel *open = [NSOpenPanel openPanel];
	open.allowsMultipleSelection = p.allowsMultipleSelection;
	open.level = NSStatusWindowLevel + 1;
	hsQuickPicking = YES;
	[NSApp activateIgnoringOtherApps:YES];
	[open beginWithCompletionHandler:^(NSModalResponse r) {
		done(r == NSModalResponseOK ? open.URLs : nil);
		if (before != nil && before.processIdentifier != getpid()) [before activateWithOptions:0];
		dispatch_after(dispatch_time(DISPATCH_TIME_NOW, NSEC_PER_SEC / 3), dispatch_get_main_queue(), ^{
			hsQuickPicking = NO;
			[hsQuick makeKeyAndOrderFront:nil];
			[hsQuick shown];
		});
	}];
}
@end

static BOOL hsQuickShown(void) { return hsQuick != nil && hsQuick.visible; }

// hsQuickPlace: beside the button, its bottom at the button's, inside the screen: on the side with more room as it opens, then on
// the same side while it fits there
static void hsQuickPlace(void) {
	if (hsQuick == nil || hsFloat == nil) return;
	NSRect f = hsFloat.frame, s = (hsFloat.screen ?: [NSScreen mainScreen]).visibleFrame;
	CGFloat w = MIN(hsQuickSize.width, s.size.width - 16), h = MIN(hsQuickSize.height, s.size.height - 16);
	CGFloat atLeft = NSMinX(f) - w + 4, atRight = NSMaxX(f) - 4;
	if (!hsQuick.visible) hsQuickLeft = NSMidX(f) > NSMidX(s);
	else if (hsQuickLeft && atLeft < NSMinX(s)) hsQuickLeft = NO;
	else if (!hsQuickLeft && atRight + w > NSMaxX(s)) hsQuickLeft = YES;
	CGFloat x = hsQuickLeft ? atLeft : atRight;
	x = MIN(MAX(x, NSMinX(s) + 8), NSMaxX(s) - w - 8);
	CGFloat y = MIN(MAX(NSMinY(f) + 8, NSMinY(s) + 8), NSMaxY(s) - h - 8);
	[hsQuick setFrame:NSMakeRect(x, y, w, h) display:YES];
}

// hsTypingAid: the window under the cursor helps with writing here (the emoji picker, an input method, dictation)
static BOOL hsTypingAid(void) {
	NSInteger n = [NSWindow windowNumberAtPoint:NSEvent.mouseLocation belowWindowWithWindowNumber:0];
	NSArray *found = CFBridgingRelease(CGWindowListCopyWindowInfo(kCGWindowListOptionIncludingWindow, (CGWindowID)n));
	NSNumber *pid = [found.firstObject objectForKey:(__bridge NSString *)kCGWindowOwnerPID];
	NSString *path = pid == nil ? nil : [NSRunningApplication runningApplicationWithProcessIdentifier:pid.intValue].bundleURL.path;
	return path != nil && [path containsString:@"/Input Methods/"];
}

// hsQuickWatch: while the small window is open, a click in another app closes it. A press that moves is a drag, which may be a
// file on its way to the chat, so a left click counts when the button is let go. The clicks on HobStack's own windows do not come here.
static id hsQuickMonitor;
static void hsQuickWatch(BOOL on) {
	if (!on && hsQuickMonitor != nil) {
		[NSEvent removeMonitor:hsQuickMonitor];
		hsQuickMonitor = nil;
	}
	if (!on || hsQuickMonitor != nil) return;
	__block NSPoint from = NSZeroPoint;
	__block BOOL pressed = NO;
	hsQuickMonitor = [NSEvent addGlobalMonitorForEventsMatchingMask:NSEventMaskLeftMouseDown | NSEventMaskLeftMouseUp | NSEventMaskRightMouseDown
		handler:^(NSEvent *e) {
			NSPoint at = NSEvent.mouseLocation;
			if (e.type != NSEventTypeLeftMouseUp) {
				from = at;
				pressed = !hsQuickPicking && !hsTypingAid();
				if (e.type == NSEventTypeLeftMouseDown) return;
			}
			BOOL click = pressed && hypot(at.x - from.x, at.y - from.y) < HS_FLOAT_CLICK;
			pressed = NO;
			if (click) dispatch_async(dispatch_get_main_queue(), ^{ hsQuickClose(); }); // not from inside its own handler
		}];
}

static void hsQuickClose(void) {
	hsQuickWatch(NO);
	if (!hsQuickShown()) return;
	[hsQuick.web evaluateJavaScript:@"window.hsQuick && hsQuick.hidden()" completionHandler:nil];
	[hsQuick orderOut:nil];
	[(HSFloatView *)hsFloat.contentView tell:@"hsFloatButton.back()"]; // what is still unread is said again
}

static void hsQuickToggle(void) {
	if (hsQuickShown()) { hsQuickClose(); return; }
	hsBubbleHide();
	if (hsQuick == nil) {
		hsQuick = [[HSQuickPanel alloc] initWithContentRect:NSMakeRect(0, 0, hsQuickSize.width, hsQuickSize.height)
			styleMask:NSWindowStyleMaskBorderless | NSWindowStyleMaskNonactivatingPanel backing:NSBackingStoreBuffered defer:NO];
		hsQuick.level = NSStatusWindowLevel;
		hsQuick.collectionBehavior = hsFloat.collectionBehavior;
		hsQuick.opaque = NO;
		hsQuick.backgroundColor = [NSColor clearColor];
		hsQuick.hasShadow = NO; // the page draws its own
		hsQuick.hidesOnDeactivate = NO;
		hsQuick.releasedWhenClosed = NO;
		WKWebViewConfiguration *cfg = [WKWebViewConfiguration new];
		cfg.websiteDataStore = [WKWebsiteDataStore nonPersistentDataStore];
		HSFloatRelay *relay = [HSFloatRelay new];
		relay.to = hsQuick;
		[cfg.userContentController addScriptMessageHandler:relay name:@"quick"];
		WKWebView *web = [[WKWebView alloc] initWithFrame:hsQuick.contentView.bounds configuration:cfg];
		web.autoresizingMask = NSViewWidthSizable | NSViewHeightSizable;
		[web setValue:@NO forKey:@"drawsBackground"];
		web.navigationDelegate = hsQuick;
		web.UIDelegate = hsQuick;
		if (@available(macOS 13.3, *)) web.inspectable = YES;
		hsQuick.web = web;
		[hsQuick.contentView addSubview:web];
		// over quick.html's .deskchat-head, up to its buttons and inside its edges
		HSQuickGrip *grip = [[HSQuickGrip alloc] initWithFrame:NSMakeRect(22, hsQuickSize.height - 52, hsQuickSize.width - 22 - 96, 40)];
		grip.autoresizingMask = NSViewMinYMargin | NSViewWidthSizable;
		[hsQuick.contentView addSubview:grip];
		[hsQuick load];
	}
	hsQuickPlace();
	[hsQuick makeKeyAndOrderFront:nil];
	[hsQuick shown];
	hsQuickWatch(YES);
}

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

static void hsFloatFront(void) {
	hsFloat.alphaValue = 1;
	[hsFloat orderFrontRegardless];
}

// hsFloatScreen: the screen under the button's middle; the panel itself has none while it is hidden
static NSScreen *hsFloatScreen(void) {
	NSPoint mid = NSMakePoint(NSMidX(hsFloat.frame), NSMidY(hsFloat.frame));
	for (NSScreen *s in NSScreen.screens) if (NSPointInRect(mid, s.frame)) return s;
	return NSScreen.mainScreen;
}

// hsFloatMediaLook: hides the button while a video plays on the whole of its screen (not while its small window is open) and
// brings it back after. macOS tells when an app takes the whole screen, but not when a video starts or stops: only while one has it,
// look again every 3 s.
static void hsFloatMediaLook(void) {
	static NSTimer *again;
	[again invalidate];
	again = nil;
	int state = hsFloatWanted && hsFloat != nil ? hsMediaState(hsFloatScreen()) : 0;
	if (state > 0) {
		again = [NSTimer scheduledTimerWithTimeInterval:3 repeats:NO block:^(NSTimer *t) { hsFloatMediaLook(); }];
		again.tolerance = 1;
	}
	BOOL was = hsMedia;
	hsMedia = state == 2 && !hsQuickShown();
	if (hsMedia && hsFloat.visible && !(hsBubble != nil && hsBubbleAsked)) {
		hsBubbleHide();
		[NSAnimationContext runAnimationGroup:^(NSAnimationContext *c) { c.duration = 0.3; hsFloat.animator.alphaValue = 0; }
			completionHandler:^{ if (hsMedia && hsBubble == nil) [hsFloat orderOut:nil]; }];
	} else if (was && !hsMedia && hsFloatWanted && ![NSApp isActive]) {
		hsFloat.alphaValue = 0;
		[hsFloat orderFrontRegardless];
		[NSAnimationContext runAnimationGroup:^(NSAnimationContext *c) { c.duration = 0.3; hsFloat.animator.alphaValue = 1; } completionHandler:nil];
		[(HSFloatView *)hsFloat.contentView tell:@"hsFloatButton.back()"];
	}
}

// HSMediaWatch: an app takes the whole screen or leaves it (the menu bar goes or comes back), another desktop, another app
@interface HSMediaWatch : NSObject
@end
@implementation HSMediaWatch
- (void)look {
	hsFloatMediaLook();
	[NSObject cancelPreviousPerformRequestsWithTarget:self selector:@selector(settled) object:nil];
	[self performSelector:@selector(settled) withObject:nil afterDelay:1]; // the switch to full screen is animated
}
- (void)settled { hsFloatMediaLook(); }
- (void)observeValueForKeyPath:(NSString *)path ofObject:(id)o change:(NSDictionary *)c context:(void *)x {
	dispatch_async(dispatch_get_main_queue(), ^{ [self look]; });
}
@end
static void hsFloatWatchMedia(void) {
	static HSMediaWatch *watch;
	watch = [HSMediaWatch new];
	NSNotificationCenter *nc = NSWorkspace.sharedWorkspace.notificationCenter;
	[nc addObserver:watch selector:@selector(look) name:NSWorkspaceActiveSpaceDidChangeNotification object:nil];
	[nc addObserver:watch selector:@selector(look) name:NSWorkspaceDidActivateApplicationNotification object:nil];
	[NSApp addObserver:watch forKeyPath:@"currentSystemPresentationOptions" options:0 context:NULL];
}

// hsFloatWatchActive: once, hide the button while HobStack is the active app and bring it back when it is not
// (main thread).
static void hsFloatWatchActive(void) {
	static BOOL watching;
	if (watching) return;
	watching = YES;
	NSNotificationCenter *nc = [NSNotificationCenter defaultCenter];
	[nc addObserverForName:NSApplicationDidBecomeActiveNotification object:nil queue:nil usingBlock:^(NSNotification *n) {
		if (hsQuickPicking) return;
		hsBubbleHide();
		hsQuickClose();
		[hsFloat orderOut:nil];
	}];
	[nc addObserverForName:NSApplicationDidResignActiveNotification object:nil queue:nil usingBlock:^(NSNotification *n) {
		if (!hsFloatWanted || hsQuickPicking) return;
		hsFloatMediaLook();
		if (hsMedia) return;
		hsFloatFront();
		[(HSFloatView *)hsFloat.contentView tell:@"hsFloatButton.back()"];
	}];
	hsFloatWatchMedia();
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
static void hsFloatShow(double x, double y, const void *png, int len, const char *page, const char *quick, double w, double h) {
	NSString *chat = [NSString stringWithUTF8String:quick];
	NSString *address = [NSString stringWithUTF8String:page];
	NSData *data = [NSData dataWithBytes:png length:len]; // the copy, before dispatch
	dispatch_async(dispatch_get_main_queue(), ^{
		hsQuickPage = [NSURL URLWithString:chat];
		hsQuickSize = NSMakeSize(w, h);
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
			v.toolTip = @"Open HobStack"; // until the assistant is there
			hsFloat.contentView = v;
			v.page = [NSURL URLWithString:address];
			[v loadPage];
		}
		[hsFloat setFrameOrigin:NSMakePoint(x, y)];
		hsFloatWanted = YES;
		hsFloatWatchActive();
		hsFloatFollow(YES);
		hsFloatMediaLook();
		if (![NSApp isActive] && !hsMedia) hsFloatFront();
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
		hsFloatMediaLook(); // stops its timer
		hsFloatFollow(NO);
		hsBubbleHide();
		hsQuickClose();
		hsQuick = nil;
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

// floatHooks: the data folder (for floatPos), the pages of the button and of its small window, and how HobStack opens; set by
// main before the button is shown.
var floatHooks struct {
	sync.Mutex
	root, page, quick string
	openRoute         func(route string) // on a page ("#/p/3"), "" = as it was left
	closed            bool               // Close until Next Start; the setting stays on
}

func floatingSupported() bool { return true }

func setFloatingHooks(root, page, quick string, openRoute func(route string)) {
	floatHooks.Lock()
	floatHooks.root, floatHooks.page, floatHooks.quick, floatHooks.openRoute = root, page, quick, openRoute
	floatHooks.Unlock()
}

// showFloating shows the button at its saved position (or the default corner) or hides it.
func showFloating(on bool) {
	floatHooks.Lock()
	floatHooks.closed = false
	floatHooks.Unlock()
	C.hsSetFloatClosed(0)
	if !on {
		C.hsFloatHide()
		return
	}
	floatHooks.Lock()
	root, page, quick := floatHooks.root, C.CString(floatHooks.page), C.CString(floatHooks.quick)
	floatHooks.Unlock()
	defer C.free(unsafe.Pointer(page)) // hsFloatShow copies them before it returns
	defer C.free(unsafe.Pointer(quick))
	p := appprefs.Load(root)
	o, size := floatOrigin(p.FloatPos, floatScreens()), quickSize(p.FloatChat)
	C.hsFloatShow(C.double(o.X), C.double(o.Y), unsafe.Pointer(&floatIconPNG[0]), C.int(len(floatIconPNG)), page, quick, C.double(size.W), C.double(size.H))
}

// endFloating: before a restart; here nothing has to be let go first.
func endFloating() {}

// floatClosed: the button is closed until the next start.
func floatClosed() bool {
	floatHooks.Lock()
	defer floatHooks.Unlock()
	return floatHooks.closed
}

// closeFloating: Close until Next Start. The menu bar's menu gets a row that brings it back.
func closeFloating() {
	floatHooks.Lock()
	floatHooks.closed = true
	floatHooks.Unlock()
	C.hsSetFloatClosed(1)
	C.hsFloatHide()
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

// floatSized: the user resized the small window.
func floatSized(w, h float64) {
	floatHooks.Lock()
	root := floatHooks.root
	floatHooks.Unlock()
	if root == "" {
		return
	}
	size := quickSize(&appprefs.Size{W: w, H: h})
	if err := appprefs.Update(root, func(p *appprefs.Prefs) { p.FloatChat = &size }); err != nil {
		log.Printf("floating button: save the window's size: %v", err)
	}
}
