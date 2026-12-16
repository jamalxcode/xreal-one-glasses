package main

/*
#cgo LDFLAGS: -framework IOKit -framework CoreGraphics -framework CoreFoundation
#include <IOKit/pwr_mgt/IOPMLib.h>
#include <CoreGraphics/CoreGraphics.h>

static IOPMAssertionID awakeID = 0;

// Keeps the display (and so the Mac) from sleeping. Returns 0 on success.
static int awakeHold(void) {
	if (awakeID) return 0;
	return IOPMAssertionCreateWithName(kIOPMAssertionTypePreventUserIdleDisplaySleep,
		kIOPMAssertionLevelOn, CFSTR("XREAL One Deck: watching on the glasses"), &awakeID) == kIOReturnSuccess ? 0 : -1;
}
static void awakeRelease(void) {
	if (awakeID) { IOPMAssertionRelease(awakeID); awakeID = 0; }
}
static int awakeHeld(void) { return awakeID != 0; }

static void displayBounds(CGDirectDisplayID d, double *x, double *y, double *w, double *h) {
	CGRect r = CGDisplayBounds(d);
	*x = r.origin.x; *y = r.origin.y; *w = r.size.width; *h = r.size.height;
}
static int setOrigin(CGDirectDisplayID d, int x, int y) {
	CGDisplayConfigRef c;
	if (CGBeginDisplayConfiguration(&c) != kCGErrorSuccess) return -2;
	CGConfigureDisplayOrigin(c, d, x, y);
	return CGCompleteDisplayConfiguration(c, kCGConfigureForSession);
}
*/
import "C"

import "fmt"

func keepAwake(on bool) error {
	if !on {
		C.awakeRelease()
		return nil
	}
	if C.awakeHold() != 0 {
		return fmt.Errorf("macOS refused to keep the Mac awake")
	}
	return nil
}

func awakeActive() bool { return C.awakeHeld() == 1 }

type rect struct{ X, Y, W, H float64 }

func boundsOf(id uint32) rect {
	var x, y, w, h C.double
	C.displayBounds(C.CGDirectDisplayID(id), &x, &y, &w, &h)
	return rect{float64(x), float64(y), float64(w), float64(h)}
}

func setDisplayOrigin(id uint32, x, y int) error {
	if r := C.setOrigin(C.CGDirectDisplayID(id), C.int(x), C.int(y)); r != 0 {
		return fmt.Errorf("macOS refused to move the display (code %d)", int(r))
	}
	return nil
}
