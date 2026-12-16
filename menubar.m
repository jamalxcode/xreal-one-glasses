// Menu bar status item. Manual retain/release (no ARC); every object made
// here lives for the life of the app.
#import <Cocoa/Cocoa.h>
#import <Carbon/Carbon.h>
#include "menubar.h"

extern void goMenuAction(int action, int index);
extern void goCommand(char *cmd, int toggle);
extern void goOpenURL(char *url);
extern void goHotkey(int id);

@interface XDTarget : NSObject <NSApplicationDelegate>
@end
@implementation XDTarget
- (void)act:(NSMenuItem *)it {
	goMenuAction((int)(it.tag / 1000), (int)(it.tag % 1000));
}
- (void)cmd:(NSMenuItem *)it {
	goCommand((char *)[(NSString *)it.representedObject UTF8String], 1);
}
// xreal-deck:// links (Shortcuts, Raycast, a browser, `open xreal-deck://…`).
- (void)application:(NSApplication *)app openURLs:(NSArray<NSURL *> *)urls {
	for (NSURL *u in urls) goOpenURL((char *)u.absoluteString.UTF8String);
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

void menubarSetProfiles(const char *spec) {
	@autoreleasepool {
		NSString *joined = [NSString stringWithUTF8String:spec];
		dispatch_async(dispatch_get_main_queue(), ^{
			NSMenu *sub = profilesMI.submenu;
			[sub removeAllItems];
			NSArray *lines = joined.length ? [joined componentsSeparatedByString:@"\n"] : @[];
			for (NSString *line in lines) {
				if ([line isEqualToString:@"-"]) {
					[sub addItem:[NSMenuItem separatorItem]];
					continue;
				}
				NSArray *f = [line componentsSeparatedByString:@"\t"];
				if (f.count < 2) continue;
				NSMenuItem *m = [[NSMenuItem alloc] initWithTitle:f[1] action:@selector(cmd:) keyEquivalent:@""];
				m.target = target;
				m.representedObject = f[0];
				if (f.count > 2 && [f[2] length]) {
					m.keyEquivalent = f[2];
					m.keyEquivalentModifierMask = NSEventModifierFlagControl | NSEventModifierFlagOption | NSEventModifierFlagCommand;
				}
				if (f.count > 3 && [f[3] length]) m.toolTip = f[3];
				[sub addItem:m];
				[m release];
			}
		});
	}
}

static OSStatus onHotkey(EventHandlerCallRef next, EventRef ev, void *ud) {
	EventHotKeyID hk;
	if (GetEventParameter(ev, kEventParamDirectObject, typeEventHotKeyID, NULL, sizeof hk, NULL, &hk) == noErr)
		goHotkey((int)hk.id);
	return noErr;
}

void hotkeyRegister(int id, int keycode) {
	dispatch_async(dispatch_get_main_queue(), ^{
		static BOOL installed = NO;
		if (!installed) {
			EventTypeSpec t = { kEventClassKeyboard, kEventHotKeyPressed };
			InstallApplicationEventHandler(&onHotkey, 1, &t, NULL, NULL);
			installed = YES;
		}
		EventHotKeyID hid = { 'XRDK', (UInt32)id };
		EventHotKeyRef ref;
		if (RegisterEventHotKey((UInt32)keycode, cmdKey | optionKey | controlKey, hid, GetApplicationEventTarget(), 0, &ref) != noErr)
			NSLog(@"XREAL One Deck: shortcut %d is taken by another app", id);
	});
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
