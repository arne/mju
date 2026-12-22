package ui

import (
	"time"

	tea "charm.land/bubbletea/v2"

	"github.com/arne/mju/internal/core"
	"github.com/arne/mju/internal/cover"
	"github.com/arne/mju/internal/subsonic"
	"github.com/arne/mju/internal/theme"
)

type pane int

const (
	paneArtists pane = iota
	paneAlbums
)

type lineKind int

const (
	lineBlank lineKind = iota
	lineHeader
	lineTrack
)

// line is one row of the album pane.
type line struct {
	kind  lineKind
	cover string
	album int
	track int
}

type Model struct {
	client *subsonic.Client
	core   *core.Core
	watch  <-chan core.Snapshot
	th     theme.Theme

	width, height int
	focus         pane
	err           string

	artists   []subsonic.Artist
	artistCur int
	artistTop int

	albums  map[string][]subsonic.Album
	loading map[string]bool
	covers  map[string][]string
	fetched map[string]bool

	lines      []line
	selectable []int
	rowCur     int
	rightTop   int

	play core.Snapshot

	scanning    bool
	lastClick   click
	lastRefresh time.Time

	resume      *Resume
	resumeAlbum *subsonic.Album

	search       search
	allAlbums    []subsonic.Album
	pendingAlbum string

	lastStatus string
}

func New(c *subsonic.Client, k *core.Core, th theme.Theme, r *Resume) Model {
	watch, _ := k.Watch()
	return Model{
		resume:  r,
		client:  c,
		core:    k,
		watch:   watch,
		th:      th,
		albums:  map[string][]subsonic.Album{},
		loading: map[string]bool{},
		covers:  map[string][]string{},
		fetched: map[string]bool{},
		play:    k.Snapshot(),

		lastRefresh: time.Now(),
	}
}

func (m Model) placeholder() []string {
	lines := cover.Placeholder(coverCols, coverRows)
	k := m.ink(false)
	for i, l := range lines {
		lines[i] = k.rule(l)
	}
	return lines
}

func (m Model) Init() tea.Cmd {
	cmds := []tea.Cmd{loadArtists(m.client), waitCore(m.watch)}
	if m.resume != nil {
		cmds = append(cmds, loadResume(m.client, m.resume.AlbumID))
	}
	return tea.Batch(cmds...)
}

func (m Model) currentArtist() (subsonic.Artist, bool) {
	if m.artistCur < 0 || m.artistCur >= len(m.artists) {
		return subsonic.Artist{}, false
	}
	return m.artists[m.artistCur], true
}

func (m Model) currentAlbums() []subsonic.Album {
	a, ok := m.currentArtist()
	if !ok {
		return nil
	}
	return m.albums[a.ID]
}

func (m Model) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	next, cmd := m.update(msg)
	p, ok := next.(*Model)
	if !ok {
		v := next.(Model)
		p = &v
	}
	return p, tea.Batch(cmd, p.statusCmd())
}

