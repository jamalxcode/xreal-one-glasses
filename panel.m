// The control panel as a native window: a WKWebView showing the local page.
// Manual retain/release (no ARC). Everything here runs on the main thread.
#import <Cocoa/Cocoa.h>
#import <WebKit/WebKit.h>
#include "menubar.h"

@interface XDPanel : NSObject <NSWindowDelegate, WKUIDelegate, WKNavigationDelegate>
@end

static NSWindow *panelWin;
static WKWebView *panelWeb;
static XDPanel *panelDel;
static NSString *panelOrigin; // e.g. http://127.0.0.1:8737

static BOOL isLocal(NSURL *u) {
	if (!u) return YES;
	NSString *s = u.absoluteString;
	return [s isEqualToString:@"about:blank"] || (panelOrigin && [s hasPrefix:panelOrigin]);
}

@implementation XDPanel
// Links to anything but the deck itself open in the default browser.
- (void)webView:(WKWebView *)wv decidePolicyForNavigationAction:(WKNavigationAction *)a
	decisionHandler:(void (^)(WKNavigationActionPolicy))h {
	if (isLocal(a.request.URL)) { h(WKNavigationActionPolicyAllow); return; }
	[[NSWorkspace sharedWorkspace] openURL:a.request.URL];
	h(WKNavigationActionPolicyCancel);
}
// target=_blank / window.open
- (WKWebView *)webView:(WKWebView *)wv createWebViewWithConfiguration:(WKWebViewConfiguration *)c
	forNavigationAction:(WKNavigationAction *)a windowFeatures:(WKWindowFeatures *)f {
	if (a.request.URL) {
		if (isLocal(a.request.URL)) [wv loadRequest:a.request];
		else [[NSWorkspace sharedWorkspace] openURL:a.request.URL];
	}
	return nil;
}
// <input type="file">
- (void)webView:(WKWebView *)wv runOpenPanelWithParameters:(WKOpenPanelParameters *)p
	initiatedByFrame:(WKFrameInfo *)fr completionHandler:(void (^)(NSArray<NSURL *> *))done {
	NSOpenPanel *op = [NSOpenPanel openPanel];
	op.allowsMultipleSelection = p.allowsMultipleSelection;
	op.canChooseDirectories = NO;
	[op beginSheetModalForWindow:panelWin completionHandler:^(NSModalResponse r) {
		done(r == NSModalResponseOK ? op.URLs : nil);
	}];
}
- (void)webView:(WKWebView *)wv runJavaScriptAlertPanelWithMessage:(NSString *)msg
	initiatedByFrame:(WKFrameInfo *)fr completionHandler:(void (^)(void))done {
	NSAlert *al = [NSAlert new];
	al.messageText = msg;
	[al beginSheetModalForWindow:panelWin completionHandler:^(NSModalResponse r) { done(); }];
	[al release];
}
- (void)webView:(WKWebView *)wv runJavaScriptConfirmPanelWithMessage:(NSString *)msg
	initiatedByFrame:(WKFrameInfo *)fr completionHandler:(void (^)(BOOL))done {
	NSAlert *al = [NSAlert new];
	al.messageText = msg;
	[al addButtonWithTitle:@"OK"];
	[al addButtonWithTitle:@"Cancel"];
	[al beginSheetModalForWindow:panelWin completionHandler:^(NSModalResponse r) {
		done(r == NSAlertFirstButtonReturn);
	}];
	[al release];
}
- (void)webView:(WKWebView *)wv runJavaScriptTextInputPanelWithPrompt:(NSString *)prompt
	defaultText:(NSString *)def initiatedByFrame:(WKFrameInfo *)fr
	completionHandler:(void (^)(NSString *))done {
	NSAlert *al = [NSAlert new];
	al.messageText = prompt;
	[al addButtonWithTitle:@"OK"];
	[al addButtonWithTitle:@"Cancel"];
	NSTextField *tf = [[NSTextField alloc] initWithFrame:NSMakeRect(0, 0, 260, 24)];
	tf.stringValue = def ?: @"";
	al.accessoryView = tf;
	[al beginSheetModalForWindow:panelWin completionHandler:^(NSModalResponse r) {
		done(r == NSAlertFirstButtonReturn ? tf.stringValue : nil);
	}];
	[tf release];
	[al release];
}
// Closing the window hides the app from the Dock again; the menu bar icon stays.
- (void)windowWillClose:(NSNotification *)n {
	[panelWeb loadHTMLString:@"" baseURL:nil]; // stop the page polling while hidden
	[NSApp setActivationPolicy:NSApplicationActivationPolicyAccessory];
}
@end

static NSMenuItem *menuOf(NSString *title, NSArray *items) {
	NSMenuItem *top = [[NSMenuItem alloc] initWithTitle:title action:nil keyEquivalent:@""];
	NSMenu *m = [[NSMenu alloc] initWithTitle:title];
	for (NSMenuItem *it in items) [m addItem:it];
	top.submenu = m;
	[m release];
	return [top autorelease];
}

static NSMenuItem *mi(NSString *t, SEL s, NSString *k) {
	return [[[NSMenuItem alloc] initWithTitle:t action:s keyEquivalent:k] autorelease];
}

