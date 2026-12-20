package main

import (
	"encoding/json"
	"os"
	"path/filepath"
	"time"

	"github.com/arne/mju/internal/osc7577"
	"github.com/arne/mju/internal/ui"
)

// resumeToken is the terminal's OSC 7577 token, taken out of the environment
// so mpv does not inherit it.
var resumeToken = func() string {
	t := os.Getenv("OSC7577_TOKEN")
	os.Unsetenv("OSC7577_TOKEN")
	return t
}()

func reportResume() {
	if resumeToken != "" {
		os.Stdout.WriteString(osc7577.Resume(resumeToken, os.Getpid(), time.Now(), "mju", "resume"))
	}
}

func clearResume() {
	if resumeToken != "" {
		os.Stdout.WriteString(osc7577.Clear(resumeToken, os.Getpid(), time.Now()))
	}
}

func resumeFile() string {
	dir := os.Getenv("XDG_STATE_HOME")
	if dir == "" {
		home, _ := os.UserHomeDir()
		dir = filepath.Join(home, ".local", "state")
	}
	return filepath.Join(dir, "mju", "resume.json")
}

func loadResume() *ui.Resume {
	b, err := os.ReadFile(resumeFile())
	if err != nil {
		return nil
	}
	var r ui.Resume
	if json.Unmarshal(b, &r) != nil || r.AlbumID == "" {
		return nil
	}
	return &r
}

func saveResume(r *ui.Resume) error {
	f := resumeFile()
	if r == nil {
		if err := os.Remove(f); !os.IsNotExist(err) {
			return err
		}
		return nil
	}
	b, err := json.Marshal(r)
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(f), 0o700); err != nil {
		return err
	}
	return os.WriteFile(f, b, 0o600)
}
