package main

/*
#cgo LDFLAGS: -framework CoreGraphics -framework CoreFoundation -framework IOKit
#include <CoreGraphics/CoreGraphics.h>
#include <IOKit/hid/IOHIDManager.h>
#include <pthread.h>
#include <string.h>

// ---------- displays ----------
static int listDisplays(CGDirectDisplayID *out, int max) {
	uint32_t n = 0;
	CGGetOnlineDisplayList(max, out, &n);
	return (int)n;
}
static CFArrayRef copyModes(CGDirectDisplayID d) {
	const void *k[] = { kCGDisplayShowDuplicateLowResolutionModes };
	const void *v[] = { kCFBooleanTrue };
	CFDictionaryRef opt = CFDictionaryCreate(NULL, k, v, 1, &kCFTypeDictionaryKeyCallBacks, &kCFTypeDictionaryValueCallBacks);
	CFArrayRef a = CGDisplayCopyAllDisplayModes(d, opt);
	CFRelease(opt);
	return a;
}
static int modeCount(CGDirectDisplayID d) {
	CFArrayRef a = copyModes(d);
	if (!a) return 0;
	int n = (int)CFArrayGetCount(a);
	CFRelease(a);
	return n;
}
static void fillMode(CGDisplayModeRef m, int *w, int *h, int *pw, int *ph, double *hz, int *usable) {
	*w = (int)CGDisplayModeGetWidth(m);
	*h = (int)CGDisplayModeGetHeight(m);
	*pw = (int)CGDisplayModeGetPixelWidth(m);
	*ph = (int)CGDisplayModeGetPixelHeight(m);
	*hz = CGDisplayModeGetRefreshRate(m);
	*usable = CGDisplayModeIsUsableForDesktopGUI(m) ? 1 : 0;
}
static int modeAt(CGDirectDisplayID d, int i, int *w, int *h, int *pw, int *ph, double *hz, int *usable) {
	CFArrayRef a = copyModes(d);
	if (!a) return -1;
	if (i < 0 || i >= CFArrayGetCount(a)) { CFRelease(a); return -1; }
	fillMode((CGDisplayModeRef)CFArrayGetValueAtIndex(a, i), w, h, pw, ph, hz, usable);
	CFRelease(a);
	return 0;
}
static int currentMode(CGDirectDisplayID d, int *w, int *h, int *pw, int *ph, double *hz, int *usable) {
	CGDisplayModeRef m = CGDisplayCopyDisplayMode(d);
	if (!m) return -1;
	fillMode(m, w, h, pw, ph, hz, usable);
	CGDisplayModeRelease(m);
	return 0;
}
static int setMode(CGDirectDisplayID d, int i) {
	CFArrayRef a = copyModes(d);
	if (!a) return -1;
	if (i < 0 || i >= CFArrayGetCount(a)) { CFRelease(a); return -1; }
	CGDisplayConfigRef c;
	if (CGBeginDisplayConfiguration(&c) != kCGErrorSuccess) { CFRelease(a); return -2; }
	CGConfigureDisplayWithDisplayMode(c, d, (CGDisplayModeRef)CFArrayGetValueAtIndex(a, i), NULL);
	int r = CGCompleteDisplayConfiguration(c, kCGConfigureForSession);
	CFRelease(a);
	return r;
}
// master == 0 stops mirroring for d
static int setMirror(CGDirectDisplayID d, CGDirectDisplayID master) {
	CGDisplayConfigRef c;
	if (CGBeginDisplayConfiguration(&c) != kCGErrorSuccess) return -2;
	CGConfigureDisplayMirrorOfDisplay(c, d, master);
	return CGCompleteDisplayConfiguration(c, kCGConfigureForSession);
}

// ---------- HID ----------
#define RING 1024
#define MAXDEV 16
typedef struct { int iface; int id; int len; uint8_t data[64]; } rep;
static rep ring[RING];
static long head = 0;
static pthread_mutex_t mu = PTHREAD_MUTEX_INITIALIZER;
static IOHIDDeviceRef devs[MAXDEV];
static int ndev = 0;
static uint8_t bufs[MAXDEV][1024];
static int hidVendor = 0;
static int hidOpenResult = 1;

static void onReport(void *ctx, IOReturn r, void *sender, IOHIDReportType type, uint32_t id, uint8_t *rpt, CFIndex len) {
	pthread_mutex_lock(&mu);
	rep *e = &ring[head % RING];
	e->iface = (int)(intptr_t)ctx;
	e->id = (int)id;
	e->len = len > 64 ? 64 : (int)len;
	memcpy(e->data, rpt, e->len);
	head++;
	pthread_mutex_unlock(&mu);
}
extern void xdHIDChanged(void);
static void onAdd(void *ctx, IOReturn r, void *sender, IOHIDDeviceRef d) {
	pthread_mutex_lock(&mu);
	int slot = -1;
	for (int i = 0; i < ndev; i++) if (devs[i] == NULL) { slot = i; break; }
	if (slot < 0 && ndev < MAXDEV) slot = ndev++;
	if (slot >= 0) {
		CFRetain(d);
		devs[slot] = d;
		IOHIDDeviceRegisterInputReportCallback(d, bufs[slot], sizeof bufs[slot], onReport, (void *)(intptr_t)slot);
	}
	pthread_mutex_unlock(&mu);
	xdHIDChanged();
}
static void onRemove(void *ctx, IOReturn r, void *sender, IOHIDDeviceRef d) {
	pthread_mutex_lock(&mu);
	for (int i = 0; i < ndev; i++) if (devs[i] == d) { CFRelease(d); devs[i] = NULL; }
	pthread_mutex_unlock(&mu);
	xdHIDChanged();
}
static void *hidLoop(void *a) {
	IOHIDManagerRef m = IOHIDManagerCreate(kCFAllocatorDefault, kIOHIDOptionsTypeNone);
	CFMutableDictionaryRef dict = CFDictionaryCreateMutable(NULL, 0, &kCFTypeDictionaryKeyCallBacks, &kCFTypeDictionaryValueCallBacks);
	CFNumberRef vn = CFNumberCreate(NULL, kCFNumberIntType, &hidVendor);
	CFDictionarySetValue(dict, CFSTR(kIOHIDVendorIDKey), vn);
	IOHIDManagerSetDeviceMatching(m, dict);
	CFRelease(vn); CFRelease(dict);
	IOHIDManagerRegisterDeviceMatchingCallback(m, onAdd, NULL);
	IOHIDManagerRegisterDeviceRemovalCallback(m, onRemove, NULL);
	IOHIDManagerScheduleWithRunLoop(m, CFRunLoopGetCurrent(), kCFRunLoopDefaultMode);
	hidOpenResult = IOHIDManagerOpen(m, kIOHIDOptionsTypeNone);
	CFRunLoopRun();
	return NULL;
}
static void hidStart(int vendor) {
	hidVendor = vendor;
	pthread_t t;
	pthread_create(&t, NULL, hidLoop, NULL);
	pthread_detach(t);
}
static int hidOpenStatus(void) { return hidOpenResult; }
static int hidCount(void) { return ndev; }
static int intProp(IOHIDDeviceRef d, CFStringRef key) {
	CFTypeRef v = IOHIDDeviceGetProperty(d, key);
	int out = 0;
	if (v && CFGetTypeID(v) == CFNumberGetTypeID()) CFNumberGetValue((CFNumberRef)v, kCFNumberIntType, &out);
	return out;
}
// returns 0 if slot empty
static int hidInfo(int i, int *vid, int *pid, int *page, int *usage, int *inSize, int *outSize, int *featSize, char *name, int nameLen) {
	pthread_mutex_lock(&mu);
	IOHIDDeviceRef d = (i >= 0 && i < ndev) ? devs[i] : NULL;
	if (!d) { pthread_mutex_unlock(&mu); return 0; }
	*vid = intProp(d, CFSTR(kIOHIDVendorIDKey));
	*pid = intProp(d, CFSTR(kIOHIDProductIDKey));
	*page = intProp(d, CFSTR(kIOHIDPrimaryUsagePageKey));
	*usage = intProp(d, CFSTR(kIOHIDPrimaryUsageKey));
	*inSize = intProp(d, CFSTR(kIOHIDMaxInputReportSizeKey));
	*outSize = intProp(d, CFSTR(kIOHIDMaxOutputReportSizeKey));
	*featSize = intProp(d, CFSTR(kIOHIDMaxFeatureReportSizeKey));
	name[0] = 0;
	CFTypeRef s = IOHIDDeviceGetProperty(d, CFSTR(kIOHIDProductKey));
	if (s && CFGetTypeID(s) == CFStringGetTypeID()) CFStringGetCString((CFStringRef)s, name, nameLen, kCFStringEncodingUTF8);
	pthread_mutex_unlock(&mu);
	return 1;
}
static long hidHead(void) { pthread_mutex_lock(&mu); long h = head; pthread_mutex_unlock(&mu); return h; }
static int hidGet(long idx, int *iface, int *id, uint8_t *data) {
	pthread_mutex_lock(&mu);
	if (idx < head - RING || idx >= head) { pthread_mutex_unlock(&mu); return -1; }
	rep *e = &ring[idx % RING];
	*iface = e->iface; *id = e->id;
	int n = e->len;
	memcpy(data, e->data, n);
	pthread_mutex_unlock(&mu);
	return n;
}
static int hidSend(int i, int kind, int id, uint8_t *data, int len) {
	pthread_mutex_lock(&mu);
	IOHIDDeviceRef d = (i >= 0 && i < ndev) ? devs[i] : NULL;
	if (d) CFRetain(d);
	pthread_mutex_unlock(&mu);
	if (!d) return -1;
	IOReturn r = IOHIDDeviceSetReport(d, kind == 1 ? kIOHIDReportTypeFeature : kIOHIDReportTypeOutput, id, data, len);
	CFRelease(d);
	return (int)r;
}
static int hidGetFeature(int i, int id, uint8_t *data, int cap) {
	pthread_mutex_lock(&mu);
	IOHIDDeviceRef d = (i >= 0 && i < ndev) ? devs[i] : NULL;
	if (d) CFRetain(d);
	pthread_mutex_unlock(&mu);
	if (!d) return -1;
	CFIndex n = cap;
	IOReturn r = IOHIDDeviceGetReport(d, kIOHIDReportTypeFeature, id, data, &n);
	CFRelease(d);
	return r == kIOReturnSuccess ? (int)n : -2;
}
*/
import "C"

