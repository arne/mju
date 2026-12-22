package core

import "fmt"

// Model is the playback state as shells and the API see it.
type Model struct {
	Rev     uint64  `json:"rev"`
	State   string  `json:"state"`
	Album   *Album  `json:"album,omitempty"`
	Track   *Track  `json:"track,omitempty"`
	Elapsed float64 `json:"elapsed"`
	Error   string  `json:"error,omitempty"`
}

type Album struct {
	ID     string `json:"id"`
	Title  string `json:"title"`
	Artist string `json:"artist"`
	Year   int    `json:"year,omitempty"`
	Tracks int    `json:"tracks"`
	Cover  string `json:"cover,omitempty"`
}

type Track struct {
	Index    int     `json:"index"`
	ID       string  `json:"id"`
	Title    string  `json:"title"`
	Artist   string  `json:"artist"`
	Duration float64 `json:"duration"`
}

const (
	Playing = "playing"
	Paused  = "paused"
	Stopped = "stopped"
)

func (s Snapshot) Model() Model {
	m := Model{Rev: s.Rev, State: Stopped, Error: s.Err}
	song, ok := s.Song()
	if !ok {
		return m
	}
	a := s.Album
	m.State = Playing
	if s.State.Paused {
		m.State = Paused
	}
	m.Album = &Album{ID: a.ID, Title: a.Name, Artist: a.Artist, Year: a.Year, Tracks: len(a.Songs), Cover: a.CoverArt}
	m.Track = &Track{
		Index:    s.State.Index,
		ID:       song.ID,
		Title:    song.Title,
		Artist:   a.ArtistName(song),
		Duration: max(s.State.Duration, float64(song.Duration)),
	}
	m.Elapsed = s.State.Position
	return m
}

func (m Model) String() string {
	if m.Track == nil {
		if m.Error != "" {
			return "stopped  " + m.Error
		}
		return "stopped"
	}
	return fmt.Sprintf("%s  %s · %s · %s  %s / %s",
		m.State, m.Track.Title, m.Track.Artist, m.Album.Title, Clock(m.Elapsed), Clock(m.Track.Duration))
}

func Clock(sec float64) string {
	t := int(max(sec, 0))
	return fmt.Sprintf("%d:%02d", t/60, t%60)
}
