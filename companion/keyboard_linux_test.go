package main

import (
	"encoding/binary"
	"io"
	"os"
	"testing"
)

func TestEvdevRelayPreservesOtherKeys(t *testing.T) {
	reader, writer, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	defer reader.Close()
	defer writer.Close()
	makeEvent := func(kind, code uint16, value uint32) []byte {
		buffer := make([]byte, eventSize)
		data := buffer[eventSize-8:]
		binary.NativeEndian.PutUint16(data, kind)
		binary.NativeEndian.PutUint16(data[2:], code)
		binary.NativeEndian.PutUint32(data[4:], value)
		return buffer
	}
	device := keyboardDevice{fd: 17, virtual: int(writer.Fd()), forwarded: make(map[uint16]bool)}
	p := piano{enabled: true, send: func([]byte) {}}
	capture := keyCapture{piano: &p, blocked: make(map[physicalKey]struct{})}
	var raw []byte
	raw = append(raw, makeEvent(evMSC, 4, 44)...)
	raw = append(raw, makeEvent(evKey, 44, 1)...) // Z, consumed
	raw = append(raw, makeEvent(evMSC, 4, 57)...)
	raw = append(raw, makeEvent(evKey, 57, 1)...) // Space, passed
	raw = append(raw, makeEvent(evSyn, 0, 0)...)
	if err := device.route(&capture, raw); err != nil {
		t.Fatal(err)
	}
	writer.Close()
	passed, err := io.ReadAll(reader)
	if err != nil {
		t.Fatal(err)
	}
	if len(passed) != 3*eventSize ||
		binary.NativeEndian.Uint16(passed[2*eventSize-6:]) != 57 ||
		p.held[0] == 0 || !device.forwarded[57] {
		t.Fatalf("incorrect pass-through: %d bytes, held %v", len(passed), p.held)
	}
}