import (
	"fmt"
	"unsafe"
)

type Mode struct {
	Index  int     `json:"index"`
	W      int     `json:"w"`
	H      int     `json:"h"`
	PW     int     `json:"pw"`
	PH     int     `json:"ph"`
	Hz     float64 `json:"hz"`
	Usable bool    `json:"usable"`
}

type Display struct {
	ID       uint32 `json:"id"`
	Vendor   uint32 `json:"vendor"`
	Model    uint32 `json:"model"`
	Builtin  bool   `json:"builtin"`
	Main     bool   `json:"main"`
	MirrorOf uint32 `json:"mirrorOf"`
	Mirrored bool   `json:"mirrored"`
	Current  Mode   `json:"current"`
	Glasses  bool   `json:"glasses"`
}

func modeFrom(f func(w, h, pw, ph *C.int, hz *C.double, u *C.int) C.int) (Mode, bool) {
	var w, h, pw, ph, u C.int
	var hz C.double
	if f(&w, &h, &pw, &ph, &hz, &u) != 0 {
		return Mode{}, false
	}
	return Mode{W: int(w), H: int(h), PW: int(pw), PH: int(ph), Hz: float64(hz), Usable: u == 1}, true
}

func listDisplays(glassesVendor uint32) []Display {
	var ids [16]C.CGDirectDisplayID
	n := int(C.listDisplays(&ids[0], 16))
	out := make([]Display, 0, n)
	for i := 0; i < n; i++ {
		id := ids[i]
		d := Display{
			ID:       uint32(id),
			Vendor:   uint32(C.CGDisplayVendorNumber(id)),
			Model:    uint32(C.CGDisplayModelNumber(id)),
			Builtin:  C.CGDisplayIsBuiltin(id) != 0,
			Main:     C.CGDisplayIsMain(id) != 0,
			MirrorOf: uint32(C.CGDisplayMirrorsDisplay(id)),
			Mirrored: C.CGDisplayIsInMirrorSet(id) != 0,
		}
		d.Current, _ = modeFrom(func(w, h, pw, ph *C.int, hz *C.double, u *C.int) C.int {
			return C.currentMode(id, w, h, pw, ph, hz, u)
		})
		d.Glasses = d.Vendor == glassesVendor
		out = append(out, d)
	}
	return out
}

