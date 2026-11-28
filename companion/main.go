package main

import (
	"bytes"
	"context"
	"encoding/binary"
	"flag"
	"fmt"
	"log"
	"net"
	"os"
	"os/signal"
	"strconv"
	"sync"
	"time"
)

const prefix = "/avatar/parameters/ZakoPiano/"

type voice struct {
	note, bank int
	age        uint64
	expires    time.Time
}

type piano struct {
	sync.Mutex
	send      func([]byte)
	enabled   bool
	held      [21]uint64
	voices    [4]voice
	sequence  uint64
	hands     [2]int
	epoch     uint64
	state     chan struct{}
	hideUntil time.Time
	lastOSC   time.Time
	capturing bool
	lastError string
	oscStatus string
	midi      *midiPlayback
	midiError string
}

func oscString(buf *bytes.Buffer, value string) {
	buf.WriteString(value)
	padding := 4 - len(value)%4
	buf.Write(make([]byte, padding))
}

func message(address string, value any) []byte {
	var buf bytes.Buffer
	oscString(&buf, address)
	switch v := value.(type) {
	case bool:
		if v {
			oscString(&buf, ",T")
		} else {
			oscString(&buf, ",F")
		}
	case int:
		oscString(&buf, ",i")
		_ = binary.Write(&buf, binary.BigEndian, int32(v))
	}
	return buf.Bytes()
}

func readString(data []byte) (string, []byte, bool) {
	zero := bytes.IndexByte(data, 0)
	if zero < 0 {
		return "", nil, false
	}
	next := (zero + 4) &^ 3
	if next > len(data) {
		return "", nil, false
	}
	return string(data[:zero]), data[next:], true
}

func (p *piano) parameter(name string, value any) {
	p.send(message(prefix+name, value))
}

func indexed(name string, n int) string { return name + strconv.Itoa(n+1) }

func (p *piano) clear() {
	for n, age := range p.held {
		if age != 0 {
			p.parameter(indexed("Key", n), false)
		}
	}
	p.held = [21]uint64{}
	for h, note := range p.hands {
		if note != 0 {
			p.parameter(indexed("Hand", h), 0)
		}
	}
	p.hands = [2]int{}
}

func (p *piano) silence() {
	p.clear()
	for i, v := range p.voices {
		if v.age != 0 {
			p.parameter(indexed("Voice", i), 0)
		}
	}
	p.voices = [4]voice{}
}

func (p *piano) setEnabled(enabled bool, send bool) {
	if !enabled {
		if p.midi != nil && (p.midi.begun || send) {
			p.stopMIDI()
		}
		p.silence()
	}
	if p.enabled != enabled {
		p.enabled = enabled
		p.epoch++
		p.capturing = false
		if enabled {
			p.lastError = ""
			log.Print("已收到 VRChat 开琴状态")
		} else {
			log.Print("VRChat 钢琴已退出演奏状态")
		}
		p.notify()
	}
	if !enabled && send {
		p.hideUntil = time.Now().Add(2 * time.Second)
	}
	if send {
		p.parameter("Enabled", enabled)
	}
	if enabled {
		p.beginMIDI()
	}
}

func selectVoice(voices [4]voice, held [21]uint64) int {
	best := 0
	for i, current := range voices {
		if current.age == 0 {
			return i
		}
		chosen := voices[best]
		currentReleased := held[current.note] == 0
		chosenReleased := held[chosen.note] == 0
		if (currentReleased && !chosenReleased) ||
			(currentReleased == chosenReleased && current.age < chosen.age) {
			best = i
		}
	}
	return best
}

func (p *piano) key(note int, down bool) {
	if (p.held[note] != 0) == down {
		return
	}
	p.parameter(indexed("Key", note), down)
	if down {
		p.strike(note)
	} else {
		p.held[note] = 0
	}

	hand, start, end := 0, 0, 10
	if note >= 10 {
		hand, start, end = 1, 10, 21
	}
	var newest uint64
	handNote := 0
	for n := start; n < end; n++ {
		if p.held[n] > newest {
			newest, handNote = p.held[n], n+1
		}
	}
	if p.hands[hand] != handNote {
		p.hands[hand] = handNote
		p.parameter(indexed("Hand", hand), handNote)
	}
}

func (p *piano) strike(note int) {
	p.sequence++
	p.held[note] = p.sequence
	i := selectVoice(p.voices, p.held)
	bank := 1 - p.voices[i].bank
	p.voices[i] = voice{note, bank, p.sequence, time.Now().Add(2300 * time.Millisecond)}
	p.parameter(indexed("Voice", i), note+1+21*bank)
}

