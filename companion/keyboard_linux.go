package main

import (
	"context"
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"time"
	"unsafe"

	"golang.org/x/sys/unix"
)

const (
	evSyn = 0
	evKey = 1
	evRel = 2
	evAbs = 3
	evMSC = 4
	evSW  = 5
	evLED = 17
	evSND = 18

	ioWrite = 1
	ioRead  = 2

	virtualKeyboard = "ZakoPiano Passthrough"
)

var linuxKeys = map[uint16]int{
	44: 0, 45: 1, 46: 2, 47: 3, 48: 4, 49: 5, 50: 6,
	30: 7, 31: 8, 32: 9, 33: 10, 34: 11, 35: 12, 36: 13,
	16: 14, 17: 15, 18: 16, 19: 17, 20: 18, 21: 19, 22: 20,
	1: escape,
}

type keyboardDevice struct {
	fd, virtual int
	path        string
	scan        []byte
	forwarded   map[uint16]bool
	readyAt     time.Time
	grabbed     bool
}

const eventSize = int(unsafe.Sizeof(unix.Timeval{})) + 8

func ioctlNumber(direction, family, operation, size uintptr) uintptr {
	return direction<<30 | size<<16 | family<<8 | operation
}

func ioctlValue(fd int, request uintptr, value int) error {
	_, _, errno := unix.Syscall(unix.SYS_IOCTL, uintptr(fd), request, uintptr(value))
	if errno != 0 {
		return errno
	}
	return nil
}

func ioctlBuffer(fd int, request uintptr, data []byte) error {
	_, _, errno := unix.Syscall(unix.SYS_IOCTL, uintptr(fd), request, uintptr(unsafe.Pointer(&data[0])))
	if errno != 0 {
		return errno
	}
	return nil
}

func bits(fd int, request, size int) ([]byte, error) {
	data := make([]byte, size)
	err := ioctlBuffer(fd, ioctlNumber(ioRead, 'E', uintptr(request), uintptr(size)), data)
	return data, err
}

func hasBit(data []byte, bit int) bool {
	return bit >= 0 && bit/8 < len(data) && data[bit/8]&(1<<uint(bit%8)) != 0
}

func inspectKeyboard(path string) (*keyboardDevice, error) {
	node := filepath.Base(path)
	sys := "/sys/class/input/" + node + "/device/"
	name, _ := os.ReadFile(sys + "name")
	if strings.HasPrefix(string(name), virtualKeyboard) {
		return nil, nil
	}
	fd, err := unix.Open(path, unix.O_RDONLY|unix.O_NONBLOCK|unix.O_CLOEXEC, 0)
	if err != nil {
		return nil, err
	}
	d := &keyboardDevice{fd: fd, virtual: -1, path: path, forwarded: make(map[uint16]bool)}
	defer func() {
		if d.virtual == -1 {
			_ = unix.Close(fd)
		}
	}()

	types, err := bits(fd, 0x20, 4) // EVIOCGBIT(0, size)
	if err != nil || !hasBit(types, evKey) || hasBit(types, evRel) || hasBit(types, evAbs) {
		return nil, err
	}
	keys, err := bits(fd, 0x20+evKey, 96)
	if err != nil {
		return nil, err
	}
	for code := range linuxKeys {
		if !hasBit(keys, int(code)) {
			return nil, nil
		}
	}

	virtual, err := unix.Open("/dev/uinput", unix.O_WRONLY|unix.O_NONBLOCK|unix.O_CLOEXEC, 0)
	if err != nil {
		return nil, fmt.Errorf("open /dev/uinput: %w", err)
	}
	d.virtual = virtual
	created := false
	defer func() {
		if !created {
			_ = unix.Close(d.virtual)
			d.virtual = -1
		}
	}()

	caps := []struct{ kind, ioctl, length int }{
		{evKey, 101, 96}, {evMSC, 104, 4}, {evSW, 109, 4}, {evLED, 105, 4}, {evSND, 106, 4},
	}
	for _, capability := range caps {
		if !hasBit(types, capability.kind) {
			continue
		}
		supported, err := bits(fd, 0x20+capability.kind, capability.length)
		if err != nil {
			return nil, err
		}
		if err := ioctlValue(virtual, ioctlNumber(ioWrite, 'U', 100, 4), capability.kind); err != nil {
			return nil, err
		}
		for code := 0; code < len(supported)*8; code++ {
			if hasBit(supported, code) {
				if err := ioctlValue(virtual, ioctlNumber(ioWrite, 'U', uintptr(capability.ioctl), 4), code); err != nil {
					return nil, err
				}
			}
		}
	}

	setup := make([]byte, 92)                  // struct uinput_setup
	binary.NativeEndian.PutUint16(setup, 0x06) // BUS_VIRTUAL
	copy(setup[8:], virtualKeyboard+" "+node)
	if err := ioctlBuffer(virtual, ioctlNumber(ioWrite, 'U', 3, uintptr(len(setup))), setup); err != nil {
		return nil, err
	}
	if err := ioctlValue(virtual, ioctlNumber(0, 'U', 1, 0), 0); err != nil {
		return nil, err
	}
	created = true
	d.readyAt = time.Now().Add(220 * time.Millisecond)
	return d, nil
}

