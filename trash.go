package main

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
)

// trashRun is the process boundary. Tests replace it and never call a real trash command.
var trashRun = func(name string, args ...string) error {
	out, err := exec.Command(name, args...).CombinedOutput()
	if err != nil {
		return fmt.Errorf("system trash: %w: %s", err, out)
	}
	return nil
}

func systemTrash(path string) error { return trashFile(runtime.GOOS, path, trashRun) }

func trashFile(platform, path string, run func(string, ...string) error) error {
	switch platform {
	case "darwin":
		// argv keeps quotes, newlines and shell characters in filenames as data.
		return run("osascript", "-e", "on run argv\n tell application \"Finder\" to delete POSIX file (item 1 of argv)\nend run", path)
	case "linux":
		return run("gio", "trash", "--", path)
	default:
		return fmt.Errorf("system trash is not supported on %s; the file was not deleted", platform)
	}
}

// trashDirs are where the system trash keeps files on platform.
func trashDirs(platform, home string, getenv func(string) string) []string {
	switch platform {
	case "darwin":
		return []string{filepath.Join(home, ".Trash")}
	case "linux":
		data := getenv("XDG_DATA_HOME")
		if data == "" {
			data = filepath.Join(home, ".local", "share")
		}
		return []string{filepath.Join(data, "Trash", "files")}
	}
	return nil
}

// inSystemTrash is the file in the system trash that path became, or "".
// The trash names a file by its base name; a later file of the same name
// gets a suffix, so only the exact name is taken.
func inSystemTrash(path string) string {
	home, err := os.UserHomeDir()
	if err != nil {
		return ""
	}
	for _, dir := range trashDirs(runtime.GOOS, home, os.Getenv) {
		p := filepath.Join(dir, filepath.Base(path))
		if info, err := os.Lstat(p); err == nil && info.Mode().IsRegular() {
			return p
		}
	}
	return ""
}
