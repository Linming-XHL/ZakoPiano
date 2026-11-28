package main

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"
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