func (m Model) update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {
	case tea.WindowSizeMsg:
		m.width, m.height = msg.Width, msg.Height
		m.clampScroll()
		return m, nil

	case artistsMsg:
		if msg.err != nil {
			m.err = msg.err.Error()
			return m, nil
		}
		prev, had := m.currentArtist()
		m.artists = msg.artists
		m.allAlbums = msg.albums
		if had {
			for i, a := range m.artists {
				if a.ID == prev.ID {
					m.artistCur = i
					m.rebuild()
					return m, nil
				}
			}
		}
		m.artistCur = -1
		if a := m.resumeAlbum; a != nil {
			m.resumeAlbum = nil
			return m, m.goTo(hit{artist: -1, album: *a})
		}
		return m, m.selectArtist(0)

	case resumeMsg:
		return m, m.startResume(msg)

	case scanDoneMsg:
		m.scanning = false
		if msg.err != nil {
			m.err = msg.err.Error()
		}
		return m, m.refresh()

	case tea.FocusMsg:
		if time.Since(m.lastRefresh) > 30*time.Second {
			return m, m.refresh()
		}
		return m, nil

	case albumsMsg:
		delete(m.loading, msg.artistID)
		if msg.err != nil {
			m.err = msg.err.Error()
			return m, nil
		}
		m.albums[msg.artistID] = msg.albums
		var cmds []tea.Cmd
		for _, a := range msg.albums {
			if a.CoverArt != "" && !m.fetched[a.CoverArt] {
				m.fetched[a.CoverArt] = true
				cmds = append(cmds, loadCover(m.client, a.CoverArt))
			}
		}
		if a, ok := m.currentArtist(); ok && a.ID == msg.artistID {
			m.rebuild()
			m.applyPendingAlbum()
		}
		return m, tea.Batch(cmds...)

	case allAlbumsMsg:
		if msg.err == nil {
			m.allAlbums = msg.albums
			if m.search.open {
				q, cur := m.search.query, m.search.cur
				m.refreshSearch()
				m.search.query = q
				m.search.cur = clamp(cur, 0, len(m.search.hits)-1)
			}
		}
		return m, nil

	case coverMsg:
		if msg.lines != nil {
			m.covers[msg.id] = msg.lines
			m.rebuild()
		}
		return m, nil

	case coreMsg:
		m.play = core.Snapshot(msg)
		if m.play.Err != "" {
			m.err = m.play.Err
		}
		m.clampScroll()
		return m, waitCore(m.watch)

	case tea.KeyPressMsg:
		return m.handleKey(msg)

	case tea.MouseClickMsg:
		cmd := m.handleClick(msg)
		return m, cmd

	case tea.MouseWheelMsg:
		cmd := m.handleWheel(msg)
		return m, cmd
	}
	return m, nil
}

func (m *Model) handleKey(msg tea.KeyPressMsg) (tea.Model, tea.Cmd) {
	if m.search.open {
		return m, m.searchKey(msg)
	}
	switch msg.String() {
	case "ctrl+s":
		m.openSearch()
		return m, loadAllAlbums(m.client)
	case "q", "ctrl+c":
		return m, tea.Quit
	case "r":
		if !m.scanning {
			m.scanning = true
			return m, rescan(m.client)
		}
	case "space":
		m.core.TogglePause()
	case "n":
		m.core.Next()
	case "p":
		m.core.Prev()
	case "left":
		m.core.Seek(-5)
	case "right":
		m.core.Seek(5)
	case "tab":
		m.stepAlbum(1)
	case "shift+tab":
		m.stepAlbum(-1)
	case "h":
		m.focus = paneArtists
	case "l":
		m.focus = paneAlbums
	case "j", "down":
		return m, m.move(1)
	case "k", "up":
		return m, m.move(-1)
	case "g", "home":
		return m, m.moveTo(0)
	case "G", "end":
		return m, m.moveTo(1 << 30)
	case "enter":
		if m.focus == paneArtists {
			m.focus = paneAlbums
		} else {
			m.playSelected()
		}
	}
	return m, nil
}

// stepAlbum moves the cursor album by album; past either end it returns to
// the artist list, and from the artist list it enters at the first or last album.
func (m *Model) stepAlbum(d int) {
	var headers []int
	for si, li := range m.selectable {
		if m.lines[li].kind == lineHeader {
			headers = append(headers, si)
		}
	}
	if len(headers) == 0 {
		m.focus = paneArtists
		return
	}
	target := -1
	if m.focus == paneArtists {
		target = headers[0]
		if d < 0 {
			target = headers[len(headers)-1]
		}
	} else {
		cur := m.lines[m.selectable[m.rowCur]].album
		for _, si := range headers {
			a := m.lines[m.selectable[si]].album
			if (d > 0 && a > cur) || (d < 0 && a < cur) {
				target = si
				if d > 0 {
					break
				}
			}
		}
	}
	if target < 0 {
		m.focus = paneArtists
		return
	}
	m.focus = paneAlbums
	m.rowCur = target
	m.rightTop = m.scrollTo(m.selectable[target])
	m.clampScroll()
}

