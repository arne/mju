package ui

import (
	"context"
	"time"

	tea "charm.land/bubbletea/v2"

	"github.com/arne/mju/internal/subsonic"
)

type scanDoneMsg struct{ err error }

// rescan asks the server to scan and waits for it to finish.
func rescan(c *subsonic.Client) tea.Cmd {
	return func() tea.Msg {
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Minute)
		defer cancel()
		if err := c.StartScan(ctx); err != nil {
			return scanDoneMsg{err}
		}
		for {
			select {
			case <-ctx.Done():
				return scanDoneMsg{ctx.Err()}
			case <-time.After(500 * time.Millisecond):
			}
			busy, err := c.Scanning(ctx)
			if err != nil || !busy {
				return scanDoneMsg{err}
			}
		}
	}
}

// refresh reloads the library, keeping the open artist on screen until its
// albums arrive and dropping every other artist's cached albums.
func (m *Model) refresh() tea.Cmd {
	m.lastRefresh = time.Now()
	cmds := []tea.Cmd{loadArtists(m.client), loadAllAlbums(m.client)}
	cur, ok := m.currentArtist()
	for id := range m.albums {
		if !ok || id != cur.ID {
			delete(m.albums, id)
		}
	}
	if ok && !m.loading[cur.ID] {
		m.loading[cur.ID] = true
		cmds = append(cmds, loadAlbums(m.client, cur.ID))
	}
	return tea.Batch(cmds...)
}
