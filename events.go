package main

// Plug and unplug events: macOS tells us when a screen comes or goes, and the
// HID thread tells us when the glasses' USB interfaces appear or disappear.
// The wear loop wakes on either instead of waiting for its next poll.

/*
#cgo LDFLAGS: -framework CoreGraphics -framework CoreFoundation
void xdWatchDisplays(void);
void xdRunMainLoop(void);
*/
import "C"

// devChanged receives a signal whenever a screen or the glasses' HID
// interfaces are added or removed.
var devChanged = make(chan struct{}, 1)

//export goDevicesChanged
func goDevicesChanged() {
	select {
	case devChanged <- struct{}{}:
	default:
	}
}

// watchDevices registers for screen changes; call it from the main thread.
func watchDevices() { C.xdWatchDisplays() }

// runMainLoop runs the main thread's run loop when there is no menu bar, so
// macOS keeps the screen list current and delivers screen-change events.
func runMainLoop() { C.xdRunMainLoop() }
