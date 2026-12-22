package ui

import (
	"context"
	"time"

	tea "charm.land/bubbletea/v2"

	"github.com/arne/mju/internal/subsonic"
)

// Resume is where a replaced mju left off.
type Resume struct {
	AlbumID  string
	Index    int
	Position float64
	Paused   bool
}

type resumeMsg struct {
	album subsonic.Album
	err   error
}

func loadResume(c *subsonic.Client, id string) tea.Cmd {
	return func() tea.Msg {
		ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
		defer cancel()
		a, err := c.Album(ctx, id)
		if err == nil {
			subsonic.SortSongs(a.Songs)
		}
		return resumeMsg{a, err}
	}
}

func (m *Model) startResume(msg resumeMsg) tea.Cmd {
	r := m.resume
	m.resume = nil
	if msg.err != nil || r == nil || len(msg.album.Songs) == 0 {
		return nil
	}
	a := msg.album
	m.core.PlayAlbum(a, r.Index, r.Position, r.Paused)
	if len(m.artists) == 0 {
		m.resumeAlbum = &a
		return nil
	}
	return m.goTo(hit{artist: -1, album: a})
}

// Playing is where playback is, for picking up after mju quits; nil when nothing is loaded.
func (m *Model) Playing() *Resume {
	if m.resume != nil {
		return m.resume
	}
	s := m.core.Snapshot()
	if _, ok := s.Song(); !ok {
		return nil
	}
	return &Resume{AlbumID: s.Album.ID, Index: s.State.Index, Position: s.State.Position, Paused: s.State.Paused}
}
