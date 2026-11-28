package main

import (
	"cmp"
	"errors"
	"fmt"
	"io"
	"os"
	"slices"
	"time"

	"gitlab.com/gomidi/midi/v2/smf"
)

const maxMIDIFile = 16 << 20

type midiNote struct {
	on, off  time.Duration
	key      int
	velocity uint8
}

type midiEvent struct {
	at   time.Duration
	key  int
	down bool
}

func loadMIDI(path string) ([]midiEvent, error) {
	file, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer file.Close()
	info, err := file.Stat()
	if err != nil {
		return nil, err
	}
	if !info.Mode().IsRegular() || info.Size() > maxMIDIFile {
		return nil, errors.New("请选择不超过 16 MiB 的本地 MIDI 文件")
	}
	return readMIDI(io.LimitReader(file, maxMIDIFile+1))
}

func readMIDI(input io.Reader) ([]midiEvent, error) {
	score, err := smf.ReadFrom(input)
	if err != nil {
		return nil, fmt.Errorf("无法读取 MIDI: %w", err)
	}
	if score == nil {
		return nil, errors.New("MIDI 文件没有可读取的轨道")
	}
	ticks, metric := score.TimeFormat.(smf.MetricTicks)
	if score.Format() > 1 || !metric || ticks == 0 {
		return nil, errors.New("需要使用标准节拍的 0 型或 1 型 MIDI 文件")
	}

	var notes []midiNote
	const maxDuration = 24 * time.Hour
	const minHold = 36 * time.Millisecond
	for _, track := range score.Tracks {
		var at int64
		var trackEnd time.Duration
		pending := make(map[[2]uint8][]int)
		for _, event := range track {
			at += int64(event.Delta)
			// gomidi converts a tick count to uint32 when applying the tempo map.
			if at > 1<<32-1 {
				return nil, errors.New("MIDI 时间范围过大")
			}
			us := score.TimeAt(at)
			if us < 0 || us >= maxDuration.Microseconds() {
				return nil, errors.New("MIDI 时间范围过大")
			}
			when := time.Duration(us) * time.Microsecond
			trackEnd = when
			var ch, pitch, velocity uint8
			message := event.Message
			if message.GetNoteStart(&ch, &pitch, &velocity) && ch != 9 {
				id := [2]uint8{ch, pitch}
				pending[id] = append(pending[id], len(notes))
				notes = append(notes, midiNote{when, when + minHold, foldMIDI(pitch), velocity})
			} else if message.GetNoteEnd(&ch, &pitch) {
				id := [2]uint8{ch, pitch}
				queue := pending[id]
				if len(queue) != 0 {
					note := &notes[queue[0]]
					note.off = max(note.on+minHold, when)
					pending[id] = queue[1:]
				}
			}
		}
		for _, indices := range pending {
			for _, index := range indices {
				notes[index].off = max(notes[index].off, trackEnd)
			}
		}
	}
	if len(notes) == 0 {
		return nil, errors.New("MIDI 文件里没有可播放的旋律音符")
	}
	return scheduleMIDI(notes), nil
}

func foldMIDI(pitch uint8) int {
	note := int(pitch)
	for note < 48 {
		note += 12
	}
	for note > 83 {
		note -= 12
	}
	// The 21-key avatar has only natural notes. Pick the lower white key on a tie.
	white := [12]int{0, 0, 1, 1, 2, 3, 3, 4, 4, 5, 5, 6}
	return (note-48)/12*7 + white[note%12]
}

func scheduleMIDI(notes []midiNote) []midiEvent {
	slices.SortStableFunc(notes, func(a, b midiNote) int {
		if a.on != b.on {
			return cmp.Compare(a.on, b.on)
		}
		return a.key - b.key
	})
	events := make([]midiEvent, 0, len(notes)*2)
	for start := 0; start < len(notes); {
		end := start + 1
		for end < len(notes) && notes[end].on == notes[start].on {
			end++
		}
		chord := make([]midiNote, 0, min(21, end-start))
		for _, note := range notes[start:end] {
			if last := len(chord) - 1; last >= 0 && chord[last].key == note.key {
				chord[last].off = max(chord[last].off, note.off)
				chord[last].velocity = max(chord[last].velocity, note.velocity)
			} else {
				chord = append(chord, note)
			}
		}
		if len(chord) > 4 {
			// Keep bass and melody, then prioritize the loudest inner voices.
			high := chord[len(chord)-1]
			slices.SortStableFunc(chord[1:len(chord)-1], func(a, b midiNote) int {
				return int(b.velocity) - int(a.velocity)
			})
			chord[3] = high
			chord = chord[:4]
		}
		for _, note := range chord {
			events = append(events, midiEvent{note.on, note.key, true}, midiEvent{note.off, note.key, false})
		}
		start = end
	}
	slices.SortStableFunc(events, func(a, b midiEvent) int {
		if a.at != b.at {
			return cmp.Compare(a.at, b.at)
		}
		if a.down != b.down {
			if a.down {
				return 1
			}
			return -1
		}
		return 0
	})
	return events
}
