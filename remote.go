package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"strconv"
	"time"

	"github.com/arne/mju/internal/config"
	"github.com/arne/mju/internal/core"
	"github.com/arne/mju/internal/mpris"
	"github.com/arne/mju/internal/ui"
)

const usage = `usage: mju [command]

With no command, mju starts the player. resume starts it where the last one
left off. The other commands work on a running mju:

  play [album-id [track]]   resume, or play an album from a track (0-based)
  pause, toggle             playback
  next, prev                skip within the album
  stop                      stop playback
  seek <±seconds>           seek relative to the current position
  status [--json]           print what is playing
  watch                     print the model as JSON lines, now and on every change
  act <verb> [json]         perform any action; act with no verb lists them

  -version                  print the version
`

func remote(args []string) error {
	cmd, rest := args[0], args[1:]
	verb, payload, err := action(cmd, rest)
	if err != nil {
		return err
	}
	if cmd == "act" && verb == "" {
		for _, v := range core.Verbs {
			fmt.Printf("%-8s %s\n", v.Name, v.Args)
		}
		return nil
	}
	r, err := mpris.Dial()
	if err != nil {
		return err
	}
	defer r.Close()

	switch cmd {
	case "status":
		s, err := r.Get()
		if err != nil {
			return err
		}
		if len(rest) > 0 && rest[0] == "--json" {
			fmt.Println(s)
			return nil
		}
		var m core.Model
		if err := json.Unmarshal([]byte(s), &m); err != nil {
			return err
		}
		fmt.Println(m)
		return nil
	case "watch":
		var last uint64
		return r.Watch(func(s string) bool {
			var m struct{ Rev uint64 }
			if json.Unmarshal([]byte(s), &m) == nil && m.Rev != 0 && m.Rev <= last {
				return true
			}
			last = m.Rev
			_, err := fmt.Println(s)
			return err == nil
		})
	}
	return r.Act(verb, payload)
}

// action turns a command line into a verb and its JSON args.
func action(cmd string, rest []string) (string, string, error) {
	switch cmd {
	case "status", "watch":
		return "", "", nil
	case "act":
		if len(rest) == 0 {
			return "", "", nil
		}
		payload := ""
		if len(rest) > 1 {
			payload = rest[1]
			if !json.Valid([]byte(payload)) {
				return "", "", fmt.Errorf("act %s: args are not JSON: %s", rest[0], payload)
			}
		}
		return rest[0], payload, nil
	case "pause", "toggle", "next", "prev", "stop":
		return cmd, "", nil
	case "play":
		if len(rest) == 0 {
			return cmd, "", nil
		}
		a := map[string]any{"album": rest[0]}
		if len(rest) > 1 {
			t, err := strconv.Atoi(rest[1])
			if err != nil {
				return "", "", fmt.Errorf("play: track: %w", err)
			}
			a["track"] = t
		}
		b, _ := json.Marshal(a)
		return cmd, string(b), nil
	case "seek":
		if len(rest) < 1 {
			return "", "", fmt.Errorf("seek needs seconds, e.g. mju seek -10")
		}
		sec, err := strconv.ParseFloat(rest[0], 64)
		if err != nil {
			return "", "", fmt.Errorf("seek: %w", err)
		}
		return cmd, fmt.Sprintf(`{"by":%g}`, sec), nil
	}
	return "", "", fmt.Errorf("unknown command %q\n\n%s", cmd, usage)
}

// takeOver asks the running mju to quit and returns where it was, so this one
// can carry on from there; it is how a window that went missing is recovered.
func takeOver() (*ui.Resume, *os.File, error) {
	r, err := mpris.Dial()
	if err != nil {
		return nil, nil, fmt.Errorf("another mju holds the lock and is not answering: %w", err)
	}
	resume := runningAt(r)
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

// runningAt is where the running mju is, asked through its model and, from an
// mju that predates the model, through MPRIS.
func runningAt(r *mpris.Remote) *ui.Resume {
	if s, err := r.Get(); err == nil {
		var m core.Model
		if json.Unmarshal([]byte(s), &m) != nil || m.Track == nil {
			return nil
		}
		return &ui.Resume{AlbumID: m.Album.ID, Index: m.Track.Index, Position: m.Elapsed, Paused: m.State == core.Paused}
	}
	if s, err := r.Status(); err == nil && s.AlbumID != "" && s.State != "Stopped" {
		return &ui.Resume{AlbumID: s.AlbumID, Index: s.Index, Position: s.Position, Paused: s.State == "Paused"}
	}
	return nil
}