// scrollTo puts line at the top of the album pane without scrolling past the end.
func (m *Model) scrollTo(line int) int {
	return max(min(line, len(m.lines)-m.bodyHeight()), 0)
}

func (m *Model) move(d int) tea.Cmd {
	if m.focus == paneArtists {
		return m.selectArtist(m.artistCur + d)
	}
	m.rowCur = clamp(m.rowCur+d, 0, len(m.selectable)-1)
	m.clampScroll()
	return nil
}

func (m *Model) moveTo(i int) tea.Cmd {
	if m.focus == paneArtists {
		return m.selectArtist(i)
	}
	m.rowCur = clamp(i, 0, len(m.selectable)-1)
	m.clampScroll()
	return nil
}

func (m *Model) selectArtist(i int) tea.Cmd {
	if len(m.artists) == 0 {
		return nil
	}
	i = clamp(i, 0, len(m.artists)-1)
	changed := i != m.artistCur || m.lines == nil
	m.artistCur = i
	if changed {
		m.rowCur, m.rightTop = 0, 0
	}
	m.rebuild()
	a := m.artists[i]
	if _, ok := m.albums[a.ID]; ok || m.loading[a.ID] {
		return nil
	}
	m.loading[a.ID] = true
	return loadAlbums(m.client, a.ID)
}

// rebuild lays out the album pane for the current artist.
func (m *Model) rebuild() {
	m.lines = m.lines[:0]
	m.selectable = m.selectable[:0]
	for ai, a := range m.currentAlbums() {
		art, ok := m.covers[a.CoverArt]
		if !ok {
			art = m.placeholder()
		}
		text := 1 + len(a.Songs)
		h := max(text, coverRows)
		for r := range h {
			l := line{album: ai}
			if r < coverRows {
				l.cover = art[r]
			}
			switch {
			case r == 0:
				l.kind = lineHeader
			case r < text:
				l.kind, l.track = lineTrack, r-1
			}
			if l.kind != lineBlank {
				m.selectable = append(m.selectable, len(m.lines))
			}
			m.lines = append(m.lines, l)
		}
		m.lines = append(m.lines, line{album: -1})
	}
	m.rowCur = clamp(m.rowCur, 0, len(m.selectable)-1)
	m.clampScroll()
}

// headerHeight is the two-line player plus a rule, shown only while something plays.
func (m *Model) headerHeight() int {
	if _, ok := m.nowPlaying(); ok || m.err != "" {
		return 3
	}
	return 0
}

func (m *Model) bodyHeight() int { return max(m.height-m.headerHeight(), 1) }

func (m *Model) clampScroll() {
	h := m.bodyHeight()
	if m.artistCur < m.artistTop {
		m.artistTop = m.artistCur
	} else if m.artistCur >= m.artistTop+h {
		m.artistTop = m.artistCur - h + 1
	}
	if len(m.selectable) == 0 {
		m.rightTop = 0
		return
	}
	cur := m.selectable[m.rowCur]
	if cur < m.rightTop {
		m.rightTop = cur
	} else if cur >= m.rightTop+h {
		m.rightTop = cur - h + 1
	}
	if l := m.lines[cur]; l.kind == lineHeader && m.rightTop > cur {
		m.rightTop = cur
	}
}

func (m *Model) playSelected() {
	if len(m.selectable) == 0 {
		return
	}
	l := m.lines[m.selectable[m.rowCur]]
	album := m.currentAlbums()[l.album]
	if len(album.Songs) == 0 {
		return
	}
	start := 0
	if l.kind == lineTrack {
		start = l.track
	}
	m.err = ""
	m.core.PlayAlbum(album, start, 0, false)
}

func (m Model) nowPlaying() (subsonic.Song, bool) {
	return m.play.Song()
}

func clamp(v, lo, hi int) int {
	if hi < lo {
		return lo
	}
	return min(max(v, lo), hi)
}