func displayModes(id uint32) []Mode {
	did := C.CGDirectDisplayID(id)
	n := int(C.modeCount(did))
	out := make([]Mode, 0, n)
	for i := 0; i < n; i++ {
		ii := C.int(i)
		m, ok := modeFrom(func(w, h, pw, ph *C.int, hz *C.double, u *C.int) C.int {
			return C.modeAt(did, ii, w, h, pw, ph, hz, u)
		})
		if ok {
			m.Index = i
			out = append(out, m)
		}
	}
	return out
}

func setDisplayMode(id uint32, idx int) error {
	if r := C.setMode(C.CGDirectDisplayID(id), C.int(idx)); r != 0 {
		return fmt.Errorf("macOS refused the mode change (code %d)", int(r))
	}
	return nil
}

func setMirror(id, master uint32) error {
	if r := C.setMirror(C.CGDirectDisplayID(id), C.CGDirectDisplayID(master)); r != 0 {
		return fmt.Errorf("macOS refused the mirror change (code %d)", int(r))
	}
	return nil
}

type HIDIface struct {
	Index    int    `json:"index"`
	Name     string `json:"name"`
	VID      int    `json:"vid"`
	PID      int    `json:"pid"`
	Page     int    `json:"usagePage"`
	Usage    int    `json:"usage"`
	InSize   int    `json:"inSize"`
	OutSize  int    `json:"outSize"`
	FeatSize int    `json:"featureSize"`
}

