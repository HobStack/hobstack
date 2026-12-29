//go:build darwin && cgo

package main

// media_darwin.go: whether a video plays on the whole screen the desktop icon is on, so the icon gets out of its way
// (floating_darwin.go hsFloatMediaLook). Two things macOS tells without any permission: the windows on screen and which app
// keeps the display awake, as every player does while it plays (not while it is paused).

/*
#cgo CFLAGS: -x objective-c -fobjc-arc
#cgo LDFLAGS: -framework Cocoa -framework IOKit
#import <Cocoa/Cocoa.h>
#import <IOKit/pwr_mgt/IOPMLib.h>
#include <libproc.h>

// hsMediaOwners: the processes whose ordinary window covers the whole screen (CoreGraphics coordinates). notch: the strip at the
// top that a full screen window leaves free on a MacBook with a notch, 0 = none.
NSSet<NSNumber *> *hsMediaOwners(NSArray<NSDictionary *> *windows, CGRect screen, CGFloat notch, pid_t me) {
	NSMutableSet *out = [NSMutableSet set];
	for (NSDictionary *w in windows) {
		CGRect r;
		NSNumber *pid = w[(id)kCGWindowOwnerPID];
		if ([w[(id)kCGWindowLayer] intValue] != 0 || pid.intValue == me || [w[(id)kCGWindowAlpha] doubleValue] == 0) continue;
		if (!CGRectMakeWithDictionaryRepresentation((__bridge CFDictionaryRef)w[(id)kCGWindowBounds], &r)) continue;
		if (CGRectGetMinX(r) <= CGRectGetMinX(screen) && CGRectGetMaxX(r) >= CGRectGetMaxX(screen) &&
			CGRectGetMinY(r) <= CGRectGetMinY(screen) + notch && CGRectGetMaxY(r) >= CGRectGetMaxY(screen)) [out addObject:pid];
	}
	return out;
}

// hsMediaKeepsAwake: pid -> its assertions, as IOPMCopyAssertionsByProcess gives them. True when one of the owners, or a helper from inside
// its app, keeps the display awake. Another app doing it (caffeinate, AirPlay) says nothing about what is on screen.
BOOL hsMediaKeepsAwake(NSDictionary<NSNumber *, NSArray *> *assertions, NSSet<NSNumber *> *owners, NSString *(^pathOf)(pid_t)) {
	for (NSNumber *pid in assertions) {
		BOOL awake = NO;
		NSNumber *behalf = nil;
		for (NSDictionary *a in assertions[pid]) {
			NSString *type = a[@"AssertType"];
			if (![type isEqual:@"PreventUserIdleDisplaySleep"] && ![type isEqual:@"NoDisplaySleepAssertion"]) continue;
			if ([a[@"AssertLevel"] intValue] == 0) continue;
			awake = YES;
			behalf = a[@"AssertionOnBehalfOfPID"] ?: behalf;
		}
		if (!awake) continue;
		if ([owners containsObject:pid] || (behalf != nil && [owners containsObject:behalf])) return YES;
		NSString *path = pathOf(pid.intValue);
		for (NSNumber *o in owners) {
			NSString *app = pathOf(o.intValue);
			NSRange end = [app rangeOfString:@".app/"];
			if (path != nil && app != nil && end.location != NSNotFound && [path hasPrefix:[app substringToIndex:NSMaxRange(end)]]) return YES;
		}
	}
	return NO;
}

// hsMediaState: 0 = nothing covers the screen, 1 = a window does, 2 = and its app plays a video (main thread).
int hsMediaState(NSScreen *s) {
	if (s == nil) return 0;
	CGRect screen = CGDisplayBounds([s.deviceDescription[@"NSScreenNumber"] unsignedIntValue]);
	CGFloat notch = 0;
	NSApplicationPresentationOptions hidden = NSApplicationPresentationFullScreen | NSApplicationPresentationHideMenuBar | NSApplicationPresentationAutoHideMenuBar;
	if (@available(macOS 12.0, *)) { // with the menu bar there it is only a large window
		if (NSApp.currentSystemPresentationOptions & hidden) notch = s.safeAreaInsets.top;
	}
	NSArray *windows = CFBridgingRelease(CGWindowListCopyWindowInfo(kCGWindowListOptionOnScreenOnly | kCGWindowListExcludeDesktopElements, kCGNullWindowID));
	NSSet *owners = hsMediaOwners(windows, screen, notch, getpid());
	if (owners.count == 0) return 0;
	CFDictionaryRef all = NULL;
	if (IOPMCopyAssertionsByProcess(&all) != kIOReturnSuccess || all == NULL) return 1;
	return hsMediaKeepsAwake(CFBridgingRelease(all), owners, ^NSString *(pid_t pid) {
		char buf[PROC_PIDPATHINFO_MAXSIZE];
		return proc_pidpath(pid, buf, sizeof buf) > 0 ? [NSString stringWithUTF8String:buf] : nil;
	}) ? 2 : 1;
}

// hsMediaCase: the two rules on made-up windows and assertions, for the test (cgo is not allowed in _test files)
static int hsMediaCase(double x, double y, double w, double h, int layer, double notch, int holder, const char *type, const char *holderPath) {
	NSDictionary *bounds = CFBridgingRelease(CGRectCreateDictionaryRepresentation(CGRectMake(x, y, w, h)));
	NSArray *windows = @[@{ (id)kCGWindowOwnerPID: @10, (id)kCGWindowLayer: @(layer), (id)kCGWindowAlpha: @1, (id)kCGWindowBounds: bounds }];
	NSSet *owners = hsMediaOwners(windows, CGRectMake(0, 0, 1920, 1080), notch, 99);
	if (owners.count == 0) return 0;
	NSString *path = [NSString stringWithUTF8String:holderPath];
	NSDictionary *assertions = @{ @(holder): @[@{ @"AssertType": [NSString stringWithUTF8String:type], @"AssertLevel": @255 }] };
	return hsMediaKeepsAwake(assertions, owners, ^NSString *(pid_t pid) { return pid == 10 ? @"/Applications/Player.app/Contents/MacOS/player" : path; }) ? 2 : 1;
}
*/
import "C"

import "unsafe"

func mediaCase(window rect, layer int, notch float64, holder int, assertion, holderPath string) int {
	kind, path := C.CString(assertion), C.CString(holderPath)
	defer C.free(unsafe.Pointer(kind))
	defer C.free(unsafe.Pointer(path))
	return int(C.hsMediaCase(C.double(window.X), C.double(window.Y), C.double(window.W), C.double(window.H), C.int(layer), C.double(notch), C.int(holder), kind, path))
}
