package main

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/hashicorp/mdns"
)

func discoverOSCQuery(target *net.UDPAddr) string {
	if !target.IP.IsLoopback() {
		return "" // LAN users can explicitly supply the OSCQuery address.
	}
	entries := make(chan *mdns.ServiceEntry, 16)
	params := mdns.DefaultParams("_oscjson._tcp")
	params.Timeout = 700 * time.Millisecond
	params.Entries = entries
	go func() {
		_ = mdns.Query(params)
		close(entries)
	}()
	found := ""
	for entry := range entries {
		if strings.HasPrefix(strings.ToLower(entry.Name), "vrchat-client-") &&
			entry.Port > 0 && entry.Port <= 65535 {
			found = "http://" + net.JoinHostPort(target.IP.String(), strconv.Itoa(entry.Port))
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
		return false, nil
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
		return false, errors.New("OSCQuery parameter value unavailable")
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
	ticker := time.NewTicker(2500 * time.Millisecond)
	defer ticker.Stop()
	failures := 0
	queried := false
	for {
		if base == "" {
			base = discoverOSCQuery(target)
		}
		if base != "" {
			p.Lock()
			epoch := p.epoch
			p.Unlock()
			enabled, err := queryEnabled(ctx, client, base)
			p.Lock()
			switch {
			case err == nil:
				failures, queried = 0, true
				if epoch == p.epoch && time.Since(p.lastOSC) > 1500*time.Millisecond &&
					(!enabled || time.Now().After(p.hideUntil)) {
					p.setEnabled(enabled, false)
				}
			case queried:
				failures++
				if failures >= 3 {
					if epoch == p.epoch {
						p.setEnabled(false, false)
					}
					base, queried = configured, false
				}
			default:
				base = configured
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
