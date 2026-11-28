package main

import (
	"context"
	"log"
	"time"
)

type midiPlayback struct {
	ready  chan struct{}
	cancel context.CancelFunc
	begun  bool
}

// MIDI and manual playing use the same OSC voices. These methods are called
// with the piano lock held, except the worker, which takes it per event group.
func (p *piano) startMIDI(parent context.Context, events []midiEvent) {
	if p.midi != nil || len(events) == 0 {
		return
	}
	ctx, cancel := context.WithCancel(parent)
	play := &midiPlayback{ready: make(chan struct{}), cancel: cancel}
	p.midi = play
	p.midiError = ""
	if p.enabled {
		p.beginMIDI()
	} else {
		p.hideUntil = time.Time{}
		p.parameter("Enabled", true)
	}
	p.notify()
	go p.playMIDI(ctx, play, events)
}

func (p *piano) beginMIDI() {
	if p.midi != nil && !p.midi.begun {
		p.midi.begun = true
		p.silence()
		close(p.midi.ready)
	}
}

func (p *piano) stopMIDI() {
	if p.midi == nil {
		return
	}
	pending := !p.midi.begun
	p.midi.cancel()
	p.midi = nil
	if pending {
		p.hideUntil = time.Now().Add(2 * time.Second)
		p.parameter("Enabled", false)
	} else {
		p.silence()
	}
	p.notify()
}

func (p *piano) playMIDI(ctx context.Context, playback *midiPlayback, events []midiEvent) {
	timeout := time.NewTimer(4 * time.Second)
	defer timeout.Stop()
	select {
	case <-ctx.Done():
		return
	case <-playback.ready:
	case <-timeout.C:
		p.Lock()
		defer p.Unlock()
		if p.midi == playback {
			p.stopMIDI()
			p.midiError = "VRChat 未确认开琴。请在轮盘开启 ZakoPiano 后重试。"
			log.Print(p.midiError)
		}
		return
	}

	clock := time.NewTimer(time.Hour)
	clock.Stop()
	defer clock.Stop()
	start := time.Now()
	var held [21]int
	for index := 0; index < len(events); {
		at := events[index].at
		clock.Reset(time.Until(start.Add(at)))
		select {
		case <-ctx.Done():
			return
		case <-clock.C:
		}
		p.Lock()
		if p.midi != playback || !p.enabled || ctx.Err() != nil {
			p.Unlock()
			return
		}
		for index < len(events) && events[index].at == at {
			event := events[index]
			note := event.key
			if event.down {
				if held[note] == 0 {
					p.key(note, true)
				} else {
					p.strike(note)
				}
				held[note]++
			} else if held[note] > 0 {
				held[note]--
				if held[note] == 0 {
					p.key(note, false)
				}
			}
			index++
		}
		p.Unlock()
	}
	p.Lock()
	defer p.Unlock()
	if p.midi == playback {
		p.midi = nil
		playback.cancel()
		p.notify()
	}
}
