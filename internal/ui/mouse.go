package ui

import (
	"time"

	tea "charm.land/bubbletea/v2"
)

const doubleClick = 400 * time.Millisecond

type click struct {
	at   time.Time
	line int
}

func (m *Model) handleClick(msg tea.MouseClickMsg) tea.Cmd {
	if msg.Button != tea.MouseLeft {
		return nil
	}
	x, y := msg.X, msg.Y
	hh := m.headerHeight()
	if y < hh {
		if y == 0 {
			m.seekToColumn(x)
		}
		return nil
	}
	row := y - hh

	if m.search.open {
		i := m.search.top + row - 2
		if row >= 2 && i < len(m.search.hits) {
			m.search.open = false
			return m.goTo(m.search.hits[i])
		}
		return nil
	}

	lw := m.leftWidth()
	switch {
	case x < lw:
		m.focus = paneArtists
		if i := m.artistTop + row; i < len(m.artists) {
			return m.selectArtist(i)
		}
	case x > lw:
		li := m.rightTop + row
		si, ok := m.selectableAt(li, x-lw-1 <= coverCols)
		if !ok {
			return nil
		}
		m.focus = paneAlbums
		m.rowCur = si
		m.clampScroll()
		now := time.Now()
		if m.lastClick.line == li && now.Sub(m.lastClick.at) < doubleClick {
			m.playSelected()
			m.lastClick = click{}
			return nil
		}
		m.lastClick = click{at: now, line: li}
	}
	return nil
}

// selectableAt maps an album-pane line to a cursor position. Blank lines
// and the cover column select the album's header.
func (m *Model) selectableAt(li int, onCover bool) (int, bool) {
	if li < 0 || li >= len(m.lines) || m.lines[li].album < 0 {
		return 0, false
	}
	l := m.lines[li]
	for si, sl := range m.selectable {
		if sl == li && !onCover && l.kind != lineBlank {
			return si, true
		}
	}
	for si, sl := range m.selectable {
		if h := m.lines[sl]; h.kind == lineHeader && h.album == l.album {
			return si, true
		}
	}
	return 0, false
}

func (m *Model) seekToColumn(x int) {
	song, ok := m.nowPlaying()
	if !ok {
		return
	}
	dur := m.play.State.Duration
	if dur <= 0 {
		dur = float64(song.Duration)
	}
	times := len(" " + clock(m.play.State.Position) + " / " + clock(dur) + " ")
	barW := max(m.width-times-1, 1)
	if x < 1 || x >= 1+barW || dur <= 0 {
		return
	}
	m.core.SeekTo(float64(x-1) / float64(barW) * dur)
}

func (m *Model) handleWheel(msg tea.MouseWheelMsg) tea.Cmd {
	d := 0
	switch msg.Button {
	case tea.MouseWheelDown:
		d = 1
	case tea.MouseWheelUp:
		d = -1
	default:
		return nil
	}
	if m.search.open {
		s := &m.search
		s.cur = clamp(s.cur+d, 0, len(s.hits)-1)
		if s.cur < s.top {
			s.top = s.cur
		} else if s.cur >= s.top+m.searchListHeight() {
			s.top = s.cur - m.searchListHeight() + 1
		}
		return nil
	}
	if msg.X < m.leftWidth() {
		return m.selectArtist(m.artistCur + d)
	}
	m.focus = paneAlbums
	m.rowCur = clamp(m.rowCur+d*3, 0, len(m.selectable)-1)
	m.clampScroll()
	return nil
}
