package main

import (
	"encoding/binary"
	"slices"
	"testing"
)

func TestPerformanceLifecycle(t *testing.T) {
	var values []string
	p := piano{send: func(data []byte) {
		address, _, ok := readString(data)
		if !ok {
			t.Fatal("invalid encoded OSC address")
		}
		values = append(values, address)
	}}
	p.receive(message(prefix+"Enabled", true), 0)
	p.handle(command{Action: "key", Client: "first", Note: 7, Down: true})
	p.handle(command{Action: "key", Client: "first", Note: 9, Down: true})
	p.handle(command{Action: "key", Client: "other", Note: 10, Down: true})
	p.handle(command{Action: "key", Client: "first", Note: 9, Down: false})
	if p.held[10] != 0 || p.hands[0] != 8 || len(values) != 8 {
		t.Fatalf("incorrect held keys or hand target: %v, %v, %v", p.held, p.hands, values)
	}
	p.handle(command{Action: "close", Client: "first"})
	if p.enabled || p.held[7] != 0 || p.hands[0] != 0 || p.voices[0].age != 0 ||
		!slices.Contains(values, prefix+"Enabled") {
		t.Fatal("Esc did not reset the performance")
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
