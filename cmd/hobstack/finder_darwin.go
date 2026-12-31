//go:build darwin && cgo

package main

// Folders and files opened in Finder from HobStack (chat links, Show in Finder): directly from the app,
// through NSWorkspace, after HobStack yields the front position to Finder (yieldActivationToApplication, macOS 14+).
// With `open` started from the background, Finder became active, but its window stayed under the HobStack window.

/*
#cgo CFLAGS: -x objective-c -fobjc-arc
#cgo LDFLAGS: -framework Cocoa -framework UniformTypeIdentifiers
#import <Cocoa/Cocoa.h>
#import <UniformTypeIdentifiers/UniformTypeIdentifiers.h>
#include <stdlib.h>

static void hsFinderOpen(const char *p, int reveal) {
	NSString *path = [NSString stringWithUTF8String:p]; // the copy, before dispatch (C.free after the call)
	dispatch_async(dispatch_get_main_queue(), ^{
		NSURL *u = [NSURL fileURLWithPath:path];
		if (@available(macOS 14.0, *)) {
			[NSApp yieldActivationToApplicationWithBundleIdentifier:@"com.apple.finder"];
		}
		NSWorkspace *ws = [NSWorkspace sharedWorkspace];
		if (reveal) {
			[ws activateFileViewerSelectingURLs:@[u]];
			return;
		}
		NSURL *finder = [ws URLForApplicationWithBundleIdentifier:@"com.apple.finder"];
		NSWorkspaceOpenConfiguration *c = [NSWorkspaceOpenConfiguration configuration];
		c.activates = YES;
		if (finder != nil) {
			[ws openURLs:@[u] withApplicationAtURL:finder configuration:c completionHandler:nil];
		} else {
			[ws openURL:u configuration:c completionHandler:nil];
		}
	});
}

// hsHandles: the app is among those that open such an address or file.
static BOOL hsHandles(NSURL *app, NSArray<NSURL *> *apps) {
	for (NSURL *a in apps) {
		if ([a.path isEqualToString:app.path]) return YES;
	}
	return NO;
}

// hsBrowserFor: see opener.Browser. A browser = an app that opens both web addresses and web pages (a video player may
// open addresses, an editor pages). The caller frees the answer; NULL = leave it to the system.
static char *hsBrowserFor(const char *p) {
	@autoreleasepool {
		if (@available(macOS 12.0, *)) {
			NSWorkspace *ws = [NSWorkspace sharedWorkspace];
			NSURL *web = [NSURL URLWithString:@"https://example.com"];
			NSURL *mine = [ws URLForApplicationToOpenURL:web];
			NSURL *app = [ws URLForApplicationToOpenURL:[NSURL fileURLWithPath:[NSString stringWithUTF8String:p]]];
			if (mine == nil || app == nil || [mine.path isEqualToString:app.path]) return NULL;
			if (!hsHandles(app, [ws URLsForApplicationsToOpenURL:web])) return NULL;
			if (!hsHandles(app, [ws URLsForApplicationsToOpenContentType:UTTypeHTML])) return NULL;
			return strdup(mine.path.UTF8String);
		}
		return NULL;
	}
}
*/
import "C"

import (
	"os"
	"unsafe"

	"hobstack/internal/opener"
)

func init() {
	opener.Browser = browserFor
	opener.Native = func(path string, reveal bool) error {
		if _, err := os.Stat(path); err != nil {
			return err // like `open`: a path that does not exist is an error, not an empty window
		}
		cp := C.CString(path)
		defer C.free(unsafe.Pointer(cp))
		C.hsFinderOpen(cp, C.int(map[bool]int{false: 0, true: 1}[reveal]))
		return nil
	}
}

func browserFor(path string) string {
	cp := C.CString(path)
	defer C.free(unsafe.Pointer(cp))
	app := C.hsBrowserFor(cp)
	if app == nil {
		return ""
	}
	defer C.free(unsafe.Pointer(app))
	return C.GoString(app)
}
