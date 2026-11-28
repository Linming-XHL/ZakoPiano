package main

import (
	"context"
	"fmt"
	"runtime"
	"syscall"
	"unsafe"

	"golang.org/x/sys/windows"
)

var winKeys = map[uint32]int{
	0x2c: 0, 0x2d: 1, 0x2e: 2, 0x2f: 3, 0x30: 4, 0x31: 5, 0x32: 6,
	0x1e: 7, 0x1f: 8, 0x20: 9, 0x21: 10, 0x22: 11, 0x23: 12, 0x24: 13,
	0x10: 14, 0x11: 15, 0x12: 16, 0x13: 17, 0x14: 18, 0x15: 19, 0x16: 20,
	0x01: escape,
}

type winKeyboardEvent struct {
	virtualKey, scanCode, flags, timestamp uint32
	extra                                  uintptr
}

type winMessage struct {
	window         uintptr
	message        uint32
	wParam, lParam uintptr
	time           uint32
	x, y           int32
	private        uint32
}

type windowsHook struct {
	capture  *keyCapture
	next     *windows.LazyProc
	skipHeld [escape + 1]bool
}

// Keep a single permanent callback trampoline; Windows cannot free Go callbacks.
var windowsCallback = syscall.NewCallback(dispatchWindowsKey)
var currentHook *windowsHook // Accessed only on the thread that owns the hook.

func dispatchWindowsKey(code, kind, pointer uintptr) uintptr {
	hook := currentHook
	if int32(code) >= 0 {
		event := (*winKeyboardEvent)(unsafe.Pointer(pointer))
		if note, ok := winKeys[event.scanCode]; ok && event.flags&0x11 == 0 {
			down := kind == 0x100 || kind == 0x104 // WM_KEYDOWN / WM_SYSKEYDOWN
			up := kind == 0x101 || kind == 0x105
			if hook.skipHeld[note] {
				if up {
					hook.skipHeld[note] = false
				}
			} else if (up || down) && hook.capture.handle(0, note, down, false) {
				return 1
			}
		}
	}
	result, _, _ := hook.next.Call(0, code, kind, pointer)
	return result
}

func runKeyboard(ctx context.Context, capture *keyCapture) error {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()

	user32 := windows.NewLazySystemDLL("user32.dll")
	setHook := user32.NewProc("SetWindowsHookExW")
	unhook := user32.NewProc("UnhookWindowsHookEx")
	getAsyncKeyState := user32.NewProc("GetAsyncKeyState")
	getMessage := user32.NewProc("GetMessageW")
	setTimer := user32.NewProc("SetTimer")
	killTimer := user32.NewProc("KillTimer")
	module, _, _ := windows.NewLazySystemDLL("kernel32.dll").NewProc("GetModuleHandleW").Call(0)

	hook := &windowsHook{capture: capture, next: user32.NewProc("CallNextHookEx")}
	for note, key := range "ZXCVBNMASDFGHJQWERTYU\x1b" {
		state, _, _ := getAsyncKeyState.Call(uintptr(key))
		hook.skipHeld[note] = state&0x8000 != 0
	}
	currentHook = hook
	defer func() { currentHook = nil }()
	handle, _, err := setHook.Call(13, windowsCallback, module, 0) // WH_KEYBOARD_LL
	if handle == 0 {
		return fmt.Errorf("SetWindowsHookExW: %w", err)
	}
	defer unhook.Call(handle)
	timer, _, err := setTimer.Call(0, 0, 30, 0)
	if timer == 0 {
		return fmt.Errorf("SetTimer: %w", err)
	}
	defer killTimer.Call(0, timer)
	capture.ready()
	for ctx.Err() == nil && capture.running() {
		var message winMessage
		result, _, err := getMessage.Call(uintptr(unsafe.Pointer(&message)), 0, 0, 0)
		if int32(result) == -1 {
			return fmt.Errorf("GetMessageW: %w", err)
		}
		if result == 0 {
			return nil
		}
	}
	return nil
}
