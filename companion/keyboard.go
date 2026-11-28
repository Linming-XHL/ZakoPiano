package main

import (
	"context"
	"log"
	"time"
)

const escape = 21

type keyCapture struct {
	piano   *piano
	epoch   uint64
	blocked map[physicalKey]struct{}
	counts  [escape]int
	drain   time.Time
}

type physicalKey struct {
	device int
	note   int
}

func (c *keyCapture) active() bool {
	return c.piano.enabled && c.piano.epoch == c.epoch
}

// handle returns true only for one of the 22 performance keys. Once a down event
// is consumed, its repeats and matching up are consumed during a short drain.
func (c *keyCapture) handle(device, code int, down, repeat bool) bool {
	if code < 0 || code > escape {
		return false
	}
	p := c.piano
	p.Lock()
	defer p.Unlock()
	id := physicalKey{device, code}
	if _, consumed := c.blocked[id]; consumed {
		if !down {
			delete(c.blocked, id)
			if code != escape {
				c.counts[code]--
				if c.active() && p.midi == nil && c.counts[code] == 0 {
					p.key(code, false)
				}
			}
		}
		return true
	}
	if !down || repeat || !c.active() || (p.midi != nil && code != escape) {
		return false
	}
	c.blocked[id] = struct{}{}
	if code == escape {
		p.setEnabled(false, true)
		return true
	}
	c.counts[code]++
	p.key(code, true)
	return true
}

func (c *keyCapture) detached(device int) {
	p := c.piano
	p.Lock()
	defer p.Unlock()
	for id := range c.blocked {
		if id.device != device {
			continue
		}
		delete(c.blocked, id)
		if id.note != escape {
			c.counts[id.note]--
			if c.active() && p.midi == nil && c.counts[id.note] == 0 {
				p.key(id.note, false)
			}
		}
	}
}

func (c *keyCapture) ready() {
	c.piano.Lock()
	defer c.piano.Unlock()
	if c.active() && !c.piano.capturing {
		c.piano.capturing = true
		c.piano.notify()
	}
}

func (c *keyCapture) accepting() bool {
	c.piano.Lock()
	defer c.piano.Unlock()
	return c.active()
}

func (c *keyCapture) running() bool {
	c.piano.Lock()
	defer c.piano.Unlock()
	if c.active() {
		return true
	}
	if len(c.blocked) == 0 {
		return false
	}
	if c.drain.IsZero() {
		c.drain = time.Now().Add(750 * time.Millisecond)
	}
	return time.Now().Before(c.drain)
}

func superviseKeyboard(ctx context.Context, p *piano) {
	ticker := time.NewTicker(100 * time.Millisecond)
	defer ticker.Stop()
	for {
		if ctx.Err() != nil {
			return
		}
		p.Lock()
		capture := &keyCapture{piano: p, epoch: p.epoch}
		active := capture.active()
		p.Unlock()
		if !active {
			select {
			case <-ctx.Done():
				return
			case <-ticker.C:
				continue
			}
		}
		capture.blocked = make(map[physicalKey]struct{})
		if err := runKeyboard(ctx, capture); err != nil {
			p.Lock()
			if capture.active() {
				p.lastError = err.Error()
				p.setEnabled(false, true)
				p.notify()
			}
			p.Unlock()
			log.Printf("Keyboard: %v", err)
		}
	}
}
