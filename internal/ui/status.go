package ui

import (
	"encoding/base64"
	"strings"
	"unicode"

	tea "charm.land/bubbletea/v2"
)

// StatusClear removes mju's program status (OSC 7501) from the terminal.
const StatusClear = "\x1b]7501;state=clear\x1b\\"

func plainText(s string) string {
	return strings.Map(func(r rune) rune {
		if unicode.IsControl(r) {
			return ' '
		}
		return r
	}, s)
}

func statusText(s string) string {
	s = plainText(s)
	if len(s) > 180 {
		r := []rune(s)
		for len(string(r))+len("…") > 180 {
			r = r[:len(r)-1]
		}
		s = string(r) + "…"
	}
	return base64.StdEncoding.EncodeToString([]byte(s))
}

func (m Model) statusReport() string {
	song, ok := m.nowPlaying()
	switch {
	case !ok && m.err != "":
		return "app=mju:title=" + statusText("♪ mju") + ":state=error:msg=" + statusText(m.err)
	case !ok:
		return "state=clear"
	}
	r := "app=mju:title=" + statusText("♪ "+song.Title+" · "+m.play.Album.ArtistName(song)) + ":state=idle"
	if m.play.State.Paused {
		return r + ":msg=" + statusText("Paused")
	}
	if m.play.Album.Name != "" {
		r += ":msg=" + statusText(m.play.Album.Name)
	}
	return r
}

func (m *Model) statusCmd() tea.Cmd {
	r := m.statusReport()
	if r == m.lastStatus {
		return nil
	}
	m.lastStatus = r
	return tea.Raw("\x1b]7501;" + r + "\x1b\\")
}