func (d *keyboardDevice) grab() error {
	if d.grabbed || time.Now().Before(d.readyAt) {
		return nil
	}
	// Wait for keys held by the compositor to be released before transferring
	// the physical keyboard to the virtual device.
	pressed, err := bits(d.fd, 0x18, 96) // EVIOCGKEY
	if err != nil {
		return err
	}
	for _, value := range pressed {
		if value != 0 {
			return nil
		}
	}
	pending := make([]byte, eventSize*32)
	for n := 0; n < 32; n++ {
		if _, err := unix.Read(d.fd, pending); err != nil {
			if errors.Is(err, unix.EAGAIN) {
				break
			}
			return err
		}
	}
	if err := ioctlValue(d.fd, ioctlNumber(ioWrite, 'E', 0x90, 4), 1); err != nil {
		return err
	}
	d.grabbed = true
	return nil
}

func (d *keyboardDevice) close() {
	// Destroy our virtual keyboard only after the physical keyboard returns
	// to the compositor. The kernel also releases the grab on any exit.
	_ = unix.Close(d.fd)
	_ = ioctlValue(d.virtual, ioctlNumber(0, 'U', 2, 0), 0)
	_ = unix.Close(d.virtual)
}

func (d *keyboardDevice) route(capture *keyCapture, events []byte) error {
	for len(events) >= eventSize {
		ev := events[:eventSize]
		events = events[eventSize:]
		data := ev[eventSize-8:]
		kind := binary.NativeEndian.Uint16(data)
		code := binary.NativeEndian.Uint16(data[2:])
		value := binary.NativeEndian.Uint32(data[4:])

		if kind == evSyn && code == 3 { // SYN_DROPPED
			return errors.New("keyboard synchronization lost")
		}
		if kind == evMSC && code == 4 { // MSC_SCAN for the following key
			d.scan = append(d.scan[:0], ev...)
			continue
		}
		if kind == evKey {
			if note, matches := linuxKeys[code]; matches &&
				capture.handle(d.fd, note, value != 0, value == 2) {
				d.scan = d.scan[:0]
				continue
			}
			if value == 1 {
				d.forwarded[code] = true
			} else if value == 0 {
				delete(d.forwarded, code)
			}
		}
		if len(d.scan) != 0 {
			if err := forward(d.virtual, d.scan); err != nil {
				return err
			}
			d.scan = d.scan[:0]
		}
		if err := forward(d.virtual, ev); err != nil {
			return err
		}
	}
	return nil
}

func forward(fd int, raw []byte) error {
	n, err := unix.Write(fd, raw)
	if err != nil {
		return err
	}
	if n != len(raw) {
		return io.ErrShortWrite
	}
	return nil
}

func runKeyboard(ctx context.Context, capture *keyCapture) error {
	devices := make(map[string]*keyboardDevice)
	defer func() {
		for _, device := range devices {
			device.close()
		}
	}()
	var scanAt, startedDrain time.Time
	buffer := make([]byte, 64*eventSize)
	for ctx.Err() == nil {
		now := time.Now()
		active := capture.accepting()
		if active {
			startedDrain = time.Time{}
		} else {
			if startedDrain.IsZero() {
				startedDrain = now
			}
			forwarded := false
			for _, d := range devices {
				forwarded = forwarded || len(d.forwarded) != 0
			}
			if now.Sub(startedDrain) > 750*time.Millisecond || (!capture.running() && !forwarded) {
				return nil
			}
		}

		if active && now.After(scanAt) {
			scanAt = now.Add(time.Second)
			paths, _ := filepath.Glob("/dev/input/event*")
			for _, path := range paths {
				if _, exists := devices[path]; exists {
					continue
				}
				d, err := inspectKeyboard(path)
				if err == nil && d != nil {
					devices[path] = d
				}
			}
			if len(devices) == 0 {
				return errors.New("找不到可用键盘。检查 Linux udev 权限及 /dev/uinput")
			}
		}

		poll := make([]unix.PollFd, 0, len(devices))
		ordered := make([]*keyboardDevice, 0, len(devices))
		for _, d := range devices {
			if active && !d.grabbed {
				if err := d.grab(); err != nil {
					delete(devices, d.path)
					d.close()
					if len(devices) == 0 {
						return fmt.Errorf("抓取全局键盘: %w", err)
					}
					continue
				}
			}
			if d.grabbed {
				capture.ready()
				poll = append(poll, unix.PollFd{Fd: int32(d.fd), Events: unix.POLLIN})
				ordered = append(ordered, d)
			}
		}
		if _, err := unix.Poll(poll, 30); err != nil && !errors.Is(err, unix.EINTR) {
			return err
		}
		for i, descriptor := range poll {
			if descriptor.Revents == 0 {
				continue
			}
			d := ordered[i]
			n, err := unix.Read(d.fd, buffer)
			if errors.Is(err, unix.EAGAIN) {
				continue
			}
			if descriptor.Revents&(unix.POLLERR|unix.POLLHUP|unix.POLLNVAL) != 0 || err != nil || n <= 0 {
				capture.detached(d.fd)
				delete(devices, d.path)
				d.close()
				continue
			}
			if err := d.route(capture, buffer[:n]); err != nil {
				return err
			}
		}
		if active && len(devices) == 0 {
			return errors.New("键盘设备已断开")
		}
	}
	return nil
}
