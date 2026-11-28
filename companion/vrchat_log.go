package main

import (
	"io"
	"os"
	"path/filepath"
	"regexp"
	"runtime"
	"strconv"
	"time"
)

var oscQueryAdvertisement = regexp.MustCompile(`Advertising Service VRChat-Client[^\r\n]* of type OSCQuery on ([0-9]+)\b`)
var steamLibraryPath = regexp.MustCompile(`(?m)^\s*"path"\s*"([^"\r\n]+)"`)

func vrchatLogDirs() []string {
	home, err := os.UserHomeDir()
	if err != nil {
		return nil
	}
	if runtime.GOOS == "windows" {
		return []string{filepath.Join(home, "AppData", "LocalLow", "VRChat", "VRChat")}
	}
	if runtime.GOOS != "linux" {
		return nil
	}
	roots := []string{
		filepath.Join(home, ".local", "share", "Steam"),
		filepath.Join(home, ".steam", "steam"),
		filepath.Join(home, ".var", "app", "com.valvesoftware.Steam", ".local", "share", "Steam"),
	}
	if data := os.Getenv("XDG_DATA_HOME"); filepath.IsAbs(data) {
		roots = append(roots, filepath.Join(data, "Steam"))
	}
	seen := make(map[string]bool)
	var directories []string
	add := func(path string) {
		if real, err := filepath.EvalSymlinks(path); err == nil && !seen[real] {
			seen[real] = true
			directories = append(directories, real)
		}
	}
	compatLog := func(compat string) string {
		return filepath.Join(compat, "pfx", "drive_c", "users", "steamuser", "AppData", "LocalLow", "VRChat", "VRChat")
	}
	if compat := os.Getenv("STEAM_COMPAT_DATA_PATH"); filepath.IsAbs(compat) {
		add(compatLog(compat))
	}
	for _, root := range roots {
		add(compatLog(filepath.Join(root, "steamapps", "compatdata", "438100")))
		libraries, err := os.ReadFile(filepath.Join(root, "steamapps", "libraryfolders.vdf"))
		if err != nil {
			continue
		}
		for _, match := range steamLibraryPath.FindAllSubmatch(libraries, -1) {
			library := string(match[1])
			if filepath.IsAbs(library) {
				add(compatLog(filepath.Join(library, "steamapps", "compatdata", "438100")))
			}
		}
	}
	return directories
}

func oscQueryLogPort(directories []string) int {
	var latest string
	var modified time.Time
	for _, directory := range directories {
		files, _ := filepath.Glob(filepath.Join(directory, "output_log*.txt"))
		for _, file := range files {
			info, err := os.Stat(file)
			if err == nil && info.Mode().IsRegular() && (latest == "" || info.ModTime().After(modified)) {
				latest, modified = file, info.ModTime()
			}
		}
	}
	if latest == "" {
		return 0
	}
	logFile, err := os.Open(latest)
	if err != nil {
		return 0
	}
	defer logFile.Close()

	// Prefer the latest announcement, with a startup-block fallback when a
	// long session has pushed its announcement out of the tail.
	const blockSize = 512 << 10
	size, err := logFile.Seek(0, io.SeekEnd)
	if err != nil {
		return 0
	}
	offset := max(0, size-blockSize)
	for _, start := range []int64{offset, 0} {
		if _, err := logFile.Seek(start, io.SeekStart); err != nil {
			return 0
		}
		data, err := io.ReadAll(io.LimitReader(logFile, blockSize))
		if err != nil {
			return 0
		}
		matches := oscQueryAdvertisement.FindAllSubmatch(data, -1)
		for i := len(matches) - 1; i >= 0; i-- {
			port, err := strconv.Atoi(string(matches[i][1]))
			if err == nil && port > 0 && port <= 65535 {
				return port
			}
		}
		if start == 0 {
			break
		}
	}
	return 0
}
