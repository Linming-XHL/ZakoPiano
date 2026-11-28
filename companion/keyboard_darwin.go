package main

/*
#cgo LDFLAGS: -framework ApplicationServices -framework CoreFoundation
#include <ApplicationServices/ApplicationServices.h>

extern int zakoKey(unsigned int code, int down, int repeat);

static CGEventRef zakoCallback(CGEventTapProxy proxy, CGEventType type, CGEventRef event, void *context) {
	if (type != kCGEventKeyDown && type != kCGEventKeyUp)
		return event;
	unsigned int code = (unsigned int)CGEventGetIntegerValueField(event, kCGKeyboardEventKeycode);
	int repeat = (int)CGEventGetIntegerValueField(event, kCGKeyboardEventAutorepeat);
	return zakoKey(code, type == kCGEventKeyDown, repeat) ? NULL : event;
}

static int zakoHasPermission(void) {
	return CGPreflightListenEventAccess() && AXIsProcessTrusted();
}
static void zakoEnable(CFMachPortRef tap) { CGEventTapEnable(tap, true); }
static int zakoEnabled(CFMachPortRef tap) { return CGEventTapIsEnabled(tap); }

static CFMachPortRef zakoTap(void) {
	return CGEventTapCreate(kCGSessionEventTap, kCGHeadInsertEventTap, kCGEventTapOptionDefault,
		CGEventMaskBit(kCGEventKeyDown) | CGEventMaskBit(kCGEventKeyUp), zakoCallback, NULL);
}
*/
import "C"

import (
	"context"
	"errors"
	"runtime"
)

var macKeys = map[uint32]int{
	6: 0, 7: 1, 8: 2, 9: 3, 11: 4, 45: 5, 46: 6,
	0: 7, 1: 8, 2: 9, 3: 10, 5: 11, 4: 12, 38: 13,
	12: 14, 13: 15, 14: 16, 15: 17, 17: 18, 16: 19, 32: 20,
	53: escape,
}

var macCapture *keyCapture // Only touched by the event tap thread.

//export zakoKey
func zakoKey(code C.uint, down, repeat C.int) C.int {
	if note, ok := macKeys[uint32(code)]; ok && macCapture.handle(0, note, down != 0, repeat != 0) {
		return 1
	}
	return 0
}

func runKeyboard(ctx context.Context, capture *keyCapture) error {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	if C.zakoHasPermission() == 0 {
		return errors.New("在 macOS 隐私与安全性中允许输入监控和辅助功能，然后重新开琴")
	}
	macCapture = capture
	defer func() { macCapture = nil }()
	tap := C.zakoTap()
	if tap == 0 {
		return errors.New("macOS Core Graphics event tap unavailable")
	}
	defer C.CFRelease(C.CFTypeRef(tap))
	source := C.CFMachPortCreateRunLoopSource(0, tap, 0)
	if source == 0 {
		return errors.New("could not create macOS keyboard run-loop source")
	}
	defer C.CFRelease(C.CFTypeRef(source))
	loop := C.CFRunLoopGetCurrent()
	C.CFRunLoopAddSource(loop, source, C.kCFRunLoopDefaultMode)
	defer C.CFRunLoopRemoveSource(loop, source, C.kCFRunLoopDefaultMode)
	C.zakoEnable(tap)
	capture.ready()
	for ctx.Err() == nil && capture.running() {
		C.CFRunLoopRunInMode(C.kCFRunLoopDefaultMode, 0.03, 0)
		if C.zakoEnabled(tap) == 0 {
			return errors.New("macOS disabled the keyboard event tap")
		}
	}
	return nil
}