// The app menu bar shown while the panel is in front, so ⌘C/⌘V/⌘W etc. work.
void panelInstallMainMenu(void) {
	NSMenu *bar = [NSMenu new];
	NSMenuItem *hideOthers = mi(@"Hide Others", @selector(hideOtherApplications:), @"h");
	hideOthers.keyEquivalentModifierMask = NSEventModifierFlagCommand | NSEventModifierFlagOption;
	[bar addItem:menuOf(@"XREAL One Deck", @[
		mi(@"About XREAL One Deck", @selector(orderFrontStandardAboutPanel:), @""),
		[NSMenuItem separatorItem],
		mi(@"Hide XREAL One Deck", @selector(hide:), @"h"), hideOthers,
		[NSMenuItem separatorItem],
		mi(@"Quit XREAL One Deck", @selector(terminate:), @"q"),
	])];
	NSMenuItem *redo = mi(@"Redo", @selector(redo:), @"z");
	redo.keyEquivalentModifierMask = NSEventModifierFlagCommand | NSEventModifierFlagShift;
	[bar addItem:menuOf(@"Edit", @[
		mi(@"Undo", @selector(undo:), @"z"), redo, [NSMenuItem separatorItem],
		mi(@"Cut", @selector(cut:), @"x"), mi(@"Copy", @selector(copy:), @"c"),
		mi(@"Paste", @selector(paste:), @"v"), mi(@"Select All", @selector(selectAll:), @"a"),
	])];
	NSMenuItem *fs = mi(@"Enter Full Screen", @selector(toggleFullScreen:), @"f");
	fs.keyEquivalentModifierMask = NSEventModifierFlagCommand | NSEventModifierFlagControl;
	[bar addItem:menuOf(@"View", @[mi(@"Reload", @selector(reload:), @"r"), fs])];
	NSMenuItem *win = menuOf(@"Window", @[
		mi(@"Minimize", @selector(performMiniaturize:), @"m"),
		mi(@"Close", @selector(performClose:), @"w"),
	]);
	[bar addItem:win];
	NSApp.windowsMenu = win.submenu;
	NSApp.mainMenu = bar;
	[bar release];
}

static void makePanel(void) {
	panelDel = [XDPanel new];
	WKWebViewConfiguration *cfg = [WKWebViewConfiguration new];
	cfg.preferences.elementFullscreenEnabled = YES;
	cfg.mediaTypesRequiringUserActionForPlayback = WKAudiovisualMediaTypeNone;
	panelWeb = [[WKWebView alloc] initWithFrame:NSMakeRect(0, 0, 940, 660) configuration:cfg];
	[cfg release];
	panelWeb.UIDelegate = panelDel;
	panelWeb.navigationDelegate = panelDel;
	panelWeb.allowsBackForwardNavigationGestures = NO;

	panelWin = [[NSWindow alloc] initWithContentRect:NSMakeRect(0, 0, 940, 660)
		styleMask:NSWindowStyleMaskTitled | NSWindowStyleMaskClosable |
		          NSWindowStyleMaskMiniaturizable | NSWindowStyleMaskResizable
		backing:NSBackingStoreBuffered defer:NO];
	panelWin.releasedWhenClosed = NO;
	panelWin.title = @"XREAL One Deck";
	panelWin.minSize = NSMakeSize(480, 360);
	panelWin.contentView = panelWeb;
	panelWin.delegate = panelDel;
	panelWin.collectionBehavior = NSWindowCollectionBehaviorFullScreenPrimary;
	[panelWin center];
	[panelWin setFrameAutosaveName:@"XDControlPanelCompact"];
}

static NSString *noFragment(NSString *s) {
	NSRange r = [s rangeOfString:@"#"];
	return r.location == NSNotFound ? s : [s substringToIndex:r.location];
}

void panelShow(const char *url) {
	NSString *u = [[NSString alloc] initWithUTF8String:url];
	dispatch_async(dispatch_get_main_queue(), ^{
		if (!panelWin) makePanel();
		if (!panelOrigin) panelOrigin = [noFragment(u) retain];
		NSString *cur = panelWeb.URL.absoluteString;
		NSRange h = [u rangeOfString:@"#"];
		if (panelWin.visible && cur && [noFragment(cur) isEqualToString:noFragment(u)]) {
			// Already showing the deck: just switch view through its hash router.
			if (h.location != NSNotFound) {
				NSString *frag = [u substringFromIndex:h.location + 1];
				frag = [frag stringByReplacingOccurrencesOfString:@"'" withString:@""];
				NSString *js = [NSString stringWithFormat:@"location.hash='%@';", frag];
				[panelWeb evaluateJavaScript:js completionHandler:nil];
			}
		} else {
			[panelWeb loadRequest:[NSURLRequest requestWithURL:[NSURL URLWithString:u]]];
		}
		[u release];
		[NSApp setActivationPolicy:NSApplicationActivationPolicyRegular];
		[panelWin makeKeyAndOrderFront:nil];
		[NSApp activateIgnoringOtherApps:YES];
	});
}

int panelVisible(void) {
	__block int v = 0;
	if ([NSThread isMainThread]) return panelWin && panelWin.visible;
	dispatch_sync(dispatch_get_main_queue(), ^{ v = panelWin && panelWin.visible; });
	return v;
}
