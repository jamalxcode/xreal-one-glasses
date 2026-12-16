// Screen-change callback and the main run loop used without the menu bar.
#include <CoreGraphics/CoreGraphics.h>
#include <CoreFoundation/CoreFoundation.h>
#include "_cgo_export.h"

static void onReconfig(CGDirectDisplayID d, CGDisplayChangeSummaryFlags f, void *u) {
	if (f & kCGDisplayBeginConfigurationFlag) return;
	goDevicesChanged();
}

void xdWatchDisplays(void) { CGDisplayRegisterReconfigurationCallback(onReconfig, NULL); }
void xdRunMainLoop(void) { CFRunLoopRun(); }

// Called from the HID thread (native.go) when the glasses' interfaces change.
void xdHIDChanged(void) { goDevicesChanged(); }
