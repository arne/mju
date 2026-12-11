package ui

import (
	"context"
	"sort"
	"strings"
	"sync"
	"time"

	tea "charm.land/bubbletea/v2"

	"github.com/arne/mju/internal/cover"
	"github.com/arne/mju/internal/player"
	"github.com/arne/mju/internal/subsonic"
)

const (
	coverCols = 10
	coverRows = 5
)

type artistsMsg struct {
	artists []subsonic.Artist
	err     error
}

type albumsMsg struct {
	artistID string
	albums   []subsonic.Album
	err      error
}

type coverMsg struct {
	id    string
	lines []string
}

type playerMsg player.State

type playerClosedMsg struct{}

func loadArtists(c *subsonic.Client) tea.Cmd {
	return func() tea.Msg {
		ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
		defer cancel()
		a, err := c.Artists(ctx)
		if err == nil {
			sort.SliceStable(a, func(i, j int) bool {
				return sortKey(a[i].Name) < sortKey(a[j].Name)
			})
		}
		return artistsMsg{a, err}
	}
}

func sortKey(name string) string {
	n := strings.ToLower(name)
	return strings.TrimPrefix(n, "the ")
}

// loadAlbums fetches an artist's albums with their tracks, oldest first.
func loadAlbums(c *subsonic.Client, artistID string) tea.Cmd {
	return func() tea.Msg {
		ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
		defer cancel()
		all, err := c.ArtistAlbums(ctx, artistID)
		if err != nil {
			return albumsMsg{artistID: artistID, err: err}
		}
		var list []subsonic.Album
		for _, a := range all {
			if a.HasAlbumArtist(artistID) {
				list = append(list, a)
			}
		}
		albums := make([]subsonic.Album, len(list))
		errs := make([]error, len(list))
		var wg sync.WaitGroup
		for i, a := range list {
			wg.Go(func() {
				albums[i], errs[i] = c.Album(ctx, a.ID)
			})
		}
		wg.Wait()
		for _, e := range errs {
			if e != nil {
				return albumsMsg{artistID: artistID, err: e}
			}
		}
		sort.SliceStable(albums, func(i, j int) bool {
			if albums[i].Year != albums[j].Year {
				return albums[i].Year < albums[j].Year
			}
			return strings.ToLower(albums[i].Name) < strings.ToLower(albums[j].Name)
		})
		for _, a := range albums {
			sortSongs(a.Songs)
		}
		return albumsMsg{artistID: artistID, albums: albums}
	}
}

func sortSongs(songs []subsonic.Song) {
	sort.SliceStable(songs, func(i, j int) bool {
		if songs[i].DiscNumber != songs[j].DiscNumber {
			return songs[i].DiscNumber < songs[j].DiscNumber
		}
		return songs[i].Track < songs[j].Track
	})
}

func loadCover(c *subsonic.Client, id string) tea.Cmd {
	return func() tea.Msg {
		ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
		defer cancel()
		data, err := c.CoverArt(ctx, id, 128)
		if err != nil {
			return coverMsg{id: id}
		}
		lines, err := cover.Render(data, coverCols, coverRows)
		if err != nil {
			return coverMsg{id: id}
		}
		return coverMsg{id: id, lines: lines}
	}
}

func waitPlayer(ch <-chan player.State) tea.Cmd {
	return func() tea.Msg {
		s, ok := <-ch
		if !ok {
			return playerClosedMsg{}
		}
		return playerMsg(s)
	}
}
