//go:build darwin && !purego

package main

/*
#cgo CFLAGS: -x objective-c
#cgo LDFLAGS: -framework Cocoa -framework WebKit
#import <Cocoa/Cocoa.h>
#import <WebKit/WebKit.h>

static WKWebView *findWebView(NSView *view) {
	if ([view isKindOfClass:[WKWebView class]]) return (WKWebView *)view;
	for (NSView *sub in view.subviews) {
		WKWebView *found = findWebView(sub);
		if (found) return found;
	}
	return nil;
}

// keepRunningWhenHidden stops WebKit from slowing the page's timers while
// the window is hidden or behind other windows, so accessibility checks
// keep their pace in the background. It returns 0 if a setting was refused.
static int keepRunningWhenHidden(void *window) {
	NSWindow *w = (__bridge NSWindow *)window;
	WKWebView *webView = findWebView(w.contentView);
	if (!webView) return 0;
	WKPreferences *prefs = webView.configuration.preferences;
	int ok = 1;
	for (NSString *key in @[@"hiddenPageDOMTimerThrottlingEnabled", @"hiddenPageDOMTimerThrottlingAutoIncreases", @"pageVisibilityBasedProcessSuppressionEnabled"]) {
		@try {
			[prefs setValue:@NO forKey:key];
		} @catch (NSException *e) {
			ok = 0;
		}
	}
	return ok;
}
*/
import "C"

import (
	"log"

	"github.com/wailsapp/wails/v3/pkg/application"
)

func keepRunningWhenHidden(w *application.WebviewWindow) {
	application.InvokeAsync(func() {
		if p := w.NativeWindow(); p != nil && C.keepRunningWhenHidden(p) == 0 {
			log.Println("dgm: WebKit refused a setting for running while hidden")
		}
	})
}
