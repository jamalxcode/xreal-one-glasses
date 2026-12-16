// Menu bar status item. Manual retain/release (no ARC); every object made
// here lives for the life of the app.
#import <Cocoa/Cocoa.h>
#include "menubar.h"

extern void goMenuAction(int action, int index);

@interface XDTarget : NSObject <NSApplicationDelegate>
@end
@implementation XDTarget
- (void)act:(NSMenuItem *)it {
	goMenuAction((int)(it.tag / 1000), (int)(it.tag % 1000));
}
// Opening the app again (Finder, Dock, Spotlight) shows the control panel.
- (BOOL)applicationShouldHandleReopen:(NSApplication *)app hasVisibleWindows:(BOOL)vis {
	if (!vis) goMenuAction(XD_OPEN, 0);
	return YES;
}
// Closing the panel window doesn't quit: the menu bar icon keeps running.
- (BOOL)applicationShouldTerminateAfterLastWindowClosed:(NSApplication *)app {
	return NO;
}
@end

static NSStatusItem *item;
static XDTarget *target;
static NSMenuItem *statusMI, *profilesMI, *updateMI, *loginMI;

static NSMenuItem *mk(NSString *title, int action, int index) {
	NSMenuItem *m = [[NSMenuItem alloc] initWithTitle:title action:@selector(act:) keyEquivalent:@""];
	m.target = target;
	m.tag = action * 1000 + index;
	return m;
}

void menubarRun(void) {
	@autoreleasepool {
		[NSApplication sharedApplication];
		[NSApp setActivationPolicy:NSApplicationActivationPolicyAccessory];
		target = [XDTarget new];
		NSApp.delegate = target;
		panelInstallMainMenu();

		item = [[[NSStatusBar systemStatusBar] statusItemWithLength:NSVariableStatusItemLength] retain];
		NSImage *img = [NSImage imageWithSystemSymbolName:@"eyeglasses" accessibilityDescription:@"XREAL One Deck"];
		if (img) {
			img.template = YES;
			item.button.image = img;
		} else {
			item.button.title = @"XR";
		}

		NSMenu *menu = [NSMenu new];
		menu.autoenablesItems = NO;

		statusMI = [[NSMenuItem alloc] initWithTitle:@"Looking for glasses…" action:nil keyEquivalent:@""];
		statusMI.enabled = NO;
		[menu addItem:statusMI];
		[menu addItem:[NSMenuItem separatorItem]];

		[menu addItem:mk(@"Open control panel", XD_OPEN, 0)];
		profilesMI = [[NSMenuItem alloc] initWithTitle:@"Modes & profiles" action:nil keyEquivalent:@""];
		profilesMI.submenu = [NSMenu new];
		profilesMI.submenu.autoenablesItems = NO;
		[menu addItem:profilesMI];
		[menu addItem:[NSMenuItem separatorItem]];

		updateMI = mk(@"Check for updates", XD_UPDATE, 0);
		[menu addItem:updateMI];
		loginMI = mk(@"Launch at login", XD_LOGIN, 0);
		[menu addItem:loginMI];
		[menu addItem:[NSMenuItem separatorItem]];

		NSMenuItem *quit = mk(@"Quit XREAL One Deck", XD_QUIT, 0);
		quit.keyEquivalent = @"q";
		[menu addItem:quit];

		item.menu = menu;
		[NSApp run];
	}
}

void menubarSetStatus(const char *text) {
	@autoreleasepool {
		NSString *t = [NSString stringWithUTF8String:text];
		dispatch_async(dispatch_get_main_queue(), ^{
			statusMI.title = t;
		});
	}
}

void menubarSetProfiles(const char *names, int autoIdx) {
	@autoreleasepool {
		NSString *joined = [NSString stringWithUTF8String:names];
		dispatch_async(dispatch_get_main_queue(), ^{
			NSMenu *sub = profilesMI.submenu;
			[sub removeAllItems];
			NSArray *parts = joined.length ? [joined componentsSeparatedByString:@"\n"] : @[];
			for (NSUInteger i = 0; i < parts.count && i < 999; i++) {
				if ([parts[i] isEqualToString:@"-"]) {
					[sub addItem:[NSMenuItem separatorItem]];
					continue;
				}
				NSMenuItem *m = mk(parts[i], XD_PROFILE, (int)i);
				if ((int)i == autoIdx) m.toolTip = @"Applied automatically when the glasses connect";
				[sub addItem:m];
				[m release];
			}
			if (parts.count == 0) {
				NSMenuItem *none = [[NSMenuItem alloc] initWithTitle:@"No profiles yet" action:nil keyEquivalent:@""];
				none.enabled = NO;
				[sub addItem:none];
				[none release];
			}
		});
	}
}

void menubarSetUpdate(const char *label, int install) {
	@autoreleasepool {
		NSString *t = [NSString stringWithUTF8String:label];
		dispatch_async(dispatch_get_main_queue(), ^{
			updateMI.title = t;
			updateMI.tag = XD_UPDATE * 1000 + (install ? 1 : 0);
		});
	}
}

void menubarSetLogin(int on, int enabled) {
	dispatch_async(dispatch_get_main_queue(), ^{
		loginMI.state = on ? NSControlStateValueOn : NSControlStateValueOff;
		loginMI.enabled = enabled ? YES : NO;
	});
}

void menubarQuit(void) {
	dispatch_async(dispatch_get_main_queue(), ^{
		[NSApp terminate:nil];
	});
}
