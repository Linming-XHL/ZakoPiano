package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestOSCQueryPortFromLatestProtonLog(t *testing.T) {
	directory := t.TempDir()
	old := filepath.Join(directory, "output_log_older.txt")
	latest := filepath.Join(directory, "output_log_newer.txt")
	line := func(port string) string {
		return "2026.11.28 12:00:00 Debug - Advertising Service VRChat-Client-ABC123 of type OSCQuery on " + port + "\n"
	}
	if err := os.WriteFile(old, []byte(line("41000")), 0600); err != nil {
		t.Fatal(err)
	}
	earlier := time.Now().Add(-time.Hour)
	if err := os.Chtimes(old, earlier, earlier); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(latest, []byte(line("42069")+strings.Repeat("unrelated line\n", 50000)), 0600); err != nil {
		t.Fatal(err)
	}
	if port := oscQueryLogPort([]string{directory}); port != 42069 {
		t.Fatalf("expected current VRChat port 42069, got %d", port)
	}
}