func (p *piano) expireVoices(now time.Time) {
	for i, voice := range p.voices {
		if voice.age != 0 && !now.Before(voice.expires) {
			p.voices[i].age = 0
			p.parameter(indexed("Voice", i), 0)
		}
	}
}

func (p *piano) receive(packet []byte, depth int) {
	if depth > 8 {
		return
	}
	addr, data, ok := readString(packet)
	if !ok {
		return
	}
	if addr == "#bundle" && len(data) >= 8 {
		for data = data[8:]; len(data) >= 4; {
			size := int(binary.BigEndian.Uint32(data[:4]))
			data = data[4:]
			if size <= 0 || size > len(data) {
				return
			}
			p.receive(data[:size], depth+1)
			data = data[size:]
		}
		return
	}
	kind, args, ok := readString(data)
	if !ok {
		return
	}
	switch addr {
	case "/avatar/change":
		if kind == ",s" {
			p.lastOSC = time.Now()
			p.stopMIDI()
			p.setEnabled(false, false)
			p.setOSCStatus("VRChat 已连接 · 等待当前 Avatar 的钢琴参数")
		}
	case prefix + "Enabled":
		switch {
		case kind == ",T":
			p.remoteEnabled(true)
		case kind == ",F":
			p.remoteEnabled(false)
		case kind == ",i" && len(args) >= 4:
			p.remoteEnabled(binary.BigEndian.Uint32(args) != 0)
		}
	}
}

func (p *piano) notify() {
	select {
	case p.state <- struct{}{}:
	default:
	}
}

func (p *piano) setOSCStatus(status string) {
	if p.oscStatus != status {
		p.oscStatus = status
		log.Print(status)
		p.notify()
	}
}

func (p *piano) remoteEnabled(enabled bool) {
	if enabled && time.Until(p.hideUntil) > 1850*time.Millisecond {
		return
	}
	p.lastOSC = time.Now()
	p.setOSCStatus("VRChat 已连接 · 等待轮盘开琴")
	if !enabled {
		p.hideUntil = time.Time{}
	}
	p.setEnabled(enabled, false)
}

func main() {
	targetName := flag.String("target", "127.0.0.1:9000", "VRChat OSC input address")
	listenName := flag.String("listen", "127.0.0.1:9001", "Local address for VRChat OSC output")
	queryURL := flag.String("oscquery", "", "VRChat OSCQuery base URL (autodiscovered on this computer by default)")
	flag.Parse()

	target, err := net.ResolveUDPAddr("udp", *targetName)
	if err != nil {
		log.Fatal(err)
	}
	listen, err := net.ResolveUDPAddr("udp", *listenName)
	if err != nil {
		log.Fatal(err)
	}
	output, err := net.ListenUDP("udp", listen)
	if err != nil {
		log.Fatalf("OSC receive port: %v", err)
	}
	defer output.Close()

	p := &piano{state: make(chan struct{}, 1), send: func(packet []byte) {
		if _, err := output.WriteToUDP(packet, target); err != nil {
			log.Printf("OSC send: %v", err)
		}
	}}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt)
	defer stop()
	go func() {
		packet := make([]byte, 65536)
		for {
			size, sender, err := output.ReadFromUDP(packet)
			if err != nil {
				return
			}
			if sameHost(sender.IP, target.IP) {
				p.Lock()
				p.receive(packet[:size], 0)
				p.Unlock()
			}
		}
	}()
	go watchOSCQuery(ctx, p, target, *queryURL)
	captureDone := make(chan struct{})
	go func() {
		defer close(captureDone)
		superviseKeyboard(ctx, p)
	}()
	go func() {
		ticker := time.NewTicker(250 * time.Millisecond)
		defer ticker.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case now := <-ticker.C:
				p.Lock()
				p.expireVoices(now)
				p.Unlock()
			}
		}
	}()

	fmt.Printf("ZakoPiano · OSC 输入 %s · 监听 %s\n", target, output.LocalAddr())
	runTray(ctx, p, stop)
	p.Lock()
	if p.enabled {
		p.setEnabled(false, true)
	} else {
		p.stopMIDI()
	}
	p.Unlock()
	stop()
	<-captureDone
}

func sameHost(a, b net.IP) bool {
	return a.Equal(b) || (a.IsLoopback() && b.IsLoopback())
}
