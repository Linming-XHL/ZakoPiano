package main

import (
	"bytes"
	"encoding/binary"
	"slices"
	"testing"
)

func TestPerformanceLifecycle(t *testing.T) {
	var packets [][]byte
	p := piano{send: func(data []byte) { packets = append(packets, data) }}
	idle := keyCapture{piano: &p, blocked: make(map[physicalKey]struct{})}
	if idle.handle(0, 7, true, false) {
		t.Fatal("idle companion consumed a key")
	}
	p.receive(message(prefix+"Enabled", true), 0)
	active := keyCapture{piano: &p, epoch: p.epoch, blocked: make(map[physicalKey]struct{})}
	if active.handle(0, -1, true, false) || !active.handle(0, 7, true, false) ||
		!active.handle(0, 9, true, false) || !active.handle(0, 9, false, false) {
		t.Fatal("incorrect key filter")
	}
	if p.hands[0] != 8 || len(packets) != 8 {
		t.Fatalf("incorrect hand target or OSC traffic: %v, %d", p.hands, len(packets))
	}
	if !active.handle(0, escape, true, false) || p.enabled || p.held[7] != 0 ||
		p.hands[0] != 0 || p.voices[0].age != 0 ||
		!bytes.Equal(packets[len(packets)-1], message(prefix+"Enabled", false)) {
		t.Fatal("Esc did not clear the performance and close the Avatar piano")
	}
	if active.handle(0, 10, true, false) || !active.handle(0, escape, true, true) ||
		!active.handle(0, escape, false, false) || !active.handle(0, 7, false, false) ||
		active.running() {
		t.Fatal("new keys must pass, and previously consumed keys must drain once")
	}
	p.receive(message(prefix+"Enabled", false), 0)
	p.receive(message(prefix+"Enabled", true), 0)
	if !p.enabled || active.handle(0, 10, true, false) {
		t.Fatal("a new round must invalidate the old capture")
	}
}

func TestMultipleKeyboards(t *testing.T) {
	p := piano{enabled: true, send: func([]byte) {}}
	c := keyCapture{piano: &p, blocked: make(map[physicalKey]struct{})}
	c.handle(0, 3, true, false)
	c.handle(1, 3, true, false)
	c.detached(0)
	if p.held[3] == 0 {
		t.Fatal("the other keyboard still holds the note")
	}
	c.handle(1, 3, false, false)
	if p.held[3] != 0 {
		t.Fatal("release did not clear the note")
	}
}

func TestSameNoteRetriggersAndVoiceStealing(t *testing.T) {
	var voiceValues []uint32
	p := piano{enabled: true, send: func(packet []byte) {
		address, data, _ := readString(packet)
		if address == prefix+"Voice1" {
			_, args, _ := readString(data)
			voiceValues = append(voiceValues, binary.BigEndian.Uint32(args))
		}
	}}
	for _, n := range []int{0, 3, 6, 9} {
		p.key(n, true)
	}
	p.key(0, false)
	p.key(0, true)
	if !slices.Equal(voiceValues, []uint32{22, 1}) {
		t.Fatalf("same pitch must use a different OSC trigger value: %v", voiceValues)
	}
	p.key(9, false)
	if got := selectVoice(p.voices, p.held); got != 3 {
		t.Fatalf("expected released note slot to be reused, got %d", got)
	}
}
