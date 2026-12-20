package main

import (
	"errors"
	"fmt"
	"os"
	"strconv"
	"time"

	"github.com/arne/mju/internal/config"
	"github.com/arne/mju/internal/mpris"
	"github.com/arne/mju/internal/ui"
)

const usage = `usage: mju [command]

With no command, mju starts the player. resume starts it where the last one
left off. The other commands control a running mju:

  play, pause, toggle   playback
  next, prev            skip within the album
  stop                  stop playback
  seek <±seconds>       seek relative to the current position
  status                print what is playing

  -version              print the version
`

func remote(args []string) error {
	method := map[string]string{
		"play": "Play", "pause": "Pause", "toggle": "PlayPause",
		"next": "Next", "prev": "Previous", "stop": "Stop",
	}
	cmd := args[0]
	if _, ok := method[cmd]; !ok && cmd != "seek" && cmd != "status" {
		return fmt.Errorf("unknown command %q\n\n%s", cmd, usage)
	}
	r, err := mpris.Dial()
	if err != nil {
		return err
	}
	defer r.Close()

	switch cmd {
	case "status":
		s, err := r.Status()
		if err != nil {
			return err
		}
		fmt.Println(s)
		return nil
	case "seek":
		if len(args) < 2 {
			return fmt.Errorf("seek needs seconds, e.g. mju seek -10")
		}
		sec, err := strconv.ParseFloat(args[1], 64)
		if err != nil {
			return fmt.Errorf("seek: %w", err)
		}
		return r.Call("Seek", int64(sec*1e6))
	}
	return r.Call(method[cmd])
}

// takeOver asks the running mju to quit and returns where it was, so this one
// can carry on from there; it is how a window that went missing is recovered.
func takeOver() (*ui.Resume, *os.File, error) {
	r, err := mpris.Dial()
	if err != nil {
		return nil, nil, fmt.Errorf("another mju holds the lock and is not answering: %w", err)
	}
	var resume *ui.Resume
	if s, err := r.Status(); err == nil && s.AlbumID != "" && s.State != "Stopped" {
		resume = &ui.Resume{AlbumID: s.AlbumID, Index: s.Index, Position: s.Position, Paused: s.State == "Paused"}
	}
	err = r.Quit()
	r.Close()
	if err != nil {
		return nil, nil, fmt.Errorf("asking the running mju to quit: %w", err)
	}
	deadline := time.Now().Add(5 * time.Second)
	for {
		lock, err := config.Lock()
		if err == nil {
			return resume, lock, nil
		}
		if !errors.Is(err, config.ErrRunning) || time.Now().After(deadline) {
			return nil, nil, err
		}
		time.Sleep(100 * time.Millisecond)
	}
}
