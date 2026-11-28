package main

import (
	"bytes"
	"context"
	"encoding/binary"
	"testing"
	"time"
)

func TestReadMIDIUsesTempoAndFoldsOctaves(t *testing.T) {
	track := []byte{
		0, 0xff, 0x51, 3, 0x07, 0xa1, 0x20, // 120 BPM
		0, 0x90, 36, 96, // C2 -> C3
		0, 0x99, 38, 95, // General MIDI percussion
		0x83, 0x60, 0x80, 36, 0, // 480 ticks later
		0, 0xff, 0x51, 3, 0x0f, 0x42, 0x40, // 60 BPM
		0, 0x90, 85, 100, // C#6 -> C5
		0x83, 0x60, 0x90, 85, 0, // Note On with velocity zero acts as Note Off
		0, 0xff, 0x2f, 0,
	}
	header := []byte{'M', 'T', 'h', 'd', 0, 0, 0, 6, 0, 0, 0, 1, 0x01, 0xe0,
		'M', 'T', 'r', 'k', 0, 0, 0, 0}
	binary.BigEndian.PutUint32(header[18:], uint32(len(track)))
	events, err := readMIDI(bytes.NewReader(append(header, track...)))
	if err != nil {
		t.Fatal(err)
	}
	want := []midiEvent{{0, 0, true}, {500 * time.Millisecond, 0, false},
		{500 * time.Millisecond, 14, true}, {1500 * time.Millisecond, 14, false}}
	if len(events) != len(want) {
		t.Fatalf("got %v", events)
	}
	for i := range want {
		if events[i] != want[i] {
			t.Fatalf("event %d: got %+v; want %+v", i, events[i], want[i])
		}
	}
}

func TestMIDIChordKeepsBassMelodyAndFourVoices(t *testing.T) {
	notes := []midiNote{
		{0, time.Second, 0, 10}, {0, time.Second, 1, 90},
		{0, time.Second, 2, 80}, {0, time.Second, 3, 70},
		{0, time.Second, 4, 50}, {0, time.Second, 20, 10},
		{0, 2 * time.Second, 0, 11},
	}
	events := scheduleMIDI(notes)
	if len(events) != 8 {
		t.Fatalf("four different pitches expected, got %v", events)
	}
	found := make(map[int]bool)
	for _, event := range events {
		if event.down {
			found[event.key] = true
		}
	}
	for _, key := range []int{0, 1, 2, 20} {
		if !found[key] {
			t.Fatalf("missing pitch %d: %v", key, events)
		}
	}
	if events[len(events)-1] != (midiEvent{2 * time.Second, 0, false}) {
		t.Fatal("folded duplicates should retain the longest note")
	}
}

func TestMIDIWaitsForVRChatAndStopsActiveNotes(t *testing.T) {
	packets := make(chan []byte, 32)
	p := &piano{send: func(packet []byte) { packets <- packet }}
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	receive := func() []byte {
		t.Helper()
		select {
		case packet := <-packets:
			return packet
		case <-time.After(time.Second):
			t.Fatal("timed out waiting for OSC packet")
			return nil
		}
	}
	p.Lock()
	p.startMIDI(ctx, []midiEvent{{0, 0, true}, {time.Hour, 0, false}})
	p.Unlock()
	if !bytes.Equal(receive(), message(prefix+"Enabled", true)) {
		t.Fatal("player did not request opening the piano")
	}
	select {
	case packet := <-packets:
		t.Fatalf("played a note before VRChat confirmed the piano: %v", packet)
	default:
	}
	p.Lock()
	p.remoteEnabled(true)
	p.Unlock()
	if !bytes.Equal(receive(), message(prefix+"Key1", true)) {
		t.Fatal("first MIDI key was not triggered after opening")
	}
	p.Lock()
	p.stopMIDI()
	stopped := p.midi == nil && p.enabled && p.held[0] == 0 && p.voices[0].age == 0
	p.Unlock()
	if !stopped {
		t.Fatal("stop should clear the keyboard and voices and allow manual playing")
	}
}
