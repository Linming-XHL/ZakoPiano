package main

import (
	"bytes"
	"context"
	"crypto/rand"
	"crypto/subtle"
	_ "embed"
	"encoding/binary"
	"encoding/hex"
	"encoding/json"
	"flag"
	"fmt"
	"log"
	"net"
	"net/http"
	"os"
	"os/exec"
	"os/signal"
	"runtime"
	"strconv"
	"strings"
	"sync"
	"time"
)

//go:embed piano.html
var page string

const prefix = "/avatar/parameters/ZakoPiano/"

type voice struct {
	note, bank int
	age        uint64
	expires    time.Time
}

type piano struct {
	sync.Mutex
	send       func([]byte)
	enabled    bool
	held       [21]uint64
	voices     [4]voice
	sequence   uint64
	hands      [2]int
	inputOwner string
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
	p.inputOwner = ""
}

func (p *piano) setEnabled(enabled bool, send bool) {
	if !enabled {
		p.clear()
		for i, v := range p.voices {
			if v.age != 0 {
				p.parameter(indexed("Voice", i), 0)
			}
		}
		p.voices = [4]voice{}
	}
	p.enabled = enabled
	if send {
		p.parameter("Enabled", enabled)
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
		p.sequence++
		p.held[note] = p.sequence
		i := selectVoice(p.voices, p.held)
		bank := 1 - p.voices[i].bank
		p.voices[i] = voice{note, bank, p.sequence, time.Now().Add(2300 * time.Millisecond)}
		p.parameter(indexed("Voice", i), note+1+21*bank)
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
			p.setEnabled(false, false)
		}
	case prefix + "Enabled":
		switch {
		case kind == ",T":
			p.setEnabled(true, false)
		case kind == ",F":
			p.setEnabled(false, false)
		case kind == ",i" && len(args) >= 4:
			p.setEnabled(binary.BigEndian.Uint32(args) != 0, false)
		}
	}
}

type command struct {
	Action string
	Client string
	Note   int
	Down   bool
}

func (p *piano) handle(c command) bool {
	if c.Client == "" || len(c.Client) > 64 {
		return false
	}
	switch c.Action {
	case "close":
		p.setEnabled(false, true)
	case "release":
		if p.inputOwner == c.Client {
			p.clear()
		}
	case "key":
		if c.Note < 0 || c.Note >= len(p.held) {
			return false
		}
		if p.enabled && (p.inputOwner == "" || p.inputOwner == c.Client) {
			p.inputOwner = c.Client
			p.key(c.Note, c.Down)
		}
	default:
		return false
	}
	return true
}

func openBrowser(url string) {
	var cmd *exec.Cmd
	switch runtime.GOOS {
	case "windows":
		cmd = exec.Command("rundll32.exe", "url.dll,FileProtocolHandler", url)
	case "darwin":
		cmd = exec.Command("open", url)
	default:
		cmd = exec.Command("xdg-open", url)
	}
	if err := cmd.Run(); err != nil {
		log.Printf("Open the printed URL manually: %v", err)
	}
}

func main() {
	targetName := flag.String("target", "127.0.0.1:9000", "VRChat OSC input address")
	listenName := flag.String("listen", "127.0.0.1:9001", "Local address for VRChat OSC output")
	noBrowser := flag.Bool("no-browser", false, "Do not launch the default browser")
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

	p := &piano{send: func(packet []byte) {
		if _, err := output.WriteToUDP(packet, target); err != nil {
			log.Printf("OSC send: %v", err)
		}
	}}
	go func() {
		packet := make([]byte, 65536)
		for {
			size, sender, err := output.ReadFromUDP(packet)
			if err != nil {
				return
			}
			if sender.IP.Equal(target.IP) {
				p.Lock()
				p.receive(packet[:size], 0)
				p.Unlock()
			}
		}
	}()

	local, err := net.Listen("tcp4", "127.0.0.1:0")
	if err != nil {
		log.Fatal(err)
	}
	defer local.Close()
	var secret [24]byte
	if _, err := rand.Read(secret[:]); err != nil {
		log.Fatal(err)
	}
	token := hex.EncodeToString(secret[:])
	host := local.Addr().String()
	url := "http://" + host

	mux := http.NewServeMux()
	mux.HandleFunc("GET /{$}", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		w.Header().Set("Cache-Control", "no-store")
		w.Header().Set("Content-Security-Policy", "default-src 'none'; script-src 'nonce-"+token+"'; style-src 'nonce-"+token+"'; connect-src 'self'; frame-ancestors 'none'; base-uri 'none'")
		_, _ = fmt.Fprint(w, strings.ReplaceAll(page, "ZAKOPIANO_REQUEST_TOKEN", token))
	})
	mux.HandleFunc("GET /state", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		w.Header().Set("Cache-Control", "no-store")
		p.Lock()
		defer p.Unlock()
		_ = json.NewEncoder(w).Encode(struct{ Enabled bool }{p.enabled})
	})
	mux.HandleFunc("POST /event", func(w http.ResponseWriter, r *http.Request) {
		if subtle.ConstantTimeCompare([]byte(r.Header.Get("X-Zako-Token")), []byte(token)) != 1 {
			http.Error(w, "Invalid token", http.StatusForbidden)
			return
		}
		var event command
		if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 2048)).Decode(&event); err != nil {
			http.Error(w, "Invalid event", http.StatusBadRequest)
			return
		}
		p.Lock()
		defer p.Unlock()
		if !p.handle(event) {
			http.Error(w, "Invalid event", http.StatusBadRequest)
			return
		}
		w.WriteHeader(http.StatusNoContent)
	})
	server := http.Server{ReadHeaderTimeout: 3 * time.Second, ReadTimeout: 5 * time.Second,
		WriteTimeout: 5 * time.Second, Handler: http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if r.Host != host {
				http.Error(w, "Unknown host", http.StatusForbidden)
				return
			}
			mux.ServeHTTP(w, r)
		})}
	defer server.Close()

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt)
	defer stop()
	go func() {
		ticker := time.NewTicker(250 * time.Millisecond)
		defer ticker.Stop()
		for {
			select {
			case <-ctx.Done():
				p.Lock()
				p.setEnabled(false, true)
				p.Unlock()
				_ = server.Close()
				return
			case now := <-ticker.C:
				p.Lock()
				p.expireVoices(now)
				p.Unlock()
			}
		}
	}()
	fmt.Println("ZakoPiano  •  " + url)
	if !*noBrowser {
		go openBrowser(url)
	}
	if err := server.Serve(local); err != nil && err != http.ErrServerClosed {
		log.Fatal(err)
	}
}
