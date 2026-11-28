package main

import (
	"context"
	"fmt"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"runtime"
	"testing"
	"time"
)

func TestOSCQueryReadsAlreadyEnabledAvatar(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != prefix+"Enabled" {
			t.Errorf("wrong OSCQuery path: %s", r.URL.Path)
		}
		_, _ = w.Write([]byte(`{"FULL_PATH":"/avatar/parameters/ZakoPiano/Enabled","VALUE":[true]}`))
	}))
	defer server.Close()
	enabled, err := queryEnabled(context.Background(), server.Client(), server.URL)
	if err != nil || !enabled {
		t.Fatalf("read enabled = %v, %v", enabled, err)
	}
}

func TestWatchOSCQueryDiscoversAlreadyRunningProtonClient(t *testing.T) {
	if runtime.GOOS != "linux" {
		t.Skip("Steam Proton log paths are Linux-specific")
	}
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != prefix+"Enabled" {
			t.Errorf("wrong OSCQuery path: %s", r.URL.Path)
		}
		_, _ = w.Write([]byte(`{"VALUE":[true]}`))
	}))
	defer server.Close()
	address := server.Listener.Addr().(*net.TCPAddr)
	compat := t.TempDir()
	t.Setenv("STEAM_COMPAT_DATA_PATH", compat)
	t.Setenv("HOME", t.TempDir())
	logDir := filepath.Join(compat, "pfx", "drive_c", "users", "steamuser", "AppData", "LocalLow", "VRChat", "VRChat")
	if err := os.MkdirAll(logDir, 0700); err != nil {
		t.Fatal(err)
	}
	line := fmt.Sprintf("Debug - Advertising Service VRChat-Client-ABC of type OSCQuery on %d\n", address.Port)
	if err := os.WriteFile(filepath.Join(logDir, "output_log_test.txt"), []byte(line), 0600); err != nil {
		t.Fatal(err)
	}

	p := &piano{state: make(chan struct{}, 1), send: func([]byte) {}}
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})
	go func() {
		defer close(done)
		watchOSCQuery(ctx, p, &net.UDPAddr{IP: address.IP, Port: 9000}, "")
	}()
	defer func() { cancel(); <-done }()
	select {
	case <-p.state:
	case <-time.After(3 * time.Second):
		t.Fatal("VRChat's existing OSCQuery connection was not discovered")
	}
	p.Lock()
	defer p.Unlock()
	if !p.enabled {
		t.Fatal("already-open piano did not start")
	}
}
