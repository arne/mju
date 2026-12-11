package main

import (
	"fmt"
	"strconv"

	"github.com/arne/mju/internal/mpris"
)

const usage = `usage: mju [command]

With no command, mju starts the player. Commands control a running mju:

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
