package player

import (
	"bufio"
	"encoding/json"
	"fmt"
	"math"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"syscall"
	"time"
)

// State is a snapshot of mpv's playback state.
type State struct {
	Index    int // playlist position, -1 when nothing is loaded
	Paused   bool
	Idle     bool
	Position float64
	Duration float64
}

type Player struct {
	cmd    *exec.Cmd
	conn   net.Conn
	sock   string
	mu     sync.Mutex
	state  State
	events chan State
}

const (
	obsPause = iota + 1
	obsPlaylistPos
	obsDuration
	obsTimePos
	obsIdle
)

// MPV is the mpv to run; the package build sets it to an absolute path.
var MPV = "mpv"

func Start() (*Player, error) {
	if _, err := exec.LookPath(MPV); err != nil {
		return nil, fmt.Errorf("mpv not found: %w", err)
	}
	dir := os.Getenv("XDG_RUNTIME_DIR")
	if dir == "" {
		dir = os.TempDir()
	}
	sock := filepath.Join(dir, fmt.Sprintf("mju-%d.sock", os.Getpid()))
	_ = os.Remove(sock)

	args := []string{
		"--idle=yes",
		"--no-video",
		"--no-terminal",
		"--no-config",
		"--gapless-audio=weak",
		"--input-ipc-server=" + sock,
	}
	args = append(args, strings.Fields(os.Getenv("MJU_MPV_FLAGS"))...)
	cmd := exec.Command(MPV, args...)
	cmd.SysProcAttr = &syscall.SysProcAttr{Pdeathsig: syscall.SIGTERM}
	if err := cmd.Start(); err != nil {
		return nil, fmt.Errorf("start mpv: %w", err)
	}

	var conn net.Conn
	var err error
	for range 100 {
		if conn, err = net.Dial("unix", sock); err == nil {
			break
		}
		time.Sleep(30 * time.Millisecond)
	}
	if err != nil {
		_ = cmd.Process.Kill()
		return nil, fmt.Errorf("connect to mpv: %w", err)
	}

	p := &Player{
		cmd:    cmd,
		conn:   conn,
		sock:   sock,
		state:  State{Index: -1, Idle: true},
		events: make(chan State, 16),
	}
	go p.read()
	p.send("observe_property", obsPause, "pause")
	p.send("observe_property", obsPlaylistPos, "playlist-pos")
	p.send("observe_property", obsDuration, "duration")
	p.send("observe_property", obsTimePos, "time-pos")
	p.send("observe_property", obsIdle, "idle-active")
	return p, nil
}

// Events delivers state snapshots. Position updates are throttled to whole seconds.
func (p *Player) Events() <-chan State { return p.events }

func (p *Player) send(args ...any) {
	b, err := json.Marshal(map[string]any{"command": args})
	if err != nil {
		return
	}
	p.mu.Lock()
	defer p.mu.Unlock()
	_, _ = p.conn.Write(append(b, '\n'))
}

// Play replaces the playlist with urls and starts at index start.
func (p *Player) Play(urls []string, start int) { p.PlayFrom(urls, start, 0, false) }

// PlayFrom is Play starting pos seconds into the start track, optionally paused.
func (p *Player) PlayFrom(urls []string, start int, pos float64, paused bool) {
	p.send("playlist-clear")
	p.send("stop")
	for i, u := range urls {
		if i == start && pos > 0 {
			p.send("loadfile", u, "append", -1, fmt.Sprintf("start=%.1f", pos))
		} else {
			p.send("loadfile", u, "append")
		}
	}
	p.send("set_property", "pause", paused)
	p.send("playlist-play-index", start)
}

func (p *Player) TogglePause()       { p.send("cycle", "pause") }
func (p *Player) SetPause(v bool)    { p.send("set_property", "pause", v) }
func (p *Player) Next()              { p.send("playlist-next") }
func (p *Player) Prev()              { p.send("playlist-prev") }
func (p *Player) Stop()              { p.send("stop") }
func (p *Player) Seek(sec float64)   { p.send("seek", sec, "relative") }
func (p *Player) SeekTo(sec float64) { p.send("seek", sec, "absolute") }

func (p *Player) Close() {
	p.send("quit")
	done := make(chan struct{})
	go func() { _ = p.cmd.Wait(); close(done) }()
	select {
	case <-done:
	case <-time.After(time.Second):
		_ = p.cmd.Process.Kill()
	}
	_ = p.conn.Close()
	_ = os.Remove(p.sock)
}

type message struct {
	Event string          `json:"event"`
	ID    int             `json:"id"`
	Data  json.RawMessage `json:"data"`
}

func (p *Player) read() {
	defer close(p.events)
	sc := bufio.NewScanner(p.conn)
	sc.Buffer(make([]byte, 64*1024), 1024*1024)
	for sc.Scan() {
		var m message
		if json.Unmarshal(sc.Bytes(), &m) != nil || m.Event != "property-change" {
			continue
		}
		s := p.state
		switch m.ID {
		case obsPause:
			_ = json.Unmarshal(m.Data, &s.Paused)
		case obsIdle:
			_ = json.Unmarshal(m.Data, &s.Idle)
		case obsPlaylistPos:
			s.Index = -1
			_ = json.Unmarshal(m.Data, &s.Index)
		case obsDuration:
			s.Duration = 0
			_ = json.Unmarshal(m.Data, &s.Duration)
		case obsTimePos:
			s.Position = 0
			_ = json.Unmarshal(m.Data, &s.Position)
			if math.Floor(s.Position) == math.Floor(p.state.Position) {
				p.state = s
				continue
			}
		}
		if s == p.state {
			continue
		}
		p.state = s
		p.events <- s
	}
}
