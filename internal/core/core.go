// Package core owns playback: the queue, mpv and the model every shell reads.
// Shells (the TUI, MPRIS, the CLI) never change the model; they send actions.
package core

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"sync"
	"time"

	"github.com/arne/mju/internal/player"
	"github.com/arne/mju/internal/subsonic"
)

// Snapshot is the playback state as the core holds it.
type Snapshot struct {
	Rev   uint64
	Album subsonic.Album
	State player.State
	Err   string
}

// Song is the track being played, if any.
func (s Snapshot) Song() (subsonic.Song, bool) {
	if s.State.Idle || s.State.Index < 0 || s.State.Index >= len(s.Album.Songs) {
		return subsonic.Song{}, false
	}
	return s.Album.Songs[s.State.Index], true
}

type Core struct {
	client *subsonic.Client
	player *player.Player

	mu   sync.Mutex
	snap Snapshot
	subs map[chan Snapshot]struct{}
}

func New(c *subsonic.Client, p *player.Player) *Core {
	core := &Core{
		client: c,
		player: p,
		snap:   Snapshot{State: player.State{Index: -1, Idle: true}},
		subs:   map[chan Snapshot]struct{}{},
	}
	go core.run()
	return core
}

func (c *Core) run() {
	for s := range c.player.Events() {
		c.update(func(snap *Snapshot) { snap.State = s })
	}
	c.update(func(snap *Snapshot) { snap.Err = "mpv exited" })
}

func (c *Core) update(f func(*Snapshot)) {
	c.mu.Lock()
	defer c.mu.Unlock()
	f(&c.snap)
	c.snap.Rev++
	for ch := range c.subs {
		select {
		case <-ch:
		default:
		}
		ch <- c.snap
	}
}

func (c *Core) Snapshot() Snapshot {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.snap
}

func (c *Core) Model() Model { return c.Snapshot().Model() }

// CoverURL is a signed URL for a cover id from the model. It carries the
// server token, so it stays in this process and MPRIS, never in the model.
func (c *Core) CoverURL(id string) string {
	if id == "" {
		return ""
	}
	return c.client.CoverArtURL(id, 512)
}

// Watch delivers the latest snapshot after every change, starting with the
// current one. A slow reader skips to the newest. Call stop when done.
func (c *Core) Watch() (<-chan Snapshot, func()) {
	ch := make(chan Snapshot, 1)
	c.mu.Lock()
	c.subs[ch] = struct{}{}
	ch <- c.snap
	c.mu.Unlock()
	return ch, func() {
		c.mu.Lock()
		delete(c.subs, ch)
		c.mu.Unlock()
	}
}

// PlayAlbum replaces the queue with album, starting at track index, pos seconds in.
func (c *Core) PlayAlbum(album subsonic.Album, index int, pos float64, paused bool) {
	if len(album.Songs) == 0 {
		return
	}
	index = min(max(index, 0), len(album.Songs)-1)
	urls := make([]string, len(album.Songs))
	for i, s := range album.Songs {
		urls[i] = c.client.StreamURL(s.ID)
	}
	c.update(func(s *Snapshot) { s.Album, s.Err = album, "" })
	c.player.PlayFrom(urls, index, pos, paused)
}

func (c *Core) TogglePause()       { c.player.TogglePause() }
func (c *Core) SetPause(v bool)    { c.player.SetPause(v) }
func (c *Core) Next()              { c.player.Next() }
func (c *Core) Prev()              { c.player.Prev() }
func (c *Core) Stop()              { c.player.Stop() }
func (c *Core) Seek(sec float64)   { c.player.Seek(sec) }
func (c *Core) SeekTo(sec float64) { c.player.SeekTo(sec) }

// Verbs lists the actions Act takes, with what each one's args hold.
var Verbs = []Verb{
	{"play", `{"album"?: id, "track"?: index, "position"?: seconds, "paused"?: bool}; no album resumes`},
	{"pause", ""},
	{"toggle", ""},
	{"next", ""},
	{"prev", ""},
	{"stop", ""},
	{"seek", `{"by": seconds} or {"to": seconds}`},
}

type Verb struct{ Name, Args string }

var ErrUnknownVerb = errors.New("unknown action")

// Act performs one action. It is the one way into the core for anything outside the process.
func (c *Core) Act(verb string, args json.RawMessage) error {
	switch verb {
	case "play":
		var a struct {
			Album    string  `json:"album"`
			Track    int     `json:"track"`
			Position float64 `json:"position"`
			Paused   bool    `json:"paused"`
		}
		if err := decode(args, &a); err != nil {
			return err
		}
		if a.Album == "" {
			c.SetPause(false)
			return nil
		}
		ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
		defer cancel()
		album, err := c.client.Album(ctx, a.Album)
		if err != nil {
			return err
		}
		subsonic.SortSongs(album.Songs)
		c.PlayAlbum(album, a.Track, a.Position, a.Paused)
	case "pause":
		c.SetPause(true)
	case "toggle":
		c.TogglePause()
	case "next":
		c.Next()
	case "prev":
		c.Prev()
	case "stop":
		c.Stop()
	case "seek":
		var a struct {
			By *float64 `json:"by"`
			To *float64 `json:"to"`
		}
		if err := decode(args, &a); err != nil {
			return err
		}
		switch {
		case a.To != nil:
			c.SeekTo(*a.To)
		case a.By != nil:
			c.Seek(*a.By)
		default:
			return fmt.Errorf("seek needs by or to")
		}
	default:
		return fmt.Errorf("%w %q", ErrUnknownVerb, verb)
	}
	return nil
}

func decode(args json.RawMessage, v any) error {
	if len(args) == 0 || string(args) == "null" {
		return nil
	}
	if err := json.Unmarshal(args, v); err != nil {
		return fmt.Errorf("args: %w", err)
	}
	return nil
}
