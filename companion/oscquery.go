package main

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"log"
	"net"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/hashicorp/mdns"
)

var errPianoParameterMissing = errors.New("current VRChat Avatar does not expose ZakoPiano/Enabled")
var errPianoValueMissing = errors.New("OSCQuery parameter value unavailable")

func localOSCQueryURL(target *net.UDPAddr, port int) string {
	return "http://" + net.JoinHostPort(target.IP.String(), strconv.Itoa(port))
}

func discoverOSCQuery(target *net.UDPAddr, rejected string) string {
	if !target.IP.IsLoopback() {
		return "" // LAN users can explicitly supply the OSCQuery address.
	}
	if port := oscQueryLogPort(vrchatLogDirs()); port != 0 {
		if base := localOSCQueryURL(target, port); base != rejected {
			return base
		}
	}
	entries := make(chan *mdns.ServiceEntry, 16)
	params := mdns.DefaultParams("_oscjson._tcp")
	params.Timeout = 700 * time.Millisecond
	params.Entries = entries
	params.Logger = log.New(io.Discard, "", 0)
	go func() {
		_ = mdns.Query(params)
		close(entries)
	}()
	found := ""
	for entry := range entries {
		if strings.HasPrefix(strings.ToLower(entry.Name), "vrchat-client-") &&
			entry.Port > 0 && entry.Port <= 65535 {
			if base := localOSCQueryURL(target, entry.Port); base != rejected {
				found = base
			}
		}
	}
	return found
}

func queryEnabled(ctx context.Context, httpClient *http.Client, base string) (bool, error) {
	url := strings.TrimRight(base, "/") + prefix + "Enabled"
	request, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return false, err
	}
	response, err := httpClient.Do(request)
	if err != nil {
		return false, err
	}
	defer response.Body.Close()
	if response.StatusCode == http.StatusNotFound {
		return false, errPianoParameterMissing
	}
	if response.StatusCode != http.StatusOK {
		return false, errors.New("OSCQuery endpoint did not return a parameter")
	}
	var node struct {
		Value []json.RawMessage `json:"VALUE"`
	}
	if err := json.NewDecoder(io.LimitReader(response.Body, 32768)).Decode(&node); err != nil {
		return false, err
	}
	if len(node.Value) != 1 {
		return false, errPianoValueMissing
	}
	switch string(node.Value[0]) {
	case "true", "1", "1.0":
		return true, nil
	case "false", "0", "0.0":
		return false, nil
	default:
		return false, errors.New("OSCQuery parameter is not a Boolean")
	}
}

func watchOSCQuery(ctx context.Context, p *piano, target *net.UDPAddr, configured string) {
	client := &http.Client{
		Timeout:       850 * time.Millisecond,
		Transport:     &http.Transport{},
		CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
	}
	base := configured
	rejected := ""
	var nextDiscovery time.Time
	ticker := time.NewTicker(2500 * time.Millisecond)
	defer ticker.Stop()
	failures := 0
	queried := false
	for {
		if base == "" && time.Now().After(nextDiscovery) {
			base = discoverOSCQuery(target, rejected)
			if base == "" {
				rejected = "" // Try the log again after the next announcement.
				nextDiscovery = time.Now().Add(5 * time.Second)
			}
		}
		if base != "" {
			p.Lock()
			epoch := p.epoch
			p.Unlock()
			enabled, err := queryEnabled(ctx, client, base)
			p.Lock()
			recentOSC := time.Since(p.lastOSC) <= 1500*time.Millisecond
			if epoch != p.epoch || recentOSC {
				p.Unlock()
				select {
				case <-ctx.Done():
					return
				case <-ticker.C:
					continue
				}
			}
			switch {
			case err == nil, errors.Is(err, errPianoParameterMissing), errors.Is(err, errPianoValueMissing):
				failures, queried = 0, true
				switch {
				case errors.Is(err, errPianoParameterMissing):
					p.setOSCStatus("VRChat 已连接 · 当前 Avatar 无钢琴参数")
					p.setEnabled(false, false)
				case errors.Is(err, errPianoValueMissing):
					p.setOSCStatus("VRChat 已连接 · 等待轮盘开琴")
				default:
					p.setOSCStatus("VRChat 已连接 · 等待轮盘开琴")
					if !enabled || time.Now().After(p.hideUntil) {
						p.setEnabled(enabled, false)
					}
				}
			case queried:
				failures++
				if failures >= 3 {
					p.setEnabled(false, false)
					p.setOSCStatus("OSCQuery 已断开 · 等待 VRChat OSC")
					rejected, base, queried = base, configured, false
				}
			default:
				if configured != "" {
					p.setOSCStatus("OSCQuery 暂不可达 · 等待 VRChat OSC")
				}
				rejected, base = base, configured
			}
			p.Unlock()
		}
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
		}
	}
}