type HIDReport struct {
	Seq   int64  `json:"seq"`
	Iface int    `json:"iface"`
	ID    int    `json:"id"`
	Hex   string `json:"hex"`
}

func hidStart(vendor int) { C.hidStart(C.int(vendor)) }
func hidOpenStatus() int  { return int(C.hidOpenStatus()) }

func hidList() []HIDIface {
	n := int(C.hidCount())
	out := []HIDIface{}
	for i := 0; i < n; i++ {
		var vid, pid, page, usage, in, outS, feat C.int
		var name [256]C.char
		if C.hidInfo(C.int(i), &vid, &pid, &page, &usage, &in, &outS, &feat, &name[0], 256) == 0 {
			continue
		}
		out = append(out, HIDIface{i, C.GoString(&name[0]), int(vid), int(pid), int(page), int(usage), int(in), int(outS), int(feat)})
	}
	return out
}

func hidReports(since int64, max int) ([]HIDReport, int64) {
	head := int64(C.hidHead())
	if since < head-1024 {
		since = head - 1024
	}
	if since < 0 {
		since = 0
	}
	if head-since > int64(max) {
		since = head - int64(max)
	}
	out := []HIDReport{}
	var buf [64]C.uint8_t
	for s := since; s < head; s++ {
		var iface, id C.int
		n := int(C.hidGet(C.long(s), &iface, &id, &buf[0]))
		if n < 0 {
			continue
		}
		b := C.GoBytes(unsafe.Pointer(&buf[0]), C.int(n))
		out = append(out, HIDReport{s, int(iface), int(id), fmt.Sprintf("% x", b)})
	}
	return out, head
}

func hidSend(iface, kind, id int, data []byte) error {
	if len(data) == 0 {
		return fmt.Errorf("no bytes to send")
	}
	r := C.hidSend(C.int(iface), C.int(kind), C.int(id), (*C.uint8_t)(unsafe.Pointer(&data[0])), C.int(len(data)))
	if r != 0 {
		return fmt.Errorf("send failed (IOReturn 0x%x)", uint32(r))
	}
	return nil
}

func hidGetFeature(iface, id int) ([]byte, error) {
	var buf [1024]C.uint8_t
	n := int(C.hidGetFeature(C.int(iface), C.int(id), &buf[0], 1024))
	if n < 0 {
		return nil, fmt.Errorf("feature report %d not readable", id)
	}
	return C.GoBytes(unsafe.Pointer(&buf[0]), C.int(n)), nil
}
